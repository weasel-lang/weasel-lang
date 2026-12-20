package driver_test

import (
	"context"
	"go/ast"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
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

// lowerHello stands in for the lowering: whatever the program, it lowers
// to console.log("hello") at the start of the entry file.
func lowerHello(p *tsc.Program) (*emit.Unit, []diag.Diagnostic) {
	log := &ast.ExprStmt{X: &ast.CallExpr{
		Fun:  &ast.SelectorExpr{X: ast.NewIdent("rt"), Sel: ast.NewIdent("ConsoleLog")},
		Args: []ast.Expr{&ast.BasicLit{Kind: token.STRING, Value: strconv.Quote("hello")}},
	}}
	body := &ast.FuncLit{Type: &ast.FuncType{}, Body: &ast.BlockStmt{List: []ast.Stmt{log}}}
	file := &ast.File{Name: ast.NewIdent("main"), Decls: []ast.Decl{
		&ast.GenDecl{Tok: token.IMPORT, Specs: []ast.Spec{&ast.ImportSpec{Path: &ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(emit.RTImportPath)}}}},
		&ast.FuncDecl{Name: ast.NewIdent("main"), Type: &ast.FuncType{}, Body: &ast.BlockStmt{List: []ast.Stmt{
			&ast.ExprStmt{X: &ast.CallExpr{Fun: &ast.SelectorExpr{X: ast.NewIdent("rt"), Sel: ast.NewIdent("Main")}, Args: []ast.Expr{body}}},
		}}},
	}}
	u := emit.NewUnit(file)
	u.SetPos(log, emit.Pos{File: p.UserFiles()[0].FileName().AsString(), Line: 1, Col: 1})
	return u, nil
}

func TestCheck(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name, main string
		wantCode   int
		wantDiag   string
	}{
		{"clean", "console.log(1 + 2);\n", 0, ""},
		{"type error", "const s: string = 42;\n", 1, "main.wsl.ts(1,7): error TS2322: Type 'number' is not assignable to type 'string'."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := writeProject(t, tt.main)
			ds := driver.Default.Check(ctx, dir)
			if got := driver.ExitCode(ds); got != tt.wantCode {
				t.Errorf("exit code %d, want %d; diagnostics:\n%s", got, tt.wantCode, diag.FormatAll(ds))
			}
			if tt.wantDiag != "" && (len(ds) == 0 || ds[0].RelativeTo(dir).String() != tt.wantDiag) {
				t.Errorf("diagnostics:\n%s\nwant first: %s", diag.FormatAll(ds), tt.wantDiag)
			}
		})
	}
	if ds := driver.Default.Check(ctx, filepath.Join(t.TempDir(), "missing")); driver.ExitCode(ds) != 1 {
		t.Errorf("a missing project: want exit code 1, got:\n%s", diag.FormatAll(ds))
	}
}

func TestValidateRunsOnlyOnCleanPrograms(t *testing.T) {
	ctx := context.Background()
	calls := 0
	pl := driver.Pipeline{
		Validate: func(p *tsc.Program) []diag.Diagnostic {
			calls++
			return []diag.Diagnostic{diag.Internal.Global("validated")}
		},
		Lower: func(*tsc.Program) (*emit.Unit, []diag.Diagnostic) {
			t.Error("Lower ran on a program that failed validation")
			return nil, nil
		},
	}
	if ds := pl.Check(ctx, writeProject(t, "const s: string = 42;\n")); calls != 0 || len(ds) == 0 {
		t.Errorf("Validate ran on a program with type errors (%d calls)", calls)
	}
	if ds := pl.Check(ctx, writeProject(t, "1;\n")); calls != 1 || len(ds) != 1 || ds[0].Message != "validated" {
		t.Errorf("Check: %d calls, diagnostics:\n%s", calls, diag.FormatAll(ds))
	}
	if _, ds := pl.Build(ctx, driver.BuildOptions{Project: writeProject(t, "1;\n")}); len(ds) != 1 {
		t.Errorf("Build: diagnostics:\n%s", diag.FormatAll(ds))
	}
}

// TestBuildWithoutLowering checks the stand-in for a pipeline without a
// lowering: an internal error, before anything is written.
func TestBuildWithoutLowering(t *testing.T) {
	dir := writeProject(t, "console.log(1);\n")
	pl := driver.Pipeline{Validate: driver.Default.Validate}
	res, ds := pl.Build(context.Background(), driver.BuildOptions{Project: dir, OutputDir: dir})
	if len(ds) != 1 || ds[0].Code != diag.NotImplemented.ID || driver.ExitCode(ds) != 2 {
		t.Errorf("want one WSL9004 and exit code 2, got:\n%s", diag.FormatAll(ds))
	}
	if res != (driver.Result{}) {
		t.Errorf("a failed build returned %+v", res)
	}
	if _, err := os.Stat(filepath.Join(dir, ".weasel")); err == nil {
		t.Error("a failed build wrote the generation directory")
	}
}

// TestBuildOutputUnusable checks that a generation directory that weasel
// must not replace is reported as WSL1004, before go build runs.
func TestBuildOutputUnusable(t *testing.T) {
	dir := writeProject(t, "console.log(\"hello\");\n")
	foreign := t.TempDir()
	if err := os.WriteFile(filepath.Join(foreign, "important.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	pl := driver.Pipeline{Lower: lowerHello}
	_, ds := pl.Build(context.Background(), driver.BuildOptions{Project: dir, GenDir: foreign, OutputDir: dir})
	if len(ds) != 1 || ds[0].Code != diag.OutputUnusable.ID || driver.ExitCode(ds) != 1 {
		t.Errorf("want one WSL1004 and exit code 1, got:\n%s", diag.FormatAll(ds))
	}
}

// TestDefaultValidates checks that the default pipeline runs the subset
// validator after tsc, and that its errors stop the build before lowering.
func TestDefaultValidates(t *testing.T) {
	ctx := context.Background()
	dir := writeProject(t, "var x = 1;\nconsole.log(x);\n")
	want := "main.wsl.ts(1,1): error WSL2002: 'var' declarations are not supported yet: declare the variable with 'let' or 'const'."
	ds := driver.Default.Check(ctx, dir)
	if len(ds) != 1 || ds[0].RelativeTo(dir).String() != want || driver.ExitCode(ds) != 1 {
		t.Errorf("Check: got\n%s\nwant %s", diag.FormatAll(ds), want)
	}
	pl := driver.Default
	pl.Lower = func(*tsc.Program) (*emit.Unit, []diag.Diagnostic) {
		t.Error("Lower ran on a program that failed validation")
		return nil, nil
	}
	_, ds = pl.Build(ctx, driver.BuildOptions{Project: dir, OutputDir: dir})
	if len(ds) != 1 || ds[0].Code != diag.UnsupportedSyntax.ID {
		t.Errorf("Build: got\n%s", diag.FormatAll(ds))
	}
	// tsc's errors come first and stop the pipeline before validation: the
	// 'var' is not reported.
	ds = driver.Default.Check(ctx, writeProject(t, "var x: string = 1;\n"))
	if len(ds) != 1 || ds[0].Code != "TS2322" {
		t.Errorf("Check with a type error: got\n%s", diag.FormatAll(ds))
	}
}

func TestBuild(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go command not found")
	}
	ctx := context.Background()
	pl := driver.Pipeline{Lower: lowerHello}

	// Defaults: the generation directory in the project, the executable
	// in the current directory, named after the entry file.
	dir := writeProject(t, "console.log(\"hello\");\n")
	cwd := t.TempDir()
	t.Chdir(cwd)
	res, ds := pl.Build(ctx, driver.BuildOptions{Project: filepath.Join(dir, "tsconfig.json")})
	if len(ds) > 0 {
		t.Fatalf("Build:\n%s", diag.FormatAll(ds))
	}
	if want := filepath.Join(dir, ".weasel", "gen"); res.GenDir != want {
		t.Errorf("GenDir = %s, want %s", res.GenDir, want)
	}
	if want := filepath.Join(cwd, driver.ExeName("main.wsl.ts")); !sameFile(t, res.Exe, want) {
		t.Errorf("Exe = %s, want %s", res.Exe, want)
	}
	out, err := exec.Command(res.Exe).Output()
	if err != nil || string(out) != "hello\n" {
		t.Errorf("running the program: %q, %v", out, err)
	}
	if _, err := os.Stat(filepath.Join(res.GenDir, "main.go")); err != nil {
		t.Error(err)
	}

	// Both given, relative to the current directory.
	res, ds = pl.Build(ctx, driver.BuildOptions{Project: dir, GenDir: "gen", Output: "bin/prog"})
	if len(ds) > 0 {
		t.Fatalf("Build:\n%s", diag.FormatAll(ds))
	}
	if !sameFile(t, res.GenDir, filepath.Join(cwd, "gen")) || !sameFile(t, res.Exe, filepath.Join(cwd, "bin", "prog")) {
		t.Errorf("got %+v", res)
	}
	if _, err := os.Stat(res.Exe); err != nil {
		t.Error(err)
	}
}

// TestGenerate checks that Generate renders the main.go that Build would
// write, with directives relative to the generation directory, and writes
// nothing.
func TestGenerate(t *testing.T) {
	ctx := context.Background()
	pl := driver.Pipeline{Lower: lowerHello}
	dir := writeProject(t, "console.log(\"hello\");\n")
	src, ds := pl.Generate(ctx, dir, "")
	if len(ds) > 0 {
		t.Fatalf("Generate:\n%s", diag.FormatAll(ds))
	}
	for _, want := range []string{"rt.ConsoleLog(\"hello\")", "/*line ../../main.wsl.ts:1:1*/"} {
		if !strings.Contains(string(src), want) {
			t.Errorf("main.go does not contain %q:\n%s", want, src)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, ".weasel")); err == nil {
		t.Error("Generate wrote the generation directory")
	}
	src, ds = pl.Generate(ctx, dir, filepath.Join(dir, "a", "b", "c"))
	if len(ds) > 0 || !strings.Contains(string(src), "/*line ../../../main.wsl.ts:1:1*/") {
		t.Errorf("Generate with a gen dir: %s\n%s", diag.FormatAll(ds), src)
	}
	if src, ds := driver.Default.Generate(ctx, dir, ""); len(ds) != 0 || !strings.Contains(string(src), `rt.ConsoleLog("hello")`) {
		t.Errorf("the default pipeline: got:\n%s\n%s", diag.FormatAll(ds), src)
	}
	if src, ds := pl.Generate(ctx, writeProject(t, "const s: string = 1;\n"), ""); src != nil || !diag.HasErrors(ds) {
		t.Errorf("a type error: got source %q and:\n%s", src, diag.FormatAll(ds))
	}
}

// sameFile reports whether a and b are the same path once symbolic links in
// their directories are resolved (t.TempDir is under a link on macOS).
func sameFile(t *testing.T, a, b string) bool {
	t.Helper()
	resolve := func(p string) string {
		dir, err := filepath.EvalSymlinks(filepath.Dir(p))
		if err != nil {
			return p
		}
		return filepath.Join(dir, filepath.Base(p))
	}
	return resolve(a) == resolve(b)
}

func TestExitCode(t *testing.T) {
	warn := diag.Diagnostic{Code: "TS6133", Category: diag.Warning}
	for _, tt := range []struct {
		ds   []diag.Diagnostic
		want int
	}{
		{nil, 0},
		{[]diag.Diagnostic{warn}, 0},
		{[]diag.Diagnostic{warn, diag.RequiredOption.Global("x")}, 1},
		{[]diag.Diagnostic{diag.RequiredOption.Global("x"), diag.SelfCheck.Global("y")}, 2},
	} {
		if got := driver.ExitCode(tt.ds); got != tt.want {
			t.Errorf("ExitCode(%v) = %d, want %d", tt.ds, got, tt.want)
		}
	}
}

func TestExeName(t *testing.T) {
	for _, tt := range []struct{ entry, want string }{
		{"/p/src/server.wsl.ts", "server"},
		{"/p/src/server.ts", "server"},
		{"/p/src/a.b.ts", "a.b"},
	} {
		if got := strings.TrimSuffix(driver.ExeName(tt.entry), ".exe"); got != tt.want {
			t.Errorf("ExeName(%q) = %q, want %q", tt.entry, got, tt.want)
		}
	}
}
