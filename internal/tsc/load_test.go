package tsc_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
)

// load loads testdata/<fixture> and returns the program and its diagnostics
// with file names relative to the fixture directory.
func load(t *testing.T, fixture string) (*tsc.Program, []diag.Diagnostic) {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("testdata", fixture))
	if err != nil {
		t.Fatal(err)
	}
	p, ds := tsc.Load(context.Background(), filepath.Join(dir, "tsconfig.json"))
	if p != nil {
		t.Cleanup(p.Close)
	}
	for i := range ds {
		ds[i] = ds[i].RelativeTo(dir)
	}
	return p, ds
}

// formatted formats ds one per line, for comparisons and failure messages.
func formatted(ds []diag.Diagnostic) string { return diag.FormatAll(ds) }

func TestLoadClean(t *testing.T) {
	p, ds := load(t, "clean")
	if len(ds) != 0 {
		t.Fatalf("want no diagnostics, got:\n%s", formatted(ds))
	}
	if p == nil {
		t.Fatal("Load returned a nil Program")
	}
	files := p.UserFiles()
	if len(files) != 1 || filepath.Base(files[0].FileName().AsString()) != "main.wsl.ts" {
		t.Fatalf("UserFiles: want [main.wsl.ts], got %d files", len(files))
	}
	if !strings.HasSuffix(p.ConfigPath(), "/testdata/clean/tsconfig.json") {
		t.Errorf("ConfigPath = %q", p.ConfigPath())
	}
}

func TestLoadDirectory(t *testing.T) {
	p, ds := tsc.Load(context.Background(), filepath.Join("testdata", "clean"))
	if p == nil || len(ds) != 0 {
		t.Fatalf("loading a directory: want its tsconfig.json loaded cleanly, got program %v and:\n%s", p != nil, formatted(ds))
	}
	p.Close()
}

func TestLoadTypeError(t *testing.T) {
	p, ds := load(t, "type_error")
	if p == nil {
		t.Fatal("a program with type errors must still be returned")
	}
	want := diag.Diagnostic{
		File: "main.wsl.ts", Line: 2, Col: 7, Code: "TS2322", Category: diag.Error,
		Message: "Type 'number | undefined' is not assignable to type 'number'.\n  Type 'undefined' is not assignable to type 'number'.",
	}
	if len(ds) == 0 || ds[0] != want {
		t.Fatalf("first diagnostic:\n got %v\nwant %v", ds, want)
	}
	if !diag.HasErrors(ds) {
		t.Error("HasErrors = false")
	}
}

func TestLoadMissingConfig(t *testing.T) {
	p, ds := tsc.Load(context.Background(), filepath.Join("testdata", "does-not-exist", "tsconfig.json"))
	if p != nil {
		t.Error("want a nil Program for a missing tsconfig.json")
	}
	if len(ds) != 1 || ds[0].Code != "TS5083" || !strings.Contains(ds[0].Message, "Cannot read file") {
		t.Fatalf("want one TS5083 'Cannot read file' diagnostic, got:\n%s", formatted(ds))
	}
}

func TestLoadEmptyPath(t *testing.T) {
	p, ds := tsc.Load(context.Background(), "")
	if p != nil || len(ds) != 1 || ds[0].Code != diag.InvalidProjectPath.ID {
		t.Fatalf("want a nil Program and %s, got:\n%s", diag.InvalidProjectPath.ID, formatted(ds))
	}
}

func TestLoadInvalidConfig(t *testing.T) {
	_, ds := load(t, "invalid_json")
	if len(ds) == 0 || ds[0].File != "tsconfig.json" || ds[0].Code != "TS1136" {
		t.Fatalf("want a syntax error in tsconfig.json first, got:\n%s", formatted(ds))
	}
}

// TestRequiredOptions checks the WSL1001 diagnostics for each way of not
// enabling an option the subset requires.
func TestRequiredOptions(t *testing.T) {
	tests := []struct {
		fixture string
		want    []string // formatted WSL diagnostics
	}{
		{"missing_strict", []string{
			"tsconfig.json(2,5): error WSL1001: Compiler option 'strict' must be set to true: weasel-ts compiles only strictly checked programs.",
		}},
		{"strict_false", []string{
			"tsconfig.json(3,19): error WSL1001: Compiler option 'strict' must be set to true: weasel-ts compiles only strictly checked programs.",
			// exactOptionalPropertyTypes needs strictNullChecks (TS5052),
			// so the fixture leaves it out.
			"tsconfig.json(2,5): error WSL1001: Compiler option 'exactOptionalPropertyTypes' must be set to true: weasel-ts relies on an optional property 'p?: T' being either missing or a 'T'.",
		}},
		{"missing_unchecked", []string{
			"tsconfig.json(2,5): error WSL1001: Compiler option 'noUncheckedIndexedAccess' must be set to true: weasel-ts relies on index reads having type 'T | undefined'.",
		}},
		{"strict_family_off", []string{
			"tsconfig.json(2,5): error WSL1001: Compiler option 'exactOptionalPropertyTypes' must be set to true: weasel-ts relies on an optional property 'p?: T' being either missing or a 'T'.",
			"tsconfig.json(5,29): error WSL1001: Compiler option 'strictNullChecks' must not be set to false: weasel-ts requires every check that 'strict' enables.",
		}},
		{"no_compiler_options", []string{
			"tsconfig.json(1,1): error WSL1001: Compiler option 'strict' must be set to true: weasel-ts compiles only strictly checked programs.",
			"tsconfig.json(1,1): error WSL1001: Compiler option 'noUncheckedIndexedAccess' must be set to true: weasel-ts relies on index reads having type 'T | undefined'.",
			"tsconfig.json(1,1): error WSL1001: Compiler option 'exactOptionalPropertyTypes' must be set to true: weasel-ts relies on an optional property 'p?: T' being either missing or a 'T'.",
		}},
		{"missing_exact_optional", []string{
			"tsconfig.json(5,39): error WSL1001: Compiler option 'exactOptionalPropertyTypes' must be set to true: weasel-ts relies on an optional property 'p?: T' being either missing or a 'T'.",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			p, ds := load(t, tt.fixture)
			if p == nil {
				t.Fatal("Load returned a nil Program")
			}
			var got []string
			for _, d := range ds {
				if d.Code == diag.RequiredOption.ID {
					got = append(got, diag.Format(d))
				} else {
					t.Errorf("unexpected diagnostic: %v", d)
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}
}

func TestMultipleSourceFiles(t *testing.T) {
	p, ds := load(t, "two_files")
	if p == nil {
		t.Fatal("Load returned a nil Program")
	}
	want := "error WSL1002: The program has 2 source files (main.wsl.ts, other.wsl.ts), but weasel-ts supports only single-file programs."
	if len(ds) != 1 || diag.Format(ds[0]) != want {
		t.Fatalf("got:\n%s\nwant:\n%s", formatted(ds), want)
	}
	if _, ok := diag.Lookup(ds[0].Code); !ok {
		t.Errorf("%s is not a registered code", ds[0].Code)
	}
}

// TestSumQueries runs the checker queries on the sum example of WSL-A-0002.
func TestSumQueries(t *testing.T) {
	p, ds := load(t, "sum")
	if len(ds) != 0 {
		t.Fatalf("want no diagnostics, got:\n%s", formatted(ds))
	}
	c := p.Checker()
	file := p.UserFiles()[0]
	fn := file.Statements.Nodes[0]
	if !ast.IsFunctionDeclaration(fn) {
		t.Fatalf("first statement is %v, want a function declaration", fn.Kind)
	}

	sig := c.SignatureFromDeclaration(fn)
	if sig.IsZero() || sig.Declaration() != fn {
		t.Fatal("SignatureFromDeclaration: no signature for sum")
	}
	ret := c.ReturnTypeOfSignature(sig)
	if ret.Kind() != tsc.KindNumber || c.TypeToString(ret) != "number" {
		t.Errorf("inferred return type: got %s (%v), want number", c.TypeToString(ret), ret.Kind())
	}

	params := sig.Parameters()
	if len(params) != 1 || params[0].Name() != "xs" {
		t.Fatalf("parameters: got %d, want [xs]", len(params))
	}
	xsName := fn.Parameters()[0].Name()
	if s := c.SymbolAtLocation(xsName); s != params[0] {
		t.Errorf("SymbolAtLocation(xs) = %q, want the parameter symbol of the signature", s.Name())
	}
	xs := c.TypeAtLocation(xsName)
	if c.TypeToString(xs) != "number[]" || xs.Kind() != tsc.KindObject || !c.IsArrayType(xs) {
		t.Fatalf("type of xs: got %s (%v), want an array type number[]", c.TypeToString(xs), xs.Kind())
	}
	if xs != c.TypeOfSymbol(params[0]) {
		t.Error("TypeAtLocation(xs) and TypeOfSymbol(xs) differ")
	}
	elem := c.ElementTypeOfArrayType(xs)
	if elem.Kind() != tsc.KindNumber || c.TypeToString(elem) != "number" {
		t.Errorf("element type of xs: got %s (%v), want number", c.TypeToString(elem), elem.Kind())
	}
	if args := c.TypeArguments(xs); len(args) != 1 || args[0] != elem {
		t.Errorf("TypeArguments(number[]): got %d arguments, want [number]", len(args))
	}
	if c.IsArrayType(elem) || !c.ElementTypeOfArrayType(elem).IsZero() {
		t.Error("number must not be an array type")
	}
}

// TestQueries covers the remaining queries on the clean fixture: union
// members, the contextual type and the resolved signature of a call.
func TestQueries(t *testing.T) {
	p, ds := load(t, "clean")
	if len(ds) != 0 {
		t.Fatalf("want no diagnostics, got:\n%s", formatted(ds))
	}
	c := p.Checker()
	file := p.UserFiles()[0]

	// const xs: number[] = [1, 2, 3];
	xsDecl := variable(t, file, "xs")
	ctx := c.ContextualType(xsDecl.Initializer())
	if c.TypeToString(ctx) != "number[]" {
		t.Errorf("contextual type of [1, 2, 3]: got %s, want number[]", c.TypeToString(ctx))
	}

	// const first = xs[0];  (number | undefined under noUncheckedIndexedAccess)
	first := c.TypeAtLocation(variable(t, file, "first").Name())
	if first.Kind() != tsc.KindUnion || c.TypeToString(first) != "number | undefined" {
		t.Fatalf("type of first: got %s (%v), want the union number | undefined", c.TypeToString(first), first.Kind())
	}
	var kinds []tsc.TypeKind
	for _, m := range first.UnionMembers() {
		kinds = append(kinds, m.Kind())
	}
	slices.Sort(kinds)
	if !slices.Equal(kinds, []tsc.TypeKind{tsc.KindUndefined, tsc.KindNumber}) {
		t.Errorf("union members of first: got %v, want [undefined number]", kinds)
	}
	if c.TypeAtLocation(variable(t, file, "xs").Name()).UnionMembers() != nil {
		t.Error("UnionMembers of a non-union must be nil")
	}

	// console.log(`total: ${total}`);
	call := file.Statements.Nodes[len(file.Statements.Nodes)-1].Expression()
	if !ast.IsCallExpression(call) {
		t.Fatalf("last statement is not a call: %v", call.Kind)
	}
	sig := c.ResolvedSignature(call)
	if sig.IsZero() || sig.Declaration() == nil || !sig.HasRestParameter() {
		t.Fatal("ResolvedSignature(console.log(…)): want the declared signature log(...data: any[]): void")
	}
	if ret := c.ReturnTypeOfSignature(sig); ret.Kind() != tsc.KindVoid {
		t.Errorf("return type of console.log: got %s, want void", c.TypeToString(ret))
	}
}

// TestTypeKinds checks the classification of each kind of type, using the
// variables of the kinds fixture, named v<Kind>.
func TestTypeKinds(t *testing.T) {
	p, ds := load(t, "kinds")
	if len(ds) != 0 {
		t.Fatalf("want no diagnostics, got:\n%s", formatted(ds))
	}
	c := p.Checker()
	file := p.UserFiles()[0]
	want := map[string]tsc.TypeKind{
		"vAny":             tsc.KindAny,
		"vUnknown":         tsc.KindUnknown,
		"vNever":           tsc.KindNever,
		"vVoid":            tsc.KindVoid,
		"vUndefined":       tsc.KindUndefined,
		"vNull":            tsc.KindNull,
		"vNumber":          tsc.KindNumber,
		"vNumberLiteral":   tsc.KindNumberLiteral,
		"vString":          tsc.KindString,
		"vStringLiteral":   tsc.KindStringLiteral,
		"vTemplateLiteral": tsc.KindTemplateLiteral,
		"vBoolean":         tsc.KindBoolean,
		"vBooleanLiteral":  tsc.KindBooleanLiteral,
		"vBigInt":          tsc.KindBigInt,
		"vBigIntLiteral":   tsc.KindBigIntLiteral,
		"vSymbol":          tsc.KindSymbol,
		"vEnum":            tsc.KindEnum,
		"vUnion":           tsc.KindUnion,
		"vOptional":        tsc.KindUnion,
		"vIntersection":    tsc.KindIntersection,
		"vArray":           tsc.KindObject,
		"vFunction":        tsc.KindObject,
		"vNonPrimitive":    tsc.KindNonPrimitive,
	}
	for name, kind := range want {
		ty := c.TypeAtLocation(variable(t, file, name).Name())
		if ty.Kind() != kind {
			t.Errorf("%s: %s classified as %v, want %v", name, c.TypeToString(ty), ty.Kind(), kind)
		}
	}

	// boolean | undefined is flattened to true | false | undefined.
	optional := c.TypeAtLocation(variable(t, file, "vOptional").Name())
	if n := len(optional.UnionMembers()); n != 3 {
		t.Errorf("boolean | undefined: got %d union members, want 3", n)
	}

	// function identity<T>(value: T): T  and  function key<T>(k: keyof T)
	for _, tt := range []struct {
		fn   string
		kind tsc.TypeKind
	}{{"identity", tsc.KindTypeParameter}, {"key", tsc.KindOther}} {
		fn := function(t, file, tt.fn)
		param := c.TypeAtLocation(fn.Parameters()[0].Name())
		if param.Kind() != tt.kind {
			t.Errorf("parameter of %s: %s classified as %v, want %v", tt.fn, c.TypeToString(param), param.Kind(), tt.kind)
		}
	}

	if (tsc.Type{}).Kind() != tsc.KindInvalid || c.TypeToString(tsc.Type{}) != "<no type>" {
		t.Error("the zero Type must be KindInvalid")
	}
}

// variable returns the declaration of the top-level variable name.
func variable(t *testing.T, file *ast.SourceFile, name string) *ast.Node {
	t.Helper()
	for _, s := range file.Statements.Nodes {
		if !ast.IsVariableStatement(s) {
			continue
		}
		for _, d := range s.AsVariableStatement().DeclarationList.AsVariableDeclarationList().Declarations.Nodes {
			if d.Name().Text() == name {
				return d
			}
		}
	}
	t.Fatalf("no variable %s", name)
	return nil
}

// function returns the top-level function declaration name.
func function(t *testing.T, file *ast.SourceFile, name string) *ast.Node {
	t.Helper()
	for _, s := range file.Statements.Nodes {
		if ast.IsFunctionDeclaration(s) && s.Name().Text() == name {
			return s
		}
	}
	t.Fatalf("no function %s", name)
	return nil
}

// writeProject writes files (relative paths, '/' separators) into a fresh
// directory with a tsconfig.json that sets the required options and the
// given "types", loads it, and returns the diagnostics relative to the
// directory.
func writeProject(t *testing.T, types string, files map[string]string) []diag.Diagnostic {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	files["tsconfig.json"] = `{"compilerOptions": {"strict": true, "noUncheckedIndexedAccess": true, "exactOptionalPropertyTypes": true, "types": [` + types + `]}}`
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p, ds := tsc.Load(context.Background(), dir)
	if p != nil {
		p.Close()
	}
	for i := range ds {
		ds[i] = ds[i].RelativeTo(dir)
	}
	return ds
}

// TestSourceFileNames checks WSL1005: the project's files must be weasel
// source files, named *.wsl.ts, but the lib files and declaration files from
// node_modules (@types) are not the project's.
func TestSourceFileNames(t *testing.T) {
	ds := writeProject(t, "", map[string]string{"main.ts": "console.log(1);\n"})
	want := "main.ts(1,1): error WSL1005: 'main.ts' is not a weasel source file: weasel source files end in '.wsl.ts'. Rename it to 'main.wsl.ts'.\n"
	if got := formatted(ds); got != want {
		t.Errorf("an untagged root file:\n got %s\nwant %s", got, want)
	}

	ds = writeProject(t, `"thing"`, map[string]string{
		"src/main.wsl.ts":                        "console.log(thing);\n",
		"node_modules/@types/thing/index.d.ts":   "declare const thing: number;\n",
		"node_modules/@types/thing/package.json": `{"name": "@types/thing", "version": "1.0.0", "types": "index.d.ts"}`,
	})
	if len(ds) != 0 {
		t.Errorf("an @types package: want no diagnostics, got:\n%s", formatted(ds))
	}

	ds = writeProject(t, "", map[string]string{"main.wsl.ts": "console.log(thing);\n", "types/thing.d.ts": "declare const thing: number;\n"})
	want = "types/thing.d.ts(1,1): error WSL1005: 'types/thing.d.ts' is a declaration file, which weasel programs do not support yet: declare the types in a weasel source file, whose name ends in '.wsl.ts'.\n"
	if got := formatted(ds); got != want {
		t.Errorf("a declaration file of the project:\n got %s\nwant %s", got, want)
	}
}
