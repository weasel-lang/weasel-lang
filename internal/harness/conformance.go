package harness

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/driver"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/emit"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
)

// trapExitCode and trapPrefix are how a weasel runtime trap ends a native
// program (rt.TrapExitCode, and the message rt.Main writes to stderr).
const (
	trapExitCode = 70
	trapPrefix   = "weasel: runtime error: "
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
// a problem with a diff.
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
	if d := Diff("node (expected)", ref.Stderr, "native", nat.Stderr); d != "" {
		res.add(StderrDiffers, "%s", limitLines(d, maxReportLines))
	}
	if nat.ExitCode != ref.ExitCode {
		res.add(ExitCodeDiffers, "node (expected) %d, native %d", ref.ExitCode, nat.ExitCode)
	}
}

// formatDiagnostics formats ds with file names relative to dir.
func formatDiagnostics(ds []diag.Diagnostic, dir string) string {
	rel := make([]diag.Diagnostic, len(ds))
	for i, d := range ds {
		rel[i] = d.RelativeTo(dir)
	}
	return diag.FormatAll(rel)
}
