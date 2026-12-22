package lower

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/subset"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/rtsrc"
)

// namesakes is a program whose functions, variables and classes have the
// names of Go's types and builtins, and of types of its own.
const namesakes = `
interface Shape { r: number }
type Sum = { k: "a"; x: number } | { k: "b"; y: number };
interface Named { name(): string }
class Cat implements Named { name(): string { return "cat"; } }
function any(x: number): number { return x; }
function float64(x: number): number { return x; }
function string(x: number): string { return "s" + x; }
function len(x: number): number { return x; }
function Shape(s: Shape): number { return s.r; }
function Sum(s: Sum): string { return s.k; }
const Named = (n: Named): string => n.name();
const shape: Shape = { r: 1 };
const sum: Sum = { k: "a", x: 1 };
const xs: (number | string)[] = [any(1), float64(2), string(3), len(4), Shape(shape), Sum(sum), Named(new Cat())];
const sums: Sum[] = [sum];
const named: Named[] = [new Cat()];
{
    const Cat = (x: number): number => x;
    const int32 = (x: number): number => x;
    xs.push(Cat(1), int32(2));
}
console.log(xs, sums, named.length);
`

// TestConversions checks isConversion, which decides whether Go orders the
// evaluation of a call's operand, on every call in the Go code generated for
// the test corpus and for namesakes: it must agree with the types that the
// generated file, the runtime package and Go itself declare. A conversion to
// a type it does not know, which it would take for a function call (a
// miscompilation, WSL-T-0054), fails the test, and so does a function that it
// takes for a type (a needless temporary).
func TestConversions(t *testing.T) {
	sources := map[string]string{"namesakes": namesakes}
	for _, kind := range []string{"conformance", "golden"} {
		files, err := filepath.Glob(filepath.Join("..", "..", "testdata", kind, "*.wsl.ts"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no %s cases: %v", kind, err)
		}
		for _, f := range files {
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			sources[kind+"/"+strings.TrimSuffix(filepath.Base(f), ".wsl.ts")] = string(src)
		}
	}
	rt := runtimeTypes(t)
	for name, src := range sources {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checkConversions(t, src, rt)
		})
	}
}

// runtimeTypes returns the names of the types that package rt declares.
func runtimeTypes(t *testing.T) map[string]bool {
	t.Helper()
	srcs, err := rtsrc.Files()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for name, src := range srcs {
		f, err := parser.ParseFile(token.NewFileSet(), name, src, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		declaredTypes(f, out)
	}
	return out
}

// declaredTypes adds the names of the types that f declares to out.
func declaredTypes(f *ast.File, out map[string]bool) {
	for _, d := range f.Decls {
		if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.TYPE {
			for _, s := range g.Specs {
				out[s.(*ast.TypeSpec).Name.Name] = true
			}
		}
	}
}

func checkConversions(t *testing.T, src string, rt map[string]bool) {
	dir := t.TempDir()
	config := `{"compilerOptions": {"strict": true, "exactOptionalPropertyTypes": true, "noUncheckedIndexedAccess": true, "target": "esnext", "module": "esnext"}}`
	for name, content := range map[string]string{"tsconfig.json": config, "main.wsl.ts": src} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p, ds := tsc.Load(context.Background(), dir)
	if p == nil || len(ds) != 0 {
		t.Fatalf("loading:\n%s", diag.FormatAll(ds))
	}
	defer p.Close()
	if ds := subset.Validate(p); len(ds) != 0 {
		t.Fatalf("validating:\n%s", diag.FormatAll(ds))
	}
	l := newLowerer(p, p.UserFiles()[0])
	u := l.lowerFile()
	if len(l.diags) != 0 {
		t.Fatalf("lowering:\n%s", diag.FormatAll(l.diags))
	}

	declared := map[string]bool{}
	declaredTypes(u.File, declared)
	isType := func(fun ast.Expr) bool {
		fun = ast.Unparen(fun)
		switch x := fun.(type) {
		case *ast.IndexExpr:
			fun = x.X
		case *ast.IndexListExpr:
			fun = x.X
		}
		switch x := fun.(type) {
		case *ast.Ident:
			_, predeclared := types.Universe.Lookup(x.Name).(*types.TypeName)
			return predeclared || declared[x.Name]
		case *ast.SelectorExpr:
			pkg, ok := x.X.(*ast.Ident)
			return ok && pkg.Name == "rt" && rt[x.Sel.Name]
		case *ast.FuncLit, *ast.CallExpr:
			return false
		}
		return true // type syntax: *T, []T, func(T)
	}
	ast.Inspect(u.File, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "panic" {
			return true // a statement, never an operand
		}
		if got, want := l.isConversion(call), isType(call.Fun); got != want {
			t.Errorf("isConversion(%s(…)) = %v, want %v", types.ExprString(call.Fun), got, want)
		}
		return true
	})
}
