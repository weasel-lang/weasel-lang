package harness

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/driver"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/emit"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
)

// trapExitCode and trapPrefix are how a weasel runtime trap ends a native
// program (rt.TrapExitCode, and the message rt.Main writes to stderr).
// uncaughtExitCode and uncaughtPrefix are how an uncaught exception ends
// one (rt.UncaughtExitCode, and the first line of rt.Main's report), and
// the exit code with which Node.js ends on one.
const (
	trapExitCode     = 70
	trapPrefix       = "weasel: runtime error: "
	uncaughtExitCode = 1
	uncaughtPrefix   = "Uncaught "
)

// Config says how to run cases.
type Config struct {
	// Pipeline is the compiler under test: driver.Default for the real
	// one, or a stub in the harness's own tests.
	Pipeline driver.Pipeline
	// Node is the Node.js command for the reference runs; empty means
	// "node" on PATH. RunConformance does not check its version: call
	// CheckNode once before running cases.
	Node string
	// Timeout is how long each program may run; zero means
	// DefaultTimeout. It applies to the native executable and to Node.js
	// separately, not to compilation.
	Timeout time.Duration
	// Vet makes RunConformance also run go vet on the generated Go module
	// of each case it builds; a report is a VetFailed problem.
	Vet bool
}

// RunConformance runs a conformance case in workDir, a fresh directory: it
// builds the program through the pipeline, as `weasel build` does, and
// emits it to JavaScript through the pinned tsc; it runs both, and compares
// their standard output, standard error and exit code. Each difference is
// a problem with a diff. A native program that ends with an uncaught
// exception is compared as WSL-I-0003 designs (see compareUncaught).
func (cfg Config) RunConformance(ctx context.Context, c Case, workDir string) (*Result, error) {
	project, err := c.Prepare(workDir)
	if err != nil {
		return nil, err
	}
	res := &Result{Case: c.Name}

	ref, err := cfg.reference(ctx, res, project)
	if err != nil {
		return nil, err
	}
	res.Reference = ref

	exe, ok := cfg.build(ctx, res, project, filepath.Join(filepath.Dir(project), "bin"))
	if ok {
		if res.Native, err = runProgram(ctx, cfg.Timeout, project, exe); err != nil {
			return nil, err
		}
	}
	cfg.compare(res)
	return res, nil
}

// reference emits the program in project to JavaScript and runs it with
// Node.js. A program that cannot be emitted is a problem, and the Outcome
// is nil; an error means Node.js could not be started.
func (cfg Config) reference(ctx context.Context, res *Result, project string) (*Outcome, error) {
	p, ds := tsc.Load(ctx, project)
	if p == nil {
		res.add(ReferenceFailed, "tsc cannot load the program:\n%s", formatDiagnostics(ds, project))
		return nil, nil
	}
	defer p.Close()
	// Only tsc's own errors stop the reference run; the native build
	// reports weasel's (WSLnnnn) itself.
	var tscErrors []diag.Diagnostic
	for _, d := range ds {
		if d.IsError() && strings.HasPrefix(d.Code, "TS") {
			tscErrors = append(tscErrors, d)
		}
	}
	if len(tscErrors) > 0 {
		res.add(ReferenceFailed, "tsc reports errors, so the program is not valid TypeScript:\n%s", formatDiagnostics(tscErrors, project))
		return nil, nil
	}
	files, ds := p.EmitJS(ctx)
	if diag.HasErrors(ds) {
		res.add(ReferenceFailed, "tsc cannot emit JavaScript:\n%s", formatDiagnostics(ds, project))
		return nil, nil
	}
	entry := ""
	if users := p.UserFiles(); len(users) > 0 {
		entry = users[0].FileName().AsString()
	}
	root := filepath.Dir(project)
	main := ""
	for _, f := range files {
		path := filepath.FromSlash(f.Path)
		if rel, err := filepath.Rel(root, path); err != nil || !filepath.IsLocal(rel) {
			res.add(ReferenceFailed, "tsc emits %s, outside the case's work directory", f.Path)
			return nil, nil
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(path, []byte(f.Text), 0o644); err != nil {
			return nil, err
		}
		if f.Source == entry && isJS(path) {
			main = path
		}
	}
	if main == "" {
		res.add(ReferenceFailed, "tsc emitted no JavaScript for the entry file %s", entry)
		return nil, nil
	}
	node := cfg.Node
	if node == "" {
		node = "node"
	}
	out, err := runProgram(ctx, cfg.Timeout, project, node, main)
	if err != nil {
		return nil, fmt.Errorf("running the reference with Node.js: %w", err)
	}
	return out, nil
}

func isJS(path string) bool {
	switch filepath.Ext(path) {
	case ".js", ".mjs", ".cjs":
		return true
	}
	return false
}

// build compiles the program in project through the pipeline into binDir,
// as `weasel build` does, and returns the executable. A build with errors is
// a BuildFailed problem.
func (cfg Config) build(ctx context.Context, res *Result, project, binDir string) (string, bool) {
	var (
		out driver.Result
		ds  []diag.Diagnostic
	)
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		res.add(BuildFailed, "%v", err)
		return "", false
	}
	err := withBuildSlot(ctx, func() {
		out, ds = cfg.Pipeline.Build(ctx, driver.BuildOptions{Project: project, OutputDir: binDir})
	})
	if err != nil {
		res.add(BuildFailed, "%v", err)
		return "", false
	}
	res.Diagnostics = formatDiagnostics(ds, project)
	if diag.HasErrors(ds) {
		res.add(BuildFailed, "weasel build reports errors (listed below)")
		return "", false
	}
	if cfg.Vet {
		if err := withBuildSlot(ctx, func() { vet(ctx, res, out.GenDir) }); err != nil {
			res.add(VetFailed, "%v", err)
		}
	}
	return out.Exe, true
}

// vet runs go vet on the generated module in genDir, in the environment
// weasel builds it in, and records what it reports as a VetFailed problem.
func vet(ctx context.Context, res *Result, genDir string) {
	cmd := exec.CommandContext(ctx, "go", "vet", "./...")
	cmd.Dir = genDir
	cmd.Env = emit.BuildEnv(os.Environ())
	if out, err := cmd.CombinedOutput(); err != nil {
		res.add(VetFailed, "go vet on %s: %v\n%s", genDir, err, limitLines(string(out), maxReportLines))
	}
}

// compare records the differences between the native and the reference
// runs.
func (cfg Config) compare(res *Result) {
	nat, ref := res.Native, res.Reference
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	if nat != nil && nat.TimedOut {
		res.add(TimedOut, "the native program did not finish within %v", timeout)
	}
	if ref != nil && ref.TimedOut {
		res.add(TimedOut, "Node.js did not finish within %v", timeout)
	}
	if nat != nil && nat.ExitCode == trapExitCode && strings.Contains(nat.Stderr, trapPrefix) {
		res.add(Trapped, "the native program trapped, which is a program error, not a behaviour to match (exit code %d):\n%s", nat.ExitCode, limitLines(nat.Stderr, maxReportLines))
	}
	if nat == nil || ref == nil || nat.TimedOut || ref.TimedOut {
		return
	}
	if d := Diff("node (expected)", ref.Stdout, "native", nat.Stdout); d != "" {
		res.add(StdoutDiffers, "%s", limitLines(d, maxReportLines))
	}
	report, props, uncaught := uncaughtReport(nat)
	switch {
	case uncaught:
		compareUncaught(res, report, props)
	case nodeUncaught(ref):
		res.add(UncaughtDiffers, "Node.js ended with an uncaught exception, the native program did not; Node.js's standard error:\n%s", limitLines(ref.Stderr, maxReportLines))
		fallthrough
	default:
		if d := Diff("node (expected)", ref.Stderr, "native", nat.Stderr); d != "" {
			res.add(StderrDiffers, "%s", limitLines(d, maxReportLines))
		}
	}
	if nat.ExitCode != ref.ExitCode {
		res.add(ExitCodeDiffers, "node (expected) %d, native %d", ref.ExitCode, nat.ExitCode)
	}
}

// uncaughtReport returns the error lines of the report with which rt.Main
// ends a native program on an uncaught exception, if the run o ended so: it
// exited with uncaughtExitCode, and its standard error ends with the
// report, "Uncaught <name>: <message>" (or "Uncaught <name>" for an empty
// message), then "    at <file>:<line>" if the position is known. The
// lines returned are the name and message, without "Uncaught ", one line
// for each line of the message: Node.js prints a message that holds line
// breaks as it is, over several lines.
//
// The report of an error with properties of its own (the fields of an
// object of a subclass of Error) ends as Node.js's does: the position line
// ends with " {", and the properties follow, one per line, then "}" (see
// rt.Main). Those lines, after the position line, are returned as props.
//
// The report is taken to start at the last line of standard error that
// begins with "Uncaught ". If the message itself holds such a line, only
// what follows it is compared; no conformance case does that.
func uncaughtReport(o *Outcome) (report, props []string, ok bool) {
	if o.ExitCode != uncaughtExitCode {
		return nil, nil, false
	}
	lines := strings.Split(strings.TrimSuffix(o.Stderr, "\n"), "\n")
	start := -1
	for i, line := range lines {
		if strings.HasPrefix(line, uncaughtPrefix) {
			start = i
		}
	}
	if start < 0 {
		return nil, nil, false
	}
	report = lines[start:]
	if at := lastFrame(report); at > 0 {
		props = propertyLines(report, at)
		report = report[:at]
	}
	report[0] = strings.TrimPrefix(report[0], uncaughtPrefix)
	return report, props, true
}

// lastFrame returns the index in lines of the last line that is a frame of
// a stack trace ("    at …"), or -1. The lines of an error's properties,
// which follow the stack trace, never start so: they are indented by two
// spaces for each level, before a key and a colon, or a quoted string.
func lastFrame(lines []string) int {
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.HasPrefix(lines[i], "    at ") {
			return i
		}
	}
	return -1
}

// propertyLines returns the lines of an error's own properties that follow
// the stack frame lines[at] if that ends with " {", up to the closing "}",
// or nil if it does not.
func propertyLines(lines []string, at int) []string {
	if !strings.HasSuffix(lines[at], " {") {
		return nil
	}
	return lines[at+1:]
}

// nodeProperties returns the lines of the error's own properties in
// Node.js's report of an uncaught exception, o.Stderr (see propertyLines),
// without the blank line and the version line that end the report.
func nodeProperties(stderr string) []string {
	lines := strings.Split(strings.TrimRight(stderr, "\n"), "\n")
	if n := len(lines); n >= 2 && strings.HasPrefix(lines[n-1], "Node.js v") && lines[n-2] == "" {
		lines = lines[:n-2]
	}
	at := lastFrame(lines)
	if at < 0 {
		return nil
	}
	return propertyLines(lines, at)
}

// compareUncaught compares the run of a native program that ended with an
// uncaught exception with Node.js's, beyond standard output and the exit
// code, which must match exactly as for any program: Node.js's standard
// error must hold the name and message of the native report (the lines of
// uncaughtReport) as lines of their own, in sequence, and the properties
// that Node.js lists after the stack trace, for an error that has
// properties of its own, must be those of the native report (props). The
// rest of standard error, Node.js's source excerpt and stack trace and the
// native position, is not compared; nor is what the program wrote to
// standard error before.
func compareUncaught(res *Result, report, props []string) {
	ref := res.Reference
	stderr := limitLines(ref.Stderr, maxReportLines)
	if stderr == "" {
		stderr = "(nothing)"
	}
	if !containsLines(ref.Stderr, report) {
		res.add(UncaughtDiffers, "the native program ended with the uncaught exception\n%s\nwhich Node.js's standard error does not report as a line of its own:\n%s",
			strings.TrimSuffix(indent(strings.Join(report, "\n")), "\n"), stderr)
		return
	}
	if want := nodeProperties(ref.Stderr); !slices.Equal(want, props) {
		text := func(lines []string) string {
			if len(lines) == 0 {
				return ""
			}
			return strings.Join(lines, "\n") + "\n"
		}
		d := Diff("node (expected)", text(want), "native", text(props))
		res.add(UncaughtDiffers, "the properties of the uncaught error differ:\n%s", limitLines(d, maxReportLines))
	}
}

// containsLines reports whether s holds want as whole lines, one after the
// other.
func containsLines(s string, want []string) bool {
	lines := strings.Split(s, "\n")
	for i := 0; i+len(want) <= len(lines); i++ {
		if slices.Equal(lines[i:i+len(want)], want) {
			return true
		}
	}
	return false
}

// nodeUncaught reports whether the Node.js run o ended with an uncaught
// exception: it exited with code 1, and its standard error ends with
// Node.js's version line, which Node.js writes after the stack trace.
func nodeUncaught(o *Outcome) bool {
	if o.ExitCode != uncaughtExitCode {
		return false
	}
	lines := strings.Split(strings.TrimRight(o.Stderr, "\n"), "\n")
	return strings.HasPrefix(lines[len(lines)-1], "Node.js v")
}

// formatDiagnostics formats ds with file names relative to dir.
func formatDiagnostics(ds []diag.Diagnostic, dir string) string {
	rel := make([]diag.Diagnostic, len(ds))
	for i, d := range ds {
		rel[i] = d.RelativeTo(dir)
	}
	return diag.FormatAll(rel)
}
