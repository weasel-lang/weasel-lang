package main

import (
	"bytes"
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/driver"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/emit"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
)

const tsconfig = `{
    "compilerOptions": {
        "strict": true,
        "exactOptionalPropertyTypes": true,
        "noUncheckedIndexedAccess": true
    }
}
`

// writeProject writes a project with the given main.wsl.ts into a temporary
// directory and returns the directory.
func writeProject(t *testing.T, mainTS string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range map[string]string{"tsconfig.json": tsconfig, "main.wsl.ts": mainTS} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// invoke runs weasel with args, stdin and pipeline, and returns its exit
// code, stdout and stderr.
func invoke(t *testing.T, pl driver.Pipeline, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := weasel(context.Background(), args, &env{
		stdin:    strings.NewReader(stdin),
		stdout:   &stdout,
		stderr:   &stderr,
		pipeline: pl,
	})
	return code, stdout.String(), stderr.String()
}

// echoSource is the program that lowerEcho produces: it copies standard
// input to standard output, writes its arguments to standard error and
// exits with the number of arguments plus 1.
const echoSource = `package main

import (
	"io"
	"os"
	"strings"
)

func main() {
	io.Copy(os.Stdout, os.Stdin)
	os.Stderr.WriteString(strings.Join(os.Args[1:], ",") + "\n")
	os.Exit(len(os.Args))
}
`

// lowerEcho stands in for the lowering with a Go program built by parsing
// echoSource, whatever the TypeScript program says.
func lowerEcho(p *tsc.Program) (*emit.Unit, []diag.Diagnostic) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "echo.go", echoSource, parser.SkipObjectResolution)
	if err != nil {
		return nil, []diag.Diagnostic{diag.Internal.Global("%v", err)}
	}
	u := emit.NewUnit(f)
	u.Fset = fset
	u.SetPos(f.Decls[1], emit.Pos{File: p.UserFiles()[0].FileName().AsString(), Line: 1, Col: 1})
	return u, nil
}

var echoPipeline = driver.Pipeline{Lower: lowerEcho}

func TestCheckExitCodes(t *testing.T) {
	clean := writeProject(t, "console.log(1 + 2);\n")
	typeError := writeProject(t, "const n: number = 1;\nconst s: string = n;\n")

	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStderr string // a substring, or "" for none
	}{
		{"clean", []string{"check", "-p", clean}, 0, ""},
		{"clean tsconfig.json", []string{"check", "--p", filepath.Join(clean, "tsconfig.json")}, 0, ""},
		{"type error", []string{"check", "-p", typeError}, 1, "main.wsl.ts(2,7): error TS2322: Type 'number' is not assignable to type 'string'.\n"},
		{"missing project", []string{"check", "-p", filepath.Join(clean, "nope", "tsconfig.json")}, 1, "error TS5083: Cannot read file"},
		{"bad flag", []string{"check", "-x"}, 2, "flag provided but not defined: -x"},
		{"extra argument", []string{"check", "-p", clean, "extra"}, 2, `unexpected argument "extra"`},
		{"no command", nil, 2, "Usage:"},
		{"unknown command", []string{"frobnicate"}, 2, `unknown command "frobnicate"`},
		{"help flag", []string{"check", "-h"}, 0, "usage: weasel check"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := invoke(t, driver.Default, "", tt.args...)
			if code != tt.wantCode {
				t.Errorf("exit code %d, want %d; stderr:\n%s", code, tt.wantCode, stderr)
			}
			if stdout != "" {
				t.Errorf("unexpected stdout:\n%s", stdout)
			}
			if tt.wantStderr == "" && stderr != "" || !strings.Contains(stderr, tt.wantStderr) {
				t.Errorf("stderr:\n%s\nwant it to contain %q", stderr, tt.wantStderr)
			}
		})
	}
}

func TestHelp(t *testing.T) {
	code, stdout, stderr := invoke(t, driver.Default, "", "help")
	if code != 0 || !strings.Contains(stdout, "Commands:") || stderr != "" {
		t.Errorf("exit %d, stdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
}

// lowerBroken stands in for a lowering with a bug: the Go it produces calls
// an undefined function, at line 2, column 5 of the entry file.
func lowerBroken(p *tsc.Program) (*emit.Unit, []diag.Diagnostic) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "broken.go", "package main\n\nfunc main() {\n\tundefinedFunction()\n}\n", parser.SkipObjectResolution)
	if err != nil {
		return nil, []diag.Diagnostic{diag.Internal.Global("%v", err)}
	}
	u := emit.NewUnit(f)
	u.Fset = fset
	u.SetPos(f.Decls[0].(*ast.FuncDecl).Body.List[0], emit.Pos{File: p.UserFiles()[0].FileName().AsString(), Line: 2, Col: 5})
	return u, nil
}

// TestSelfCheckFailure: a go/types error in the generated code is an
// internal error at the TypeScript position, with exit code 2, and nothing
// is built.
func TestSelfCheckFailure(t *testing.T) {
	dir := writeProject(t, "console.log(1);\nif (true) {\n    console.log(2);\n}\n")
	exe := filepath.Join(dir, "prog")
	for _, args := range [][]string{{"build", "-p", dir, "-o", exe}, {"run", "-p", dir}} {
		code, stdout, stderr := invoke(t, driver.Pipeline{Lower: lowerBroken}, "", args...)
		want := "main.wsl.ts(2,5): error WSL9002: The generated Go code does not type-check: undefined: undefinedFunction\n"
		if code != 2 || stdout != "" || !strings.HasSuffix(stderr, want) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want exit 2 and %q", args[0], code, stdout, stderr, want)
		}
	}
	if _, err := os.Stat(exe); err == nil {
		t.Error("an executable was built")
	}
}

// TestRunDefault builds and runs a program with the real compiler, and a
// program that traps, which exits with the trap's code and reports the
// TypeScript line.
func TestRunDefault(t *testing.T) {
	buildsGo(t)
	dir := writeProject(t, "const xs = [1, 2];\nconsole.log(xs.length);\nxs[5] = 1;\n")
	code, stdout, stderr := invoke(t, driver.Default, "", "run", "-p", dir)
	if code != 70 || stdout != "2\n" || !strings.Contains(stderr, "weasel: runtime error: array index 5 out of range for a write (length 2)") ||
		!strings.Contains(stderr, "main.wsl.ts:3") {
		t.Errorf("exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
	}
}

func buildsGo(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go command not found")
	}
}

func TestBuild(t *testing.T) {
	buildsGo(t)
	dir := writeProject(t, "console.log(1);\n")
	out := t.TempDir()
	genDir := filepath.Join(out, "gen")
	exe := filepath.Join(out, "echo")
	code, stdout, stderr := invoke(t, echoPipeline, "", "build", "-p", dir, "--gen-dir", genDir, "-o", exe)
	if code != 0 || stdout != "" || stderr != "" {
		t.Fatalf("exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
	}
	for _, f := range []string{exe, filepath.Join(genDir, "go.mod"), filepath.Join(genDir, "main.go"), filepath.Join(genDir, "rt", "main.go")} {
		if _, err := os.Stat(f); err != nil {
			t.Error(err)
		}
	}
	src, _ := os.ReadFile(filepath.Join(genDir, "main.go"))
	if !strings.Contains(string(src), "//line ") {
		t.Errorf("main.go has no line directive:\n%s", src)
	}
}

// TestRun checks that run passes standard input, output and error through,
// forwards the arguments after --, and exits with the program's exit code.
func TestRun(t *testing.T) {
	buildsGo(t)
	dir := writeProject(t, "console.log(1);\n")
	genDir := filepath.Join(t.TempDir(), "gen")
	code, stdout, stderr := invoke(t, echoPipeline, "line 1\nline 2\n", "run", "-p", dir, "-gen-dir", genDir, "--", "a", "-b", "c d")
	if code != 4 || stdout != "line 1\nline 2\n" || stderr != "a,-b,c d\n" {
		t.Errorf("exit %d, stdout %q, stderr %q; want exit 4, stdin echoed, args a,-b,c d", code, stdout, stderr)
	}

	code, _, stderr = invoke(t, echoPipeline, "", "run", "-p", dir, "-gen-dir", genDir)
	if code != 1 || stderr != "\n" {
		t.Errorf("no arguments: exit %d, stderr %q; want exit 1", code, stderr)
	}

	// Diagnostics stop run before anything runs.
	bad := writeProject(t, "const s: string = 1;\n")
	code, stdout, stderr = invoke(t, echoPipeline, "", "run", "-p", bad)
	if code != 1 || stdout != "" || !strings.Contains(stderr, "error TS2322") {
		t.Errorf("type error: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// TestSumWithoutNode builds the sum program of the conformance corpus
// (testdata/conformance/sum.wsl.ts, the example of WSL-A-0002 with top-level
// code that logs its results) with weasel build, then runs the executable
// with a PATH on which there is no node, nor any other command: the
// executable must not need Node.js. TestConformance checks the same output
// against Node.js.
func TestSumWithoutNode(t *testing.T) {
	buildsGo(t)
	src, err := os.ReadFile(filepath.Join("..", "..", "testdata", "conformance", "sum.wsl.ts"))
	if err != nil {
		t.Fatal(err)
	}
	dir := writeProject(t, string(src))
	out := t.TempDir()
	exe := filepath.Join(out, "sum")
	code, stdout, stderr := invoke(t, driver.Default, "", "build", "-p", dir, "-gen-dir", filepath.Join(out, "gen"), "-o", exe)
	if code != 0 || stdout != "" || stderr != "" {
		t.Fatalf("build: exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
	}

	// From here on, PATH names only an empty directory.
	t.Setenv("PATH", t.TempDir())
	if p, err := exec.LookPath("node"); err == nil {
		t.Fatalf("node is still found on PATH, at %s", p)
	}
	cmd := exec.Command(exe)
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &outBuf, &errBuf
	if err := cmd.Run(); err != nil {
		t.Fatalf("running %s without node on PATH: %v; stderr:\n%s", exe, err, errBuf.String())
	}
	const want = "6\n0\n0.6000000000000001\n7\n"
	if got := outBuf.String(); got != want || errBuf.Len() != 0 || cmd.ProcessState.ExitCode() != 0 {
		t.Errorf("exit %d, stdout %q, stderr %q; want exit 0, stdout %q and no stderr", cmd.ProcessState.ExitCode(), got, errBuf.String(), want)
	}
}
