package typemap_test

import (
	"fmt"
	"go/ast"
	"go/token"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/emit"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/names"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// TestGoTypesCheck declares a package-level variable of every supported Go
// type of mapCases, and applies every conversion to a variable of its from
// type, and the struct of every data shape, then runs emit's self-check (go/types against the real runtime
// package): GoType and Apply must produce Go that type-checks.
func TestGoTypesCheck(t *testing.T) {
	src := "interface Point { x: number; y: number }\n"
	for i, tc := range mapCases {
		if tc.want != "" {
			src += fmt.Sprintf("declare const v%d: %s;\n", i, tc.ts)
		}
	}
	p := load(t, src)
	m := typemap.New(p.Checker())

	var decls []ast.Decl
	varDecl := func(name string, typ ast.Expr, value ast.Expr) {
		spec := &ast.ValueSpec{Names: []*ast.Ident{ast.NewIdent(name)}, Type: typ}
		if value != nil {
			spec.Values = []ast.Expr{value}
		}
		decls = append(decls, &ast.GenDecl{Tok: token.VAR, Specs: []ast.Spec{spec}})
	}
	for i, tc := range mapCases {
		if tc.want == "" {
			continue
		}
		rep, err := m.Of(declaredType(t, p, fmt.Sprintf("v%d", i)))
		if err != nil {
			t.Fatal(err)
		}
		varDecl(fmt.Sprintf("v%d", i), rep.GoType(), nil)
	}

	reps := []typemap.Rep{
		typemap.Float64, typemap.Bool, typemap.String,
		typemap.ArrayOf(typemap.String),
		typemap.FuncOf([]typemap.Rep{typemap.Float64}, typemap.Void),
	}
	n := 0
	convert := func(from, to typemap.Rep, x ast.Expr) {
		conv, ok := typemap.Convert(from, to)
		if !ok {
			t.Fatalf("no conversion from %s to %s", from, to)
		}
		typ := to
		if !to.HasGoType() {
			typ = from // a value narrowed to undefined keeps its representation
		}
		n++
		varDecl("c"+strconv.Itoa(n), typ.GoType(), conv.Apply(x, to))
	}
	for i, r := range reps {
		opt := r
		if r.IsValue() {
			opt = typemap.OptOf(r)
		}
		from, optVar := fmt.Sprintf("r%d", i), fmt.Sprintf("o%d", i)
		varDecl(from, r.GoType(), nil)
		varDecl(optVar, opt.GoType(), nil)
		convert(r, r, ast.NewIdent(from))
		convert(opt, r, ast.NewIdent(optVar))
		convert(r, opt, ast.NewIdent(from))
		convert(typemap.Undefined, opt, ast.NewIdent("unused"))
		convert(opt, typemap.Undefined, ast.NewIdent(optVar))
	}

	m.NameShapes(names.NewScope(nil).Fresh)
	for _, s := range m.Shapes() {
		decls = append(decls, s.GoDecl())
	}
	for _, i := range m.Ifaces() {
		decls = append(decls, i.GoDecl())
	}
	main := &ast.FuncDecl{Name: ast.NewIdent("main"), Type: &ast.FuncType{}, Body: &ast.BlockStmt{}}
	imp := &ast.GenDecl{Tok: token.IMPORT, Specs: []ast.Spec{&ast.ImportSpec{Path: &ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(emit.RTImportPath)}}}}
	file := &ast.File{Name: ast.NewIdent("main"), Decls: append(append([]ast.Decl{imp}, decls...), main)}
	out, ds := emit.Generate(emit.NewUnit(file), filepath.Join(t.TempDir(), "gen"))
	if len(ds) > 0 {
		t.Fatalf("self-check:\n%s", diag.FormatAll(ds))
	}
	if testing.Verbose() {
		t.Logf("%s", out)
	}
}
