package harness_test

// The harness's own tests: they run the harness with stub compilers, which
// lower every program to a fixed Go program, to show that it passes a case
// that matches and reports each kind of mismatch.

import (
	"context"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/driver"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/emit"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/harness"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
)

// lowerTo returns a stub lowering that turns any program into
//
//	func main() { rt.Main(func() { <body> }) }
func lowerTo(body string) func(*tsc.Program) (*emit.Unit, []diag.Diagnostic) {
	return func(*tsc.Program) (*emit.Unit, []diag.Diagnostic) {
		src := "package main\n\nimport \"" + emit.RTImportPath + "\"\n\nfunc main() {\n\trt.Main(func() {\n" + body + "\n\t})\n}\n"
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, "main.go", src, parser.SkipObjectResolution)
		if err != nil {
			return nil, []diag.Diagnostic{diag.Internal.Global("stub: %v", err)}
		}
		return &emit.Unit{File: f, Fset: fset}, nil
	}
}

// writeCase writes a single-file case name.wsl.ts with the given source to a
// fresh directory.
func writeCase(t *testing.T, name, src string) harness.Case {
	t.Helper()
	path := filepath.Join(t.TempDir(), name+".wsl.ts")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return harness.Case{Name: name, Path: path}
}

// kinds returns the kinds of r's problems.
func kinds(r *harness.Result) []harness.ProblemKind {
	var ks []harness.ProblemKind
	for _, p := range r.Problems {
		ks = append(ks, p.Kind)
	}
	return ks
}

// wantProblems fails the test unless r has exactly the problems of the given
// kinds, in this order.
func wantProblems(t *testing.T, r *harness.Result, want ...harness.ProblemKind) {
	t.Helper()
	got := kinds(r)
	if len(got) != len(want) {
		t.Fatalf("got problems %q, want %q; report:\n%s", got, want, r)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("got problems %q, want %q; report:\n%s", got, want, r)
		}
	}
}

// detail returns the detail of r's problem of kind k.
func detail(r *harness.Result, k harness.ProblemKind) string {
	for _, p := range r.Problems {
		if p.Kind == k {
			return p.Detail
		}
	}
	return ""
}

// problemText returns the kind and the unindented detail of each of r's
// problems, and r's diagnostics.
func problemText(r *harness.Result) string {
	var b strings.Builder
	for _, p := range r.Problems {
		b.WriteString(string(p.Kind) + ": " + p.Detail + "\n")
	}
	return b.String() + r.Diagnostics
}

// needNode fails the test unless the pinned Node.js is available.
func needNode(t *testing.T) {
	t.Helper()
	if _, err := harness.CheckNode(context.Background(), *nodeFlag); err != nil {
		t.Fatal(err)
	}
}

const helloTS = "console.log(\"hello\");\nconsole.error(\"warning\", 1);\n"

const helloGo = `rt.ConsoleLog("hello")
rt.ConsoleError("warning", float64(1))`

const uncaughtTS = "console.log(\"a\");\nthrow new TypeError(\"boom\");\n"

const uncaughtGo = `rt.ConsoleLog("a"); rt.Throw(rt.NewTypeError("boom"))`

func TestConformanceStub(t *testing.T) {
	needNode(t)
	tests := []struct {
		name    string
		ts      string
		body    string // the stub's lowering of every program
		lower   func(*tsc.Program) (*emit.Unit, []diag.Diagnostic)
		timeout time.Duration
		want    []harness.ProblemKind
		details []string // each must appear in the report
	}{
		{name: "match", ts: helloTS, body: helloGo},
		{
			// Node.js must load the emitted JavaScript as an ES module.
			name: "esm",
			ts:   "export function one(): number {\n    return 1;\n}\nconsole.log(one());\n",
			body: "rt.ConsoleLog(float64(1))",
		},
		{
			name: "stdout", ts: helloTS,
			body:    `rt.ConsoleLog("hullo"); rt.ConsoleError("warning", float64(1))`,
			want:    []harness.ProblemKind{harness.StdoutDiffers},
			details: []string{"--- node (expected)\n+++ native\n@@ -1 +1 @@\n-hello\n+hullo\n"},
		},
		{
			name: "stderr", ts: helloTS,
			body:    `rt.ConsoleLog("hello"); rt.ConsoleError("warning", float64(2))`,
			want:    []harness.ProblemKind{harness.StderrDiffers},
			details: []string{"-warning 1\n+warning 2\n"},
		},
		{
			name:    "exit code",
			ts:      "declare const process: { exitCode: number };\nconsole.log(\"hello\");\nprocess.exitCode = 3;\n",
			body:    `rt.ConsoleLog("hello")`,
			want:    []harness.ProblemKind{harness.ExitCodeDiffers},
			details: []string{"exit code differs: node (expected) 3, native 0"},
		},
		{
			name: "trap", ts: helloTS,
			body:    `rt.ConsoleLog("hello"); rt.None[float64]().Value()`,
			want:    []harness.ProblemKind{harness.Trapped, harness.StderrDiffers, harness.ExitCodeDiffers},
			details: []string{"weasel: runtime error:", "node (expected) 0, native 70"},
		},
		// Uncaught exceptions: standard output and the exit code exactly,
		// and the error's name and message in Node.js's standard error.
		{name: "uncaught", ts: uncaughtTS, body: uncaughtGo},
		{
			name: "uncaught multi-line",
			ts:   "console.log(\"a\");\nthrow new RangeError(\"multi\\nline\");\n",
			body: `rt.ConsoleLog("a"); rt.Throw(rt.NewRangeError("multi\nline"))`,
		},
		{
			name: "uncaught empty message",
			ts:   "console.log(\"a\");\nconsole.error(\"Error: x\");\nthrow new Error();\n",
			body: `rt.ConsoleLog("a"); rt.ConsoleError("Error: x"); rt.Throw(rt.NewError())`,
		},
		{
			name: "uncaught message", ts: uncaughtTS,
			body:    `rt.ConsoleLog("a"); rt.Throw(rt.NewTypeError("bang"))`,
			want:    []harness.ProblemKind{harness.UncaughtDiffers},
			details: []string{"the native program ended with the uncaught exception\n    TypeError: bang\nwhich Node.js's standard error does not report", "TypeError: boom"},
		},
		{
			name: "uncaught name", ts: uncaughtTS,
			body: `rt.ConsoleLog("a"); rt.Throw(rt.NewRangeError("boom"))`,
			want: []harness.ProblemKind{harness.UncaughtDiffers},
		},
		{
			name: "uncaught part of a line", ts: "throw new TypeError(\"boom!\");\n",
			body: `rt.Throw(rt.NewTypeError("boom"))`,
			want: []harness.ProblemKind{harness.UncaughtDiffers},
		},
		{
			name: "uncaught multi-line message", ts: "throw new RangeError(\"multi\\nline\");\n",
			body: `rt.Throw(rt.NewRangeError("multi\nlines"))`,
			want: []harness.ProblemKind{harness.UncaughtDiffers},
		},
		{
			name: "uncaught stdout", ts: uncaughtTS,
			body:    `rt.ConsoleLog("b"); rt.Throw(rt.NewTypeError("boom"))`,
			want:    []harness.ProblemKind{harness.StdoutDiffers},
			details: []string{"-a\n+b\n"},
		},
		{
			// Node.js prints the same line, but exits with another code.
			name:    "uncaught exit code",
			ts:      "declare const process: { exit(code: number): never };\nconsole.log(\"a\");\nconsole.error(\"TypeError: boom\");\nprocess.exit(3);\n",
			body:    uncaughtGo,
			want:    []harness.ProblemKind{harness.ExitCodeDiffers},
			details: []string{"node (expected) 3, native 1"},
		},
		{
			name: "uncaught only native", ts: "console.log(\"a\");\n",
			body:    uncaughtGo,
			want:    []harness.ProblemKind{harness.UncaughtDiffers, harness.ExitCodeDiffers},
			details: []string{"TypeError: boom\nwhich Node.js's standard error does not report", "node (expected) 0, native 1"},
		},
		{
			name: "uncaught only node", ts: uncaughtTS,
			body:    `rt.ConsoleLog("a")`,
			want:    []harness.ProblemKind{harness.UncaughtDiffers, harness.StderrDiffers, harness.ExitCodeDiffers},
			details: []string{"Node.js ended with an uncaught exception, the native program did not", "node (expected) 1, native 0"},
		},
		{
			name: "timeout", ts: "while (true) {}\n", body: "for {\n}",
			timeout: time.Second,
			want:    []harness.ProblemKind{harness.TimedOut, harness.TimedOut},
			details: []string{"the native program did not finish within 1s", "Node.js did not finish within 1s"},
		},
		{
			name: "build error", ts: helloTS,
			lower: func(*tsc.Program) (*emit.Unit, []diag.Diagnostic) {
				return nil, []diag.Diagnostic{diag.UnsupportedType.Global("stub refuses")}
			},
			want:    []harness.ProblemKind{harness.BuildFailed},
			details: []string{"error WSL2001: stub refuses"},
		},
		{
			name: "type error", ts: "const s: string = 1;\nconsole.log(s);\n", body: helloGo,
			want:    []harness.ProblemKind{harness.ReferenceFailed, harness.BuildFailed},
			details: []string{"tsc reports errors, so the program is not valid TypeScript:\ntype error.wsl.ts(1,7): error TS2322"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			lower := tt.lower
			if lower == nil {
				lower = lowerTo(tt.body)
			}
			cfg := harness.Config{Pipeline: driver.Pipeline{Lower: lower}, Node: *nodeFlag, Timeout: tt.timeout}
			res, err := cfg.RunConformance(context.Background(), writeCase(t, tt.name, tt.ts), t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			wantProblems(t, res, tt.want...)
			report := res.String()
			for _, d := range tt.details {
				if !strings.Contains(problemText(res), d) {
					t.Errorf("the problems do not contain %q:\n%s", d, report)
				}
			}
			if tt.want == nil && (res.Native == nil || res.Native.Stdout == "" || res.Native.Stdout != res.Reference.Stdout) {
				t.Errorf("a passing case without the same output: %+v %+v", res.Native, res.Reference)
			}
			t.Logf("report:\n%s", report)
		})
	}
}

// TestConformanceWorkDir checks that a case runs on a copy: nothing is
// written next to the case's source.
func TestConformanceWorkDir(t *testing.T) {
	needNode(t)
	c := writeCase(t, "hello", helloTS)
	cfg := harness.Config{Pipeline: driver.Pipeline{Lower: lowerTo(helloGo)}, Node: *nodeFlag}
	res, err := cfg.RunConformance(context.Background(), c, t.TempDir())
	if err != nil || !res.Passed() {
		t.Fatalf("%v\n%s", err, res)
	}
	entries, err := os.ReadDir(filepath.Dir(c.Path))
	if err != nil || len(entries) != 1 {
		t.Errorf("the case's directory holds %v (%v), want only hello.wsl.ts", entries, err)
	}
}

func TestCheckNode(t *testing.T) {
	if _, err := harness.CheckNode(context.Background(), filepath.Join(t.TempDir(), "no-such-node")); err == nil ||
		!strings.Contains(err.Error(), "need Node.js 26") || !strings.Contains(err.Error(), "not found") {
		t.Errorf("a missing node: %v", err)
	}
	if runtime.GOOS == "windows" {
		return // the fake node commands below are shell scripts
	}
	fake := func(output string) string {
		path := filepath.Join(t.TempDir(), "node")
		if err := os.WriteFile(path, []byte("#!/bin/sh\necho '"+output+"'\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		return path
	}
	if v, err := harness.CheckNode(context.Background(), fake("v26.1.0")); err != nil || v != "v26.1.0" {
		t.Errorf("node v26.1.0: %q, %v", v, err)
	}
	for _, out := range []string{"v24.11.1", "v260.0.0", "v2.6.0", "hello"} {
		if _, err := harness.CheckNode(context.Background(), fake(out)); err == nil || !strings.Contains(err.Error(), "need Node.js 26") {
			t.Errorf("node printing %s: %v", out, err)
		}
	}
}

// rejectTS declares two diagnostics: one at line 4, one anywhere.
const rejectTS = `// @expect WSL2001 @line 4
// @expect WSL1002

console.log(1);
`

// validateWith returns a stub validator that reports diagnostics with the
// given codes and lines in the program's entry file (line 0: no location).
func validateWith(diags ...any) func(*tsc.Program) []diag.Diagnostic {
	return func(p *tsc.Program) []diag.Diagnostic {
		file := p.UserFiles()[0].FileName().AsString()
		var ds []diag.Diagnostic
		for i := 0; i < len(diags); i += 2 {
			d := diag.Diagnostic{Code: diags[i].(string), Category: diag.Error, Message: "stub"}
			if line := diags[i+1].(int); line > 0 {
				d.File, d.Line, d.Col = file, line, 1
			}
			ds = append(ds, d)
		}
		return ds
	}
}

func TestRejectStub(t *testing.T) {
	tests := []struct {
		name     string
		ts       string
		validate func(*tsc.Program) []diag.Diagnostic
		want     []harness.ProblemKind
		details  []string
	}{
		{name: "match", ts: rejectTS, validate: validateWith("WSL1002", 0, "WSL2001", 4)},
		{name: "global may be anywhere", ts: rejectTS, validate: validateWith("WSL1002", 9, "WSL2001", 4)},
		{
			name: "missing", ts: rejectTS, validate: validateWith("WSL1002", 0),
			want:    []harness.ProblemKind{harness.MissingDiagnostic},
			details: []string{"missing diagnostic: WSL2001 at missing.wsl.ts line 4 (declared at missing.wsl.ts:1)"},
		},
		{
			// Nothing reported: the program compiles.
			name: "compiles", ts: rejectTS,
			want: []harness.ProblemKind{harness.ExecutableProduced, harness.MissingDiagnostic, harness.MissingDiagnostic},
		},
		{
			name: "wrong line", ts: rejectTS, validate: validateWith("WSL1002", 0, "WSL2001", 3),
			want:    []harness.ProblemKind{harness.MissingDiagnostic, harness.UnexpectedDiagnostic},
			details: []string{"unexpected diagnostic: wrong line.wsl.ts(3,1): error WSL2001: stub"},
		},
		{
			name: "extra", ts: rejectTS, validate: validateWith("WSL1002", 0, "WSL2001", 4, "WSL2002", 2),
			want:    []harness.ProblemKind{harness.UnexpectedDiagnostic},
			details: []string{"extra.wsl.ts(2,1): error WSL2002: stub"},
		},
		{
			name: "no expectations", ts: "console.log(1);\n", validate: validateWith("WSL2001", 1),
			want: []harness.ProblemKind{harness.BadCase},
		},
		{
			name: "malformed", ts: "// @expect WSL2001 line 1\nconsole.log(1);\n",
			want:    []harness.ProblemKind{harness.BadCase},
			details: []string{"malformed.wsl.ts:1: malformed @line"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cfg := harness.Config{Pipeline: driver.Pipeline{Validate: tt.validate, Lower: lowerTo(`rt.ConsoleLog(float64(1))`)}}
			res, err := cfg.RunReject(context.Background(), writeCase(t, tt.name, tt.ts), t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			wantProblems(t, res, tt.want...)
			report := res.String()
			for _, d := range tt.details {
				if !strings.Contains(problemText(res), d) {
					t.Errorf("the problems do not contain %q:\n%s", d, report)
				}
			}
			t.Logf("report:\n%s", report)
		})
	}
}

func TestGoldenStub(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	c := writeCase(t, "hello", helloTS)
	golden := harness.GoldenPath(dir, c)
	if golden != filepath.Join(dir, "hello.go") {
		t.Errorf("GoldenPath = %s", golden)
	}
	run := func(body string, update bool) *harness.Result {
		t.Helper()
		cfg := harness.Config{Pipeline: driver.Pipeline{Lower: lowerTo(body)}}
		res, err := cfg.RunGolden(ctx, c, t.TempDir(), golden, update)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}

	wantProblems(t, run(helloGo, false), harness.GoldenMissing)
	wantProblems(t, run(helloGo, true))
	src, err := os.ReadFile(golden)
	if err != nil || !strings.Contains(string(src), "rt.ConsoleLog(\"hello\")") {
		t.Fatalf("-update wrote %q, %v", src, err)
	}
	wantProblems(t, run(helloGo, false))

	res := run(`rt.ConsoleLog("hullo"); rt.ConsoleError("warning", float64(1))`, false)
	wantProblems(t, res, harness.GoldenDiffers)
	if d := detail(res, harness.GoldenDiffers); !strings.Contains(d, "--- golden\n+++ generated\n") ||
		!strings.Contains(d, "-\t\trt.ConsoleLog(\"hello\")\n+\t\trt.ConsoleLog(\"hullo\")\n") {
		t.Errorf("diff:\n%s", d)
	}

	res = run(helloGo, false)
	wantProblems(t, res)
	if !strings.Contains(string(res.Generated), "func main()") {
		t.Errorf("Generated:\n%s", res.Generated)
	}

	cfg := harness.Config{Pipeline: driver.Pipeline{}} // no lowering: WSL9004
	res, err = cfg.RunGolden(ctx, c, t.TempDir(), golden, false)
	if err != nil {
		t.Fatal(err)
	}
	wantProblems(t, res, harness.BuildFailed)
	if !strings.Contains(res.String(), "WSL9004") {
		t.Errorf("report:\n%s", res)
	}
}
