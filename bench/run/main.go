// Command run runs weasel-ts's benchmarks: each program in bench/ts,
// compiled natively by weasel, run on Node.js (as the JavaScript that the
// pinned tsc emits) and on Bun if it is installed, and its hand-written Go
// version in bench/go. Before it times a program it checks that every
// version prints exactly what Node.js prints; a version that does not is
// reported and not timed.
//
// Usage, from the repository's root (make bench builds weasel first):
//
//	go run ./bench/run [-weasel bin/weasel] [-runs 10] [-sizes small,large]
//	                   [-run regexp] [-o bench/results.md] [-keep]
//
// A program's sizes are in a comment of its TypeScript file,
//
//	// sizes: small=20 large=38
//
// and the runner sets each by rewriting the line "const N = ...;" in the
// TypeScript and "const N = ..." in the Go. A program without a sizes
// comment runs once, as it is.
//
// For each version it reports the median wall-clock time of the runs and
// the largest peak resident set size, and for weasel the time 'weasel build'
// takes (with a warm Go build cache) and the size of the executables. The
// report is Markdown, written to standard output and to -o.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/harness"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "bench:", err)
		os.Exit(1)
	}
}

type config struct {
	weasel, node, bun string
	runs              int
	sizes             []string
	filter            *regexp.Regexp
	out               string
	keep              bool
	timeout           time.Duration
}

func run() error {
	var cfg config
	var sizes, filter string
	flag.StringVar(&cfg.weasel, "weasel", "bin/weasel", "the weasel `executable`")
	flag.StringVar(&cfg.node, "node", "node", "the Node.js `command`")
	flag.StringVar(&cfg.bun, "bun", "auto", "the Bun `command`: auto uses bun if it is on PATH, off leaves Bun out")
	flag.IntVar(&cfg.runs, "runs", 10, "timed runs of each version, after one untimed run")
	flag.StringVar(&sizes, "sizes", "small,large", "the `sizes` to run, separated by commas")
	flag.StringVar(&filter, "run", "", "run only the programs whose names match this `regexp`")
	flag.StringVar(&cfg.out, "o", "", "also write the report to this `file`")
	flag.BoolVar(&cfg.keep, "keep", false, "keep the work directory and print its path")
	flag.DurationVar(&cfg.timeout, "timeout", 2*time.Minute, "the longest one run may take")
	flag.Parse()
	if flag.NArg() > 0 || cfg.runs < 1 {
		flag.Usage()
		os.Exit(2)
	}
	cfg.sizes = strings.Split(sizes, ",")
	var err error
	if cfg.filter, err = regexp.Compile(filter); err != nil {
		return err
	}
	if cfg.weasel, err = filepath.Abs(cfg.weasel); err != nil {
		return err
	}
	if _, err := os.Stat(cfg.weasel); err != nil {
		return fmt.Errorf("%w (run make build, or pass -weasel)", err)
	}
	switch cfg.bun {
	case "off":
		cfg.bun = ""
	case "auto":
		cfg.bun, _ = exec.LookPath("bun")
	}

	ctx := context.Background()
	if _, err := harness.CheckNode(ctx, cfg.node); err != nil {
		return err
	}
	programs, err := harness.Cases("bench/ts")
	if err != nil {
		return fmt.Errorf("%w (run from the repository's root)", err)
	}
	work, err := os.MkdirTemp("", "weasel-bench-")
	if err != nil {
		return err
	}
	if cfg.keep {
		fmt.Fprintln(os.Stderr, "work directory:", work)
	} else {
		defer os.RemoveAll(work)
	}

	rep := &report{env: environment(ctx, cfg)}
	for _, p := range programs {
		if !cfg.filter.MatchString(p.Name) {
			continue
		}
		src, err := os.ReadFile(p.Path)
		if err != nil {
			return err
		}
		sizes, err := parseSizes(string(src))
		if err != nil {
			return fmt.Errorf("%s: %w", p.Path, err)
		}
		todo := []string{""} // a program without sizes runs once
		if sizes != nil {
			todo = nil
			for _, s := range cfg.sizes {
				if _, ok := sizes[s]; !ok {
					return fmt.Errorf("%s has no size %q", p.Path, s)
				}
				todo = append(todo, s)
			}
		}
		for _, size := range todo {
			fmt.Fprintf(os.Stderr, "%s %s\n", p.Name, size)
			row, err := cfg.bench(ctx, p, size, sizes[size], filepath.Join(work, cmp(size, "once")))
			if err != nil {
				return fmt.Errorf("%s %s: %w", p.Name, size, err)
			}
			rep.rows = append(rep.rows, row)
		}
	}
	text := rep.markdown()
	fmt.Print(text)
	if cfg.out != "" {
		if err := os.WriteFile(cfg.out, []byte(text), 0o644); err != nil {
			return err
		}
	}
	if rep.failed() {
		return errors.New("some versions failed or printed something other than Node.js")
	}
	return nil
}

func cmp(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// sizesLine is the comment that gives a program's sizes.
var sizesLine = regexp.MustCompile(`(?m)^// sizes:((?: \w+=\d+)+)[ \t]*$`)

// parseSizes returns the sizes the program's sizes comment names, or nil if
// it has none.
func parseSizes(src string) (map[string]string, error) {
	m := sizesLine.FindStringSubmatch(src)
	if m == nil {
		return nil, nil
	}
	sizes := map[string]string{}
	for _, f := range strings.Fields(m[1]) {
		name, n, _ := strings.Cut(f, "=")
		sizes[name] = n
	}
	if !constN.MatchString(src) {
		return nil, errors.New("it has a sizes comment but no line 'const N = ...'")
	}
	return sizes, nil
}

// constN is the line that holds a program's size, in TypeScript or in Go.
var constN = regexp.MustCompile(`(?m)^(const N = )\d+(;?)[ \t]*$`)

// setN rewrites the program's size, if n is not empty.
func setN(src, n string) string {
	if n == "" {
		return src
	}
	return constN.ReplaceAllString(src, "${1}"+n+"${2}")
}

// A version is one way of running a program.
type version int

const (
	weasel version = iota
	handGo
	node
	bun
	numVersions
)

var versionNames = [numVersions]string{"weasel", "Go", "Node.js", "Bun"}

// measurement is what the runs of one version gave.
type measurement struct {
	ran     bool   // the version was run (Bun may be missing)
	problem string // why it was not timed, if it was not
	wall    time.Duration
	maxRSS  int64 // bytes, or -1 if the platform does not say
}

func (m measurement) timed() bool { return m.ran && m.problem == "" }

type row struct {
	program, size, n string
	m                [numVersions]measurement
	build            time.Duration // weasel build
	weaselBytes      int64
	goBytes          int64
}

// bench prepares, checks and times one program at one size in dir.
func (cfg config) bench(ctx context.Context, p harness.Case, size, n, dir string) (row, error) {
	r := row{program: p.Name, size: size, n: n}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return r, err
	}
	project, err := p.Prepare(dir)
	if err != nil {
		return r, err
	}
	tsFile := filepath.Join(project, filepath.Base(p.Path))
	if err := rewrite(tsFile, tsFile, n); err != nil {
		return r, err
	}

	var cmds [numVersions][]string

	// weasel
	exe := filepath.Join(project, p.Name+".weasel")
	start := time.Now()
	out, err := exec.CommandContext(ctx, cfg.weasel, "build", "-p", project, "-o", exe).CombinedOutput()
	r.build = time.Since(start)
	if err != nil {
		r.m[weasel].problem = "weasel build failed: " + firstLine(string(out))
	} else {
		cmds[weasel] = []string{exe}
		r.weaselBytes = fileSize(exe)
	}

	// Go
	goDir := filepath.Join(project, "go")
	goExe := filepath.Join(project, p.Name+".go")
	if err := os.MkdirAll(goDir, 0o755); err != nil {
		return r, err
	}
	if err := os.WriteFile(filepath.Join(goDir, "go.mod"), []byte("module bench\n\ngo 1.27\n"), 0o644); err != nil {
		return r, err
	}
	if err := rewrite(filepath.Join("bench/go", p.Name, "main.go"), filepath.Join(goDir, "main.go"), n); err != nil {
		return r, fmt.Errorf("the Go version: %w", err)
	}
	build := exec.CommandContext(ctx, "go", "build", "-o", goExe, ".")
	build.Dir = goDir
	build.Env = append(os.Environ(), "GOWORK=off")
	if out, err := build.CombinedOutput(); err != nil {
		r.m[handGo].problem = "go build failed: " + firstLine(string(out))
	} else {
		cmds[handGo] = []string{goExe}
		r.goBytes = fileSize(goExe)
	}

	// Node.js and Bun run the JavaScript that the pinned tsc emits.
	js, err := emitJS(ctx, project)
	if err != nil {
		return r, err
	}
	cmds[node] = []string{cfg.node, js}
	if cfg.bun != "" {
		cmds[bun] = []string{cfg.bun, js}
	}

	// One untimed run of each checks the output against Node.js's and warms
	// up the file cache (and, on macOS, the first-launch check of a new
	// executable).
	want, err := cfg.output(ctx, project, cmds[node])
	if err != nil {
		return r, fmt.Errorf("running Node.js: %w", err)
	}
	r.m[node].ran = true
	for v := range numVersions {
		if v == node || cmds[v] == nil {
			continue
		}
		r.m[v].ran = true
		got, err := cfg.output(ctx, project, cmds[v])
		switch {
		case err != nil:
			r.m[v].problem = err.Error()
		case got != want:
			r.m[v].problem = fmt.Sprintf("prints %q, Node.js prints %q", limit(got), limit(want))
		}
		if r.m[v].problem != "" {
			cmds[v] = nil
		}
	}
	for v := range numVersions {
		if r.m[v].problem != "" {
			r.m[v].ran = true
		}
	}

	// The timed runs go round the versions, so that a change in the
	// machine's speed affects all of them alike.
	var walls [numVersions][]time.Duration
	for range cfg.runs {
		for v := range numVersions {
			if cmds[v] == nil {
				continue
			}
			wall, rss, err := cfg.timed(ctx, project, cmds[v])
			if err != nil {
				return r, fmt.Errorf("%s: %w", versionNames[v], err)
			}
			walls[v] = append(walls[v], wall)
			r.m[v].maxRSS = max(r.m[v].maxRSS, rss)
		}
	}
	for v := range numVersions {
		if len(walls[v]) > 0 {
			r.m[v].wall = median(walls[v])
		}
	}
	return r, nil
}

// rewrite copies the file src to dst with its size set to n.
func rewrite(src, dst, n string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, []byte(setN(string(b), n)), 0o644)
}

// emitJS writes the JavaScript that tsc emits for the project and returns
// the entry file's path.
func emitJS(ctx context.Context, project string) (string, error) {
	p, ds := tsc.Load(ctx, project)
	if p == nil || diag.HasErrors(ds) {
		return "", fmt.Errorf("tsc cannot load the program: %v", ds)
	}
	defer p.Close()
	files, ds := p.EmitJS(ctx)
	if diag.HasErrors(ds) {
		return "", fmt.Errorf("tsc cannot emit JavaScript: %v", ds)
	}
	entry := ""
	if users := p.UserFiles(); len(users) > 0 {
		entry = users[0].FileName().AsString()
	}
	main := ""
	for _, f := range files {
		path := filepath.FromSlash(f.Path)
		if err := os.WriteFile(path, []byte(f.Text), 0o644); err != nil {
			return "", err
		}
		if f.Source == entry && filepath.Ext(path) == ".js" {
			main = path
		}
	}
	if main == "" {
		return "", errors.New("tsc emitted no JavaScript for the entry file")
	}
	return main, nil
}

// output runs the command and returns what it prints. It is an error if it
// exits with an error or writes to standard error.
func (cfg config) output(ctx context.Context, dir string, argv []string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, cfg.timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if err == nil && stderr.Len() > 0 {
		err = errors.New("writes to standard error")
	}
	if err != nil {
		return "", fmt.Errorf("%v: %s", err, firstLine(stderr.String()))
	}
	return stdout.String(), nil
}

// timed runs the command with its output discarded and returns its
// wall-clock time and peak resident set size.
func (cfg config) timed(ctx context.Context, dir string, argv []string) (time.Duration, int64, error) {
	ctx, cancel := context.WithTimeout(ctx, cfg.timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = dir
	// An *os.File, unlike io.Discard, is handed to the process as it is,
	// with no pipe and no goroutine copying from it to time as well.
	devNull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		return 0, 0, err
	}
	defer devNull.Close()
	cmd.Stdout, cmd.Stderr = devNull, devNull
	start := time.Now()
	err = cmd.Run()
	wall := time.Since(start)
	if err != nil {
		return 0, 0, err
	}
	return wall, maxRSS(cmd.ProcessState), nil
}

// maxRSS returns the process's peak resident set size in bytes, or -1.
func maxRSS(ps *os.ProcessState) int64 {
	ru, ok := ps.SysUsage().(*syscall.Rusage)
	if !ok {
		return -1
	}
	switch runtime.GOOS {
	case "darwin", "ios":
		return int64(ru.Maxrss) // bytes
	case "linux", "freebsd", "netbsd", "openbsd", "dragonfly":
		return int64(ru.Maxrss) * 1024 // kilobytes
	}
	return -1
}

func median(ds []time.Duration) time.Duration {
	s := slices.Clone(ds)
	slices.Sort(s)
	if len(s)%2 == 1 {
		return s[len(s)/2]
	}
	return (s[len(s)/2-1] + s[len(s)/2]) / 2
}

func fileSize(path string) int64 {
	fi, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return fi.Size()
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i] + " ..."
	}
	return s
}

func limit(s string) string {
	if len(s) > 60 {
		return s[:60] + "..."
	}
	return s
}

// --- The report ---

type report struct {
	env  []string
	rows []row
}

func (r *report) failed() bool {
	for _, row := range r.rows {
		for _, m := range row.m {
			if m.problem != "" {
				return true
			}
		}
	}
	return false
}

func (r *report) markdown() string {
	var b strings.Builder
	b.WriteString("# weasel-ts benchmarks\n\n")
	for _, e := range r.env {
		fmt.Fprintf(&b, "- %s\n", e)
	}
	versions := []version{weasel, handGo, node}
	for _, row := range r.rows {
		if row.m[bun].ran {
			versions = append(versions, bun)
			break
		}
	}

	b.WriteString("\n## Time\n\nThe median wall-clock time of the runs, process start to exit. ")
	b.WriteString("Node.js ÷ weasel is how many times longer Node.js takes; weasel ÷ Go is what weasel's generated Go costs over the hand-written Go.\n\n")
	r.table(&b, versions,
		func(m measurement) float64 { return m.wall.Seconds() },
		func(m measurement) string { return fmtDuration(m.wall) })

	b.WriteString("\n## Memory\n\nThe largest peak resident set size of the runs.\n\n")
	r.table(&b, versions,
		func(m measurement) float64 { return float64(m.maxRSS) },
		func(m measurement) string { return fmtBytes(m.maxRSS) })

	b.WriteString("\n## Build\n\n`weasel build` time, with a warm Go build cache, and the size of the executables.\n\n")
	b.WriteString("| Program | Size | weasel build | weasel executable | Go executable |\n|---|---|--:|--:|--:|\n")
	for _, row := range r.rows {
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n", row.program, row.sizeLabel(),
			fmtDuration(row.build), fmtBytes(row.weaselBytes), fmtBytes(row.goBytes))
	}

	var problems []string
	for _, row := range r.rows {
		for v, m := range row.m {
			if m.problem != "" {
				problems = append(problems, fmt.Sprintf("- %s %s, %s: %s", row.program, row.sizeLabel(), versionNames[v], m.problem))
			}
		}
	}
	if len(problems) > 0 {
		b.WriteString("\n## Not timed\n\n" + strings.Join(problems, "\n") + "\n")
	}
	return b.String()
}

// table writes a table of one metric: a column for each version, then
// Node.js ÷ weasel and weasel ÷ Go.
func (r *report) table(b *strings.Builder, versions []version, value func(measurement) float64, cell func(measurement) string) {
	b.WriteString("| Program | Size |")
	for _, v := range versions {
		b.WriteString(" " + versionNames[v] + " |")
	}
	b.WriteString(" Node.js ÷ weasel | weasel ÷ Go |\n|---|---|")
	for range len(versions) + 2 {
		b.WriteString("--:|")
	}
	b.WriteString("\n")
	for _, row := range r.rows {
		fmt.Fprintf(b, "| %s | %s |", row.program, row.sizeLabel())
		for _, v := range versions {
			m := row.m[v]
			switch {
			case !m.ran:
				b.WriteString(" – |")
			case m.problem != "":
				b.WriteString(" not timed |")
			default:
				b.WriteString(" " + cell(m) + " |")
			}
		}
		div := func(a, b version) string {
			if !row.m[a].timed() || !row.m[b].timed() {
				return "–"
			}
			return ratio(value(row.m[a]), value(row.m[b]))
		}
		fmt.Fprintf(b, " %s | %s |\n", div(node, weasel), div(weasel, handGo))
	}
}

func (row row) sizeLabel() string {
	if row.size == "" {
		return "–"
	}
	return fmt.Sprintf("%s (N=%s)", row.size, row.n)
}

// ratio says how many times larger a is than b, as "2.5×", or "0.83×"
// when a is the smaller.
func ratio(a, b float64) string {
	if a <= 0 || b <= 0 {
		return "–"
	}
	prec := 1
	if a/b < 1 {
		prec = 2
	}
	return strconv.FormatFloat(a/b, 'f', prec, 64) + "×"
}

func fmtDuration(d time.Duration) string {
	ms := float64(d) / float64(time.Millisecond)
	switch {
	case ms < 10:
		return fmt.Sprintf("%.1f ms", ms)
	case ms < 10000:
		return fmt.Sprintf("%.0f ms", ms)
	}
	return fmt.Sprintf("%.1f s", ms/1000)
}

func fmtBytes(n int64) string {
	if n < 0 {
		return "?"
	}
	return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
}

// environment describes what the benchmarks ran on.
func environment(ctx context.Context, cfg config) []string {
	cmdOut := func(name string, args ...string) string {
		out, err := exec.CommandContext(ctx, name, args...).Output()
		if err != nil {
			return "?"
		}
		return strings.TrimSpace(string(out))
	}
	cpu := "?"
	switch runtime.GOOS {
	case "darwin":
		cpu = cmdOut("sysctl", "-n", "machdep.cpu.brand_string")
	case "linux":
		if b, err := os.ReadFile("/proc/cpuinfo"); err == nil {
			for _, l := range strings.Split(string(b), "\n") {
				if k, v, ok := strings.Cut(l, ":"); ok && strings.TrimSpace(k) == "model name" {
					cpu = strings.TrimSpace(v)
					break
				}
			}
		}
	}
	commit := cmdOut("git", "rev-parse", "--short", "HEAD")
	if cmdOut("git", "status", "--porcelain") != "" {
		commit += " (with uncommitted changes)"
	}
	env := []string{
		"Date: " + time.Now().Format("2006-01-02"),
		fmt.Sprintf("Machine: %s, %s/%s, %d CPUs", cpu, runtime.GOOS, runtime.GOARCH, runtime.NumCPU()),
		"weasel-ts: " + commit,
		"Go: " + strings.TrimPrefix(cmdOut("go", "env", "GOVERSION"), "go"),
		"Node.js: " + strings.TrimPrefix(cmdOut(cfg.node, "--version"), "v"),
	}
	if cfg.bun != "" {
		env = append(env, "Bun: "+cmdOut(cfg.bun, "--version"))
	}
	env = append(env, fmt.Sprintf("Runs: %d timed runs of each version, after one untimed run that checks its output", cfg.runs))
	return env
}
