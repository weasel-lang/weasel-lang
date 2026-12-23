package typemap_test

import (
	"bytes"
	"context"
	"fmt"
	"go/ast"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/names"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

const tsconfig = `{
    "compilerOptions": {
        "strict": true,
        "exactOptionalPropertyTypes": true,
        "noUncheckedIndexedAccess": true
    }
}
`

// load writes a project with tsconfig.json and main.wsl.ts (source) into a
// temporary directory, loads it, and fails the test on any diagnostic.
func load(t *testing.T, source string) *tsc.Program {
	t.Helper()
	dir := t.TempDir()
	for name, content := range map[string]string{"tsconfig.json": tsconfig, "main.wsl.ts": source} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p, ds := tsc.Load(context.Background(), dir)
	if p != nil {
		t.Cleanup(p.Close)
	}
	if len(ds) != 0 {
		t.Fatalf("loading the fixture:\n%s\nsource:\n%s", diag.FormatAll(ds), source)
	}
	return p
}

// declaredType returns the declared type of the variable, parameter or
// function name.
func declaredType(t *testing.T, p *tsc.Program, name string) tsc.Type {
	t.Helper()
	c := p.Checker()
	s := c.SymbolAtLocation(p.Identifiers(name)[0])
	if s.IsZero() {
		t.Fatalf("no symbol %s", name)
	}
	return c.TypeOfSymbol(s)
}

// printed prints a go/ast expression as gofmt does.
func printed(t *testing.T, e ast.Expr) string {
	t.Helper()
	var b bytes.Buffer
	if err := printer.Fprint(&b, token.NewFileSet(), e); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// prelude declares the named types and functions that the cases refer to.
const prelude = `enum Color { Red, Green }
type Rec = Rec[];
type SelfFn = (f: SelfFn) => void;
interface Point { x: number; y: number }
function generic<T>(value: T): T { return value; }
`

// mapCases are types declared as "declare const vN: <ts>;", one per line
// after the prelude. want is the Go type, or err the WSL2001 message, or
// parts the parts of a message whose union members tsc may order either way.
var mapCases = []struct {
	ts    string
	want  string
	desc  string // if not "", Rep.Describe, which shows the absent values
	err   string
	parts []string
}{
	// number and numeric literal types
	{ts: "number", want: "float64"},
	{ts: "1", want: "float64"},
	{ts: "-2.5", want: "float64"},
	{ts: "1 | 2", want: "float64"},
	// boolean, true, false
	{ts: "boolean", want: "bool"},
	{ts: "true", want: "bool"},
	{ts: "false", want: "bool"},
	// string, string literal and template literal types
	{ts: "string", want: "string"},
	{ts: `"a"`, want: "string"},
	{ts: `"a" | "b"`, want: "string"},
	{ts: "`id-${string}`", want: "string"},
	{ts: "`id-${number}` | \"none\"", want: "string"},
	// T[] and readonly T[]
	{ts: "number[]", want: "*rt.Array[float64]"},
	{ts: "readonly string[]", want: "*rt.Array[string]"},
	{ts: "Array<boolean>", want: "*rt.Array[bool]"},
	{ts: "ReadonlyArray<number>", want: "*rt.Array[float64]"},
	{ts: "number[][]", want: "*rt.Array[*rt.Array[float64]]"},
	{ts: "(1 | 2)[]", want: "*rt.Array[float64]"},
	{ts: "(string | undefined)[]", want: "*rt.Array[rt.Opt[string]]"},
	// T | undefined: rt.Opt for value representations, nil for references
	{ts: "number | undefined", want: "rt.Opt[float64]"},
	{ts: "boolean | undefined", want: "rt.Opt[bool]"},
	{ts: "true | undefined", want: "rt.Opt[bool]"},
	{ts: "string | undefined", want: "rt.Opt[string]"},
	{ts: `"a" | "b" | undefined`, want: "rt.Opt[string]"},
	{ts: "1 | 2 | undefined", want: "rt.Opt[float64]"},
	{ts: "number[] | undefined", want: "*rt.Array[float64]"},
	{ts: "((x: number) => void) | undefined", want: "func(float64)"},
	// function types; void as no result
	{ts: "() => void", want: "func()"},
	{ts: "(x: number) => string", want: "func(float64) string"},
	{ts: "(x: number, ys: string[]) => boolean", want: "func(float64, *rt.Array[string]) bool"},
	{ts: "(f: (x: number) => number) => (y: string) => string", want: "func(func(float64) float64) func(string) string"},
	{ts: "(x: number | undefined) => number | undefined", want: "func(rt.Opt[float64]) rt.Opt[float64]"},
	{ts: "(xs: number[]) => number[] | undefined", want: "func(*rt.Array[float64]) *rt.Array[float64]"},
	// T | null: rt.Opt for value representations, nil for references, with
	// null as the absent value; T | null | undefined: rt.Nullish
	{ts: "number | undefined", want: "rt.Opt[float64]", desc: "rt.Opt[float64](undefined)"},
	{ts: "number | null", want: "rt.Opt[float64]", desc: "rt.Opt[float64](null)"},
	{ts: "boolean | null", want: "rt.Opt[bool]", desc: "rt.Opt[bool](null)"},
	{ts: `"a" | "b" | null`, want: "rt.Opt[string]", desc: `rt.Opt[string("a"|"b")](null)`},
	{ts: "number[]", want: "*rt.Array[float64]", desc: "*rt.Array[float64]"},
	{ts: "number[] | undefined", want: "*rt.Array[float64]", desc: "*rt.Array[float64](undefined)"},
	{ts: "number[] | null", want: "*rt.Array[float64]", desc: "*rt.Array[float64](null)"},
	{ts: "(() => void) | null", want: "func()", desc: "func()(null)"},
	{ts: "(number | null)[]", want: "*rt.Array[rt.Opt[float64]]", desc: "*rt.Array[rt.Opt[float64](null)]"},
	{ts: "(number[] | null)[] | undefined", want: "*rt.Array[*rt.Array[float64]]", desc: "*rt.Array[*rt.Array[float64](null)](undefined)"},
	{ts: "string | null | undefined", want: "rt.Nullish[string]", desc: "rt.Nullish[string]"},
	{ts: "1 | 2 | null | undefined", want: "rt.Nullish[float64]"},
	// mixed unions of primitives: Go any, absent values included
	{ts: "string | number", want: "any", desc: "any(number|string)"},
	{ts: "number | boolean | undefined", want: "any", desc: "any(number|boolean|undefined)"},
	{ts: `"a" | 1 | true | null | undefined`, want: "any", desc: `any(number|string|boolean|undefined|null)("a"|1|true)`},
	{ts: "(string | number)[]", want: "*rt.Array[any]", desc: "*rt.Array[any(number|string)]"},
	{ts: "(x?: string | number) => string | boolean", want: "func(any) any", desc: "func(any(number|string|undefined)) any(string|boolean)"},
	{ts: "number[] | null | undefined", want: "rt.Nullish[*rt.Array[float64]]", desc: "rt.Nullish[*rt.Array[float64]]"},
	{ts: "((x: number | null) => string | null | undefined) | null | undefined", want: "rt.Nullish[func(rt.Opt[float64]) rt.Nullish[string]]", desc: "rt.Nullish[func(rt.Opt[float64](null)) rt.Nullish[string]]"},
	{ts: "(boolean | null | undefined)[]", want: "*rt.Array[rt.Nullish[bool]]"},
	// the standard library's Error, TypeError and RangeError: *rt.Error, a
	// reference
	{ts: "Error", want: "*rt.Error"},
	{ts: "TypeError", want: "*rt.Error"},
	{ts: "RangeError", want: "*rt.Error"},
	{ts: "Error | undefined", want: "*rt.Error", desc: "*rt.Error(undefined)"},
	{ts: "RangeError | null", want: "*rt.Error", desc: "*rt.Error(RangeError)(null)"},
	{ts: "Error | null | undefined", want: "rt.Nullish[*rt.Error]"},
	{ts: "TypeError | RangeError", want: "*rt.Error"},
	{ts: "(TypeError | RangeError | undefined)[]", want: "*rt.Array[*rt.Error]", desc: "*rt.Array[*rt.Error(RangeError|TypeError)(undefined)]"},
	{ts: "Error[]", want: "*rt.Array[*rt.Error]"},
	{ts: "(e: Error, m?: string) => TypeError", want: "func(*rt.Error, rt.Opt[string]) *rt.Error"},

	// Map, Set, ReadonlyMap and ReadonlySet; literal types are part of them
	{ts: "Map<string, number>", want: "*rt.Map[string, float64]", desc: "*rt.Map[string, float64]"},
	{ts: "ReadonlyMap<string, number> | undefined", want: "*rt.Map[string, float64]", desc: "*rt.Map[string, float64](undefined)"},
	{ts: "Set<string | number>", want: "*rt.Set[any]", desc: "*rt.Set[any(number|string)]"},
	{ts: "ReadonlySet<number[]>[]", want: "*rt.Array[*rt.Set[*rt.Array[float64]]]"},
	{ts: "Map<Point, Map<boolean, string | null>>", want: "*rt.Map[*Obj_x_y, *rt.Map[bool, rt.Opt[string]]]"},
	{ts: `Map<"a" | "b", 1 | undefined>`, want: "*rt.Map[string, rt.Opt[float64]]", desc: `*rt.Map[string("a"|"b"), rt.Opt[float64(1)](undefined)]`},
	{ts: "Map<string, () => void>", want: "*rt.Map[string, func()]"},
	{ts: "Map<() => void, number>", err: "Type 'Map<() => void, number>' is not supported yet: the keys of a Map may not be '() => void': weasel-ts cannot compare functions, whose Go values have no identity."},
	{ts: "Set<string | undefined>", err: "Type 'Set<string | undefined>' is not supported yet: the values of a Set may not be 'string | undefined': keys that may be undefined or null are not supported yet."},
	{ts: "Set<number[] | null>", err: "Type 'Set<number[] | null>' is not supported yet: the values of a Set may not be 'number[] | null': keys that may be undefined or null are not supported yet."},
	{ts: "Map<string | number | undefined, 1>", err: "Type 'Map<string | number | undefined, 1>' is not supported yet: the keys of a Map may not be 'string | number | undefined': keys that may be undefined or null are not supported yet."},
	{ts: "Map<string, unknown>", err: "Type 'Map<string, unknown>' is not supported yet because of 'unknown': 'unknown' is supported only as the type of a catch binding."},

	// outside the slice
	{ts: "null", err: "Type 'null' is not supported yet: 'null' is supported only in a union 'T | null'."},
	{ts: "null | undefined", err: "Type 'null | undefined' is not supported yet."},
	{ts: "string | number | null", want: "any", desc: "any(number|string|null)"},
	{ts: "WeakMap<object, number> | null", err: "Type 'WeakMap<object, number> | null' is not supported yet because of 'WeakMap<object, number>'."},
	{ts: "unknown", err: "Type 'unknown' is not supported yet: 'unknown' is supported only as the type of a catch binding."},
	{ts: "unknown[]", err: "Type 'unknown[]' is not supported yet because of 'unknown': 'unknown' is supported only as the type of a catch binding."},
	{ts: "any", err: "Type 'any' is not supported yet."},
	{ts: "never", err: "Type 'never' is not supported yet."},
	{ts: "never[]", err: "Type 'never[]' is not supported yet because of 'never'."},
	{ts: "(m: string) => never", want: "func(string)"},
	{ts: "(f: () => never) => number", want: "func(func()) float64"},
	{ts: "(x: never) => void", want: "func(rt.Never)"},
	{ts: "bigint", err: "Type 'bigint' is not supported yet."},
	{ts: "1n", err: "Type '1n' is not supported yet."},
	{ts: "symbol", err: "Type 'symbol' is not supported yet."},
	{ts: "object", err: "Type 'object' is not supported yet."},
	{ts: "void", err: "Type 'void' is not supported yet: 'void' is supported only as the return type of a function."},
	{ts: "undefined", err: "Type 'undefined' is not supported yet: 'undefined' is supported only in a union 'T | undefined'."},
	// data shapes: one struct per structure (named only by DeclareShape)
	{ts: "{ a: number }", want: "*Obj_a"},
	{ts: "Point", want: "*Obj_x_y"},
	{ts: "{ y: number; x: number }", want: "*Obj_x_y"},
	{ts: "{ readonly x: number; y: number }", want: "*Obj_x_y"},
	{ts: "{ a?: number }", want: "*Obj_a"},
	{ts: "Point | undefined", want: "*Obj_x_y", desc: "*Obj_x_y(undefined)"},
	{ts: "Point[] | null", want: "*rt.Array[*Obj_x_y]", desc: "*rt.Array[*Obj_x_y](null)"},
	{ts: "{ p: Point; q?: Point }", want: "*Obj_p_q"},
	{ts: "{ a: number; b: number; c: number; d: number; e: number }", want: "*Obj_a_b_c_d_etc"},
	{ts: "{}", err: "Type '{}' is not supported yet: an object type without properties is not supported: '{}' also admits numbers, strings and booleans."},
	{ts: "{ a?: number | undefined }", err: "Type '{ a?: number | undefined; }' is not supported yet: the optional property 'a?: number | undefined' is not supported yet: an optional property may not have undefined in its type, as it could then be both missing and present holding undefined; write 'a?: number'."},
	{ts: "{ m(): void }", want: "Iface_m"},
	{ts: "{ m?(): void }", err: "Type '{ m?(): void; }' is not supported yet: optional methods ('m?(): …') are not supported yet: declare the method as required, or a property holding a function, 'm?: (…) => …'."},
	{ts: "{ m(): void; m(x: number): void }", err: "Type '{ m(): void; m(x: number): void; }' is not supported yet: the method 'm' has overloads, which are not supported yet."},
	{ts: "{ get a(): number }", err: "Type '{ readonly a: number; }' is not supported yet: the member 'a' is not supported yet: a data shape has only properties."},
	{ts: "{ a: WeakMap<object, number> }", err: "Type '{ a: WeakMap<object, number>; }' is not supported yet because of 'WeakMap<object, number>'."},
	// dictionaries: Record<string, V> and string index signatures alone
	{ts: "Record<string, number>", want: "*rt.Dict[float64]"},
	{ts: "{ [k: string]: number }", want: "*rt.Dict[float64]"},
	{ts: "{ readonly [k: string]: number }", want: "*rt.Dict[float64]"},
	{ts: "Record<string, number>[]", want: "*rt.Array[*rt.Dict[float64]]"},
	{ts: "Record<string, Record<string, string[]>>", want: "*rt.Dict[*rt.Dict[*rt.Array[string]]]"},
	{ts: "Record<string, number> | undefined", want: "*rt.Dict[float64]"},
	{ts: "Record<string, number | undefined>", want: "*rt.Dict[rt.Opt[float64]]"},
	{ts: "Record<string, () => void>", want: "*rt.Dict[func()]"},
	{ts: "Record<number, string>", err: "Type 'Record<number, string>' is not supported yet: the keys of an object are strings when the program runs, also where its type says number: use a 'Map<number, string>'."},
	{ts: "Record<symbol, string>", err: "Type 'Record<symbol, string>' is not supported yet: an index signature may only have the key type string, not 'symbol': use a 'Record<string, string>'."},
	{ts: "{ [k: string]: number; a: number }", err: "Type '{ [k: string]: number; a: number; }' is not supported yet: an index signature together with other members ('a') is not supported: keep the dictionary in a property of its own."},
	{ts: "Record<\"a\" | \"b\", number>", err: "Type 'Record<\"a\" | \"b\", number>' is not supported yet: a Record is supported only with the key type string, as a dictionary; write the properties out, as in '{ a: number; b: number }'."},
	{ts: "Record<string, WeakMap<object, number>>", err: "Type 'Record<string, WeakMap<object, number>>' is not supported yet because of 'WeakMap<object, number>'."},
	{ts: "WeakMap<object, number>", err: "Type 'WeakMap<object, number>' is not supported yet."},
	{ts: "WeakMap<object, number>[]", err: "Type 'WeakMap<object, number>[]' is not supported yet because of 'WeakMap<object, number>'."},
	{ts: "Error | string", parts: []string{"Type '", "Error", "string", "' is not supported yet: a union of primitive types with object types, arrays or functions is not supported yet"}},
	{ts: "string | number[]", err: "Type 'string | number[]' is not supported yet: a union of primitive types with object types, arrays or functions is not supported yet; only unions of numbers, strings and booleans (and their literal types) may mix types."},
	{ts: "Point | number", parts: []string{"Type '", "Point", "number", "' is not supported yet: a union of primitive types with object types"}},
	{ts: "number | (() => void)", parts: []string{"' is not supported yet: a union of primitive types with object types"}},
	{ts: "SyntaxError", err: "Type 'SyntaxError' is not supported yet."},
	{ts: "ErrorConstructor", err: "Type 'ErrorConstructor' is not supported yet."},
	{ts: "typeof TypeError", err: "Type 'TypeErrorConstructor' is not supported yet."},
	{ts: `1 | "a"`, want: "any", desc: `any(number|string)("a"|1)`},
	{ts: "number[] | string[]", parts: []string{"Type '", "number[]", "string[]", "' is not supported yet: unions other than"}},
	{ts: "[number, string]", want: "*Tuple_number_string"},
	{ts: "readonly [a: number, b: string] | undefined", want: "*Tuple_number_string"},
	{ts: "[number, string][]", want: "*rt.Array[*Tuple_number_string]"},
	{ts: "[number, string?]", err: "Type '[number, string?]' is not supported yet: optional elements in tuple types are not supported yet: a tuple has a fixed number of elements; write 'T | undefined' for an element that may be undefined."},
	{ts: "[number, ...string[]]", err: "Type '[number, ...string[]]' is not supported yet: rest elements in tuple types are not supported yet: a tuple has a fixed number of elements; use an array, or an object with an array property."},
	{ts: "[]", err: "Type '[]' is not supported yet: an empty tuple is not supported."},
	{ts: "[string] | [number]", err: "Type '[string] | [number]' is not supported yet: a union of tuple types with different elements, or of a tuple type with other types, is not supported yet; only 'T | undefined', 'T | null' and 'T | null | undefined' of a tuple type are."},
	{ts: "Color", err: "Type 'Color' is not supported yet."},
	{ts: "Color.Red", err: "Type 'Color.Red' is not supported yet."},
	{ts: "{ a: number } & { b: string }", err: "Type '{ a: number; } & { b: string; }' is not supported yet."},
	{ts: "Uppercase<string>", err: "Type 'Uppercase<string>' is not supported yet."},
	{ts: "Rec", err: "Type 'Rec' is not supported yet: recursive types are not supported yet."},
	{ts: "SelfFn", err: "Type 'SelfFn' is not supported yet: recursive types are not supported yet."},
	{ts: "(x?: number) => void", want: "func(rt.Opt[float64])", desc: "func(rt.Opt[float64](undefined))"},
	{ts: "(x?: number | null) => void", want: "func(rt.Nullish[float64])"},
	{ts: "(f?: (x: number) => void) => void", want: "func(func(float64))", desc: "func(func(float64)(undefined))"},
	{ts: "(a: number | undefined, b: number) => number", want: "func(rt.Opt[float64], float64) float64"},
	{ts: "(...xs: number[]) => void", want: "func(*rt.Array[float64])", desc: "func(...*rt.Array[float64])"},
	{ts: "(a: string, ...xs: (number | undefined)[]) => void", want: "func(string, *rt.Array[rt.Opt[float64]])", desc: "func(string, ...*rt.Array[rt.Opt[float64](undefined)])"},
	{ts: "(...xs: [number, string]) => void", err: "Type '(xs_0: number, xs_1: string) => void' is not supported yet: a rest parameter must have an array type."},
	{ts: "typeof generic", err: "Type '<T>(value: T) => T' is not supported yet: generic functions are not supported yet."},
	{ts: "(this: string) => void", err: "Type '(this: string) => void' is not supported yet: 'this' parameters are not supported yet."},
	{ts: "{ (x: number): void; (x: string): void }", err: "Type '{ (x: number): void; (x: string): void; }' is not supported yet: overloaded function types are not supported yet."},
	{ts: "{ (): void; p: number }", err: "Type '{ (): void; p: number; }' is not supported yet."},
	{ts: "new () => object", err: "Type 'new () => object' is not supported yet."},
	{ts: "(p: Point) => Point", want: "func(*Obj_x_y) *Obj_x_y"},
	{ts: "() => WeakMap<object, number>[]", err: "Type '() => WeakMap<object, number>[]' is not supported yet because of 'WeakMap<object, number>'."},
	{ts: "(x: void) => void", err: "Type '(x: void) => void' is not supported yet because of 'void': 'void' is supported only as the return type of a function."},
}

// TestErrorTypeBySymbol checks that an Error type is recognised by its
// declaration in the standard library, not by its name: a module's own
// type Error is not the library's.
func TestErrorTypeBySymbol(t *testing.T) {
	p := load(t, "export {};\ntype Error = { message: string };\ndeclare const mine: Error;\ndeclare const lib: globalThis.Error;\n")
	m := typemap.New(p.Checker())
	if rep, err := m.Of(declaredType(t, p, "mine")); err != nil || rep.Kind() != typemap.KindStruct {
		t.Errorf("the module's own type Error maps to %s, %v; want a struct", rep, err)
	}
	if rep, err := m.Of(declaredType(t, p, "lib")); err != nil || rep.Kind() != typemap.KindError {
		t.Errorf("globalThis.Error maps to %s, %v; want *rt.Error", rep, err)
	}
}

// TestOf maps every case of mapCases and checks the representation (its
// String and its printed GoType) or the WSL2001 diagnostic, which must name
// the TypeScript type and point at the use site.
func TestOf(t *testing.T) {
	var src strings.Builder
	src.WriteString(prelude)
	for i, tc := range mapCases {
		fmt.Fprintf(&src, "declare const v%d: %s;\n", i, tc.ts)
	}
	p := load(t, src.String())
	m := typemap.New(p.Checker())
	preludeLines := strings.Count(prelude, "\n")

	for i, tc := range mapCases {
		t.Run(tc.ts, func(t *testing.T) {
			name := fmt.Sprintf("v%d", i)
			ty := declaredType(t, p, name)
			rep, err := m.Of(ty)
			if tc.want != "" {
				if err != nil {
					t.Fatalf("Of(%s): %v", tc.ts, err)
				}
				if rep.String() != tc.want {
					t.Errorf("Of(%s) = %s, want %s", tc.ts, rep, tc.want)
				}
				if got := printed(t, rep.GoType()); got != tc.want {
					t.Errorf("GoType of %s prints as %s, want %s", tc.ts, got, tc.want)
				}
				if tc.desc != "" && rep.Describe() != tc.desc {
					t.Errorf("Of(%s).Describe() = %s, want %s", tc.ts, rep.Describe(), tc.desc)
				}
				return
			}

			if err == nil {
				t.Fatalf("Of(%s) = %s, want an error", tc.ts, rep)
			}
			u, ok := err.(*typemap.Unsupported)
			if !ok {
				t.Fatalf("Of(%s): error %T, want *typemap.Unsupported", tc.ts, err)
			}
			want := tc.err
			if tc.parts != nil {
				for _, part := range tc.parts {
					if !strings.Contains(u.Error(), part) {
						t.Errorf("Of(%s): message %q does not contain %q", tc.ts, u.Error(), part)
					}
				}
				want = u.Error()
			}
			if u.Error() != want {
				t.Errorf("Of(%s): message\n got %q\nwant %q", tc.ts, u.Error(), want)
			}

			// The diagnostic at the use site.
			pos := tsc.PositionOf(p.Identifiers(name)[0])
			r, d := m.At(ty, pos)
			if d == nil || !r.IsZero() {
				t.Fatalf("At(%s): no diagnostic", tc.ts)
			}
			if !strings.HasSuffix(pos.File, "/main.wsl.ts") {
				t.Fatalf("PositionOf: file %q, want main.wsl.ts", pos.File)
			}
			wantDiag := diag.Diagnostic{
				File:     pos.File,
				Line:     preludeLines + i + 1,
				Col:      len("declare const ") + 1,
				Code:     "WSL2001",
				Category: diag.Error,
				Message:  want,
			}
			if *d != wantDiag {
				t.Errorf("At(%s):\n got %s\nwant %s", tc.ts, d, wantDiag)
			}
			if _, ok := diag.Lookup(d.Code); !ok {
				t.Errorf("%s is not a registered code", d.Code)
			}
		})
	}
}

// TestResultAndValueOf checks the two entry points beside Of: void and never
// are function results only, and undefined an expression type only.
func TestResultAndValueOf(t *testing.T) {
	p := load(t, `declare const vVoid: void;
declare const vUndefined: undefined;
declare const vNumber: number;
declare const vNever: never;
declare const vUnknown: unknown;
`)
	m := typemap.New(p.Checker())
	vVoid, vUndefined, vNumber := declaredType(t, p, "vVoid"), declaredType(t, p, "vUndefined"), declaredType(t, p, "vNumber")

	if r, err := m.Result(vVoid); err != nil || r.Kind() != typemap.KindVoid || r.HasGoType() || r.GoType() != nil {
		t.Errorf("Result(void) = %s, %v; want Void with no Go type", r, err)
	}
	if r, err := m.Result(declaredType(t, p, "vNever")); err != nil || r.Kind() != typemap.KindVoid {
		t.Errorf("Result(never) = %s, %v; want Void", r, err)
	}
	if _, err := m.ValueOf(declaredType(t, p, "vNever")); err == nil {
		t.Error("ValueOf(never) must be unsupported")
	}
	if r, err := m.Result(vNumber); err != nil || !r.Equal(typemap.Float64) {
		t.Errorf("Result(number) = %s, %v; want float64", r, err)
	}
	if _, err := m.Result(vUndefined); err == nil {
		t.Error("Result(undefined) must be unsupported")
	}
	if r, err := m.ValueOf(vUndefined); err != nil || r.Kind() != typemap.KindUndefined || r.HasGoType() || r.GoType() != nil {
		t.Errorf("ValueOf(undefined) = %s, %v; want Undefined with no Go type", r, err)
	}
	if r, err := m.ValueOf(vNumber); err != nil || !r.Equal(typemap.Float64) {
		t.Errorf("ValueOf(number) = %s, %v; want float64", r, err)
	}
	if _, err := m.ValueOf(vVoid); err == nil {
		t.Error("ValueOf(void) must be unsupported")
	}
	vUnknown := declaredType(t, p, "vUnknown")
	if r, err := m.ValueOf(vUnknown); err != nil || r.Kind() != typemap.KindUnknown || !r.HasGoType() || r.String() != "any" {
		t.Errorf("ValueOf(unknown) = %s, %v; want Unknown (any)", r, err)
	}
	if _, err := m.Of(vUnknown); err == nil {
		t.Error("Of(unknown) must be unsupported: unknown is only a catch binding's type")
	}
	if r, d := m.At(vNumber, tsc.Position{}); d != nil || !r.Equal(typemap.Float64) {
		t.Errorf("At(number) = %s, %v; want float64 and no diagnostic", r, d)
	}
	if _, err := m.Of(tsc.Type{}); err == nil {
		t.Error("Of(the zero Type) must be unsupported")
	}
}

// TestSum maps the inferred types of the sum example of WSL-A-0002.
func TestSum(t *testing.T) {
	p := load(t, `export function sum(xs: number[]) {
    let total = 0;
    for (const x of xs) {
        total += x;
    }
    return total;
}
`)
	c := p.Checker()
	m := typemap.New(c)

	sumSym := c.SymbolAtLocation(p.Identifiers("sum")[0])
	sig := c.SignatureFromDeclaration(sumSym.ValueDeclaration())
	rep, err := m.SignatureOf(sig)
	if err != nil {
		t.Fatal(err)
	}
	const want = "func(*rt.Array[float64]) float64"
	if rep.String() != want || printed(t, rep.GoType()) != want {
		t.Errorf("signature of sum: got %s, want %s", rep, want)
	}
	if got, err := m.Of(c.TypeOfSymbol(sumSym)); err != nil || !got.Equal(rep) {
		t.Errorf("type of sum: got %s, %v; want %s", got, err, want)
	}
	if !rep.Result().Equal(typemap.Float64) || len(rep.Params()) != 1 || !rep.Params()[0].Equal(typemap.ArrayOf(typemap.Float64)) {
		t.Errorf("components of %s: params %v, result %s", rep, rep.Params(), rep.Result())
	}

	for _, name := range []string{"xs", "total", "x"} {
		ty := declaredType(t, p, name)
		r, err := m.Of(ty)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		want := map[string]string{"xs": "*rt.Array[float64]", "total": "float64", "x": "float64"}[name]
		if r.String() != want {
			t.Errorf("%s: %s maps to %s, want %s", name, c.TypeToString(ty), r, want)
		}
	}
	// Every reference to total is a plain float64: no conversion.
	totals := p.Identifiers("total")
	declared := declaredType(t, p, "total")
	for _, ref := range totals[1:] {
		if conv, err := m.Conversion(declared, c.TypeAtLocation(ref)); err != nil || conv != typemap.None {
			t.Errorf("reference to total at %v: conversion %v, %v; want none", tsc.PositionOf(ref), conv, err)
		}
	}
}

// TestFunctionDeclarations maps the signatures of function declarations and
// the types of function-valued variables.
func TestFunctionDeclarations(t *testing.T) {
	p := load(t, `function log(msg: string) { console.log(msg); }
function pick(flag: boolean, xs: string[]): string | undefined { return flag ? xs[0] : undefined; }
function first(xs: number[]) { return xs[0]; }
function maybe(xs: number[]) { return xs.length > 0 ? xs : undefined; }
function optional(x?: number) { return x; }
function withDefault(x = 1) { return x; }
function rest(...xs: number[]) { return xs; }
function mixed(a: string, b?: number | null, c = [1], ...ds: boolean[]): void {}
function middle(a = 1, b: number, c?: () => void): void {}
function generic<T>(x: T) { return x; }
function obj(p: { a: number }) { return p.a; }
function makeAdder(n: number) { return (x: number) => x + n; }
const add = (a: number, b: number) => a + b;
const greet = function (name: string): void { console.log(name); };
const optionalType: (a: number, b?: string) => void = (a, b) => {};
const restType: (a: number, ...bs: string[][]) => number = (a, ...bs) => a;
`)
	c := p.Checker()
	m := typemap.New(c)
	tests := []struct {
		name, want, err string
		variable        bool
		describe        string // Describe, if it differs from want
	}{
		{name: "log", want: "func(string)"},
		{name: "pick", want: "func(bool, *rt.Array[string]) rt.Opt[string]"},
		{name: "first", want: "func(*rt.Array[float64]) rt.Opt[float64]"},
		{name: "maybe", want: "func(*rt.Array[float64]) *rt.Array[float64]"},
		{name: "makeAdder", want: "func(float64) func(float64) float64"},
		{name: "add", want: "func(float64, float64) float64", variable: true},
		{name: "greet", want: "func(string)", variable: true},
		{name: "optional", want: "func(rt.Opt[float64]) rt.Opt[float64]", describe: "func(rt.Opt[float64](undefined)) rt.Opt[float64](undefined)"},
		{name: "withDefault", want: "func(rt.Opt[float64]) float64", describe: "func(rt.Opt[float64](undefined)) float64"},
		{name: "rest", want: "func(*rt.Array[float64]) *rt.Array[float64]", describe: "func(...*rt.Array[float64]) *rt.Array[float64]"},
		{name: "mixed", want: "func(string, rt.Nullish[float64], *rt.Array[float64], *rt.Array[bool])", describe: "func(string, rt.Nullish[float64], *rt.Array[float64](undefined), ...*rt.Array[bool])"},
		// A default parameter before a required one is not optional, but
		// it may be passed undefined.
		{name: "middle", want: "func(rt.Opt[float64], float64, func())", describe: "func(rt.Opt[float64](undefined), float64, func()(undefined))"},
		{name: "optionalType", want: "func(float64, rt.Opt[string])", variable: true, describe: "func(float64, rt.Opt[string](undefined))"},
		{name: "restType", want: "func(float64, *rt.Array[*rt.Array[string]]) float64", variable: true, describe: "func(float64, ...*rt.Array[*rt.Array[string]]) float64"},
		{name: "generic", err: "Function signature '<T>(x: T) => T' is not supported yet: generic functions are not supported yet."},
		{name: "obj", want: "func(*Obj_a) float64"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sym := c.SymbolAtLocation(p.Identifiers(tt.name)[0])
			var (
				rep typemap.Rep
				err error
			)
			if tt.variable {
				// A const holding a function: map its type.
				rep, err = m.Of(c.TypeOfSymbol(sym))
			} else {
				rep, err = m.SignatureOf(c.SignatureFromDeclaration(sym.ValueDeclaration()))
			}
			if tt.err != "" {
				if err == nil || err.Error() != tt.err {
					t.Errorf("got %s, %v; want error %q", rep, err, tt.err)
				}
				return
			}
			if err != nil || rep.String() != tt.want || printed(t, rep.GoType()) != tt.want {
				t.Errorf("got %s, %v; want %s", rep, err, tt.want)
			}
			if tt.describe != "" && rep.Describe() != tt.describe {
				t.Errorf("Describe: got %s, want %s", rep.Describe(), tt.describe)
			}
		})
	}
	if _, err := m.SignatureOf(tsc.Signature{}); err == nil {
		t.Error("SignatureOf(the zero Signature) must be unsupported")
	}
}

// TestRule0 checks the conversions between the declared and the narrowed
// representation at references (Rule 0 of WSL-A-0003). refs[i] is the
// conversion at the i-th reference to the variable (identifier i+1).
func TestRule0(t *testing.T) {
	p := load(t, `declare function maybeNumber(): number | undefined;
declare function maybeBool(): boolean | undefined;
declare function maybeName(): "a" | "b" | undefined;
declare function maybeList(): number[] | undefined;

let x: number | undefined = maybeNumber();
if (x !== undefined) {
    console.log(x);
} else {
    console.log(x);
}
console.log(x);

let y: number | undefined = undefined;
console.log(y);
y = 5;
console.log(y);

const xs: number[] = [1, 2];
const head = xs[0];
if (head !== undefined) {
    console.log(head + 1);
}

let b: boolean | undefined = maybeBool();
if (b !== undefined) {
    console.log(b);
}

let s = maybeName();
if (s === "a") {
    console.log(s);
}

let list = maybeList();
if (list !== undefined) {
    console.log(list.length);
}

let n = 1;
console.log(n);

declare function maybeNull(): number | null;
declare function nullish(): string | null | undefined;
declare function nullishList(): number[] | null | undefined;

let p = maybeNull();
if (p !== null) {
    console.log(p);
} else {
    console.log(p);
}

let q = nullish();
if (q !== undefined) {
    console.log(q);
    if (q !== null) {
        console.log(q);
    }
}
if (q == null) {
    console.log(q);
}
if (q !== null) {
    console.log(q);
}

let r = nullishList();
if (r !== null) {
    console.log(r);
}
if (r != null) {
    console.log(r);
}
`)
	c := p.Checker()
	m := typemap.New(c)
	tests := []struct {
		name string
		refs []typemap.Conversion
	}{
		{"x", []typemap.Conversion{None, typemap.UnwrapOpt, None, None}},
		{"y", []typemap.Conversion{None, None, typemap.UnwrapOpt}},
		{"head", []typemap.Conversion{None, typemap.UnwrapOpt}},
		{"b", []typemap.Conversion{None, typemap.UnwrapOpt}},
		{"s", []typemap.Conversion{None, typemap.UnwrapOpt}},
		{"list", []typemap.Conversion{None, None}},
		{"n", []typemap.Conversion{None}},
		{"p", []typemap.Conversion{None, typemap.UnwrapOpt, None}},
		{"q", []typemap.Conversion{None, typemap.NullishOpt, typemap.NullishOpt, typemap.UnwrapOpt, None, None, None, typemap.NullishOpt}},
		{"r", []typemap.Conversion{None, typemap.NullishRef, None, typemap.UnwrapOpt}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ids := p.Identifiers(tt.name)
			if len(ids) != len(tt.refs)+1 {
				t.Fatalf("%d references to %s, want %d", len(ids)-1, tt.name, len(tt.refs))
			}
			declared := declaredType(t, p, tt.name)
			for i, want := range tt.refs {
				narrowed := c.TypeAtLocation(ids[i+1])
				got, err := m.Conversion(declared, narrowed)
				if err != nil || got != want {
					t.Errorf("reference %d at %v (%s narrowed to %s): got %v, %v; want %v",
						i+1, tsc.PositionOf(ids[i+1]), c.TypeToString(declared), c.TypeToString(narrowed), got, err, want)
				}
			}
		})
	}
}

// None is short for typemap.None in the tables.
const None = typemap.None

// TestConvert covers Convert on representations, including the conversions
// for values flowing into a slot (WrapSome, NoneOf, Nil) and the
// combinations without a conversion.
func TestConvert(t *testing.T) {
	var (
		f    = typemap.Float64
		optF = typemap.OptOf(f)
		arr  = typemap.ArrayOf(f)
		fn   = typemap.FuncOf([]typemap.Rep{f}, typemap.Void)
		fn2  = typemap.FuncOf([]typemap.Rep{f}, f)
		u    = typemap.Undefined
		n    = typemap.Null
		nOpt = typemap.NullOptOf(f)
		nsF  = typemap.NullishOf(f)
		nsA  = typemap.NullishOf(arr)
		arrU = arr.OrAbsent(u)
		arrN = arr.OrAbsent(n)

		mixSN  = typemap.MixedOf(typemap.MixedString | typemap.MixedNumber)
		mixAll = typemap.MixedOf(typemap.MixedString | typemap.MixedNumber | typemap.MixedBoolean | typemap.MixedNull | typemap.MixedUndefined)
	)
	tests := []struct {
		from, to typemap.Rep
		want     typemap.Conversion
		ok       bool
	}{
		{f, f, None, true},
		{optF, optF, None, true},
		{arr, arr, None, true},
		{fn, fn, None, true},
		{optF, f, typemap.UnwrapOpt, true},
		{typemap.OptOf(typemap.Bool), typemap.Bool, typemap.UnwrapOpt, true},
		{f, optF, typemap.WrapSome, true},
		{u, optF, typemap.NoneOf, true},
		{u, arr, typemap.Nil, true},
		{u, fn, typemap.Nil, true},
		{optF, u, None, true},
		{arr, u, None, true},
		{u, u, None, true},
		{f, typemap.String, 0, false},
		{optF, typemap.String, 0, false},
		{typemap.String, optF, 0, false},
		{f, u, 0, false},
		{u, f, 0, false},
		{fn, fn2, 0, false},
		{arr, typemap.ArrayOf(typemap.OptOf(f)), 0, false},
		{typemap.Void, typemap.Void, 0, false},
		{typemap.Rep{}, f, 0, false},

		// null, and T | null | undefined.
		{nOpt, f, typemap.UnwrapOpt, true},
		{f, nOpt, typemap.WrapSome, true},
		{n, nOpt, typemap.NoneOf, true},
		{n, arrN, typemap.Nil, true},
		{n, arr, typemap.Nil, true},
		{n, arrU, 0, false},
		{u, arrN, 0, false},
		{n, optF, 0, false},
		{u, nOpt, 0, false},
		{nOpt, optF, 0, false},
		{arrN, arr, None, true},
		{arrN, arrU, None, true},
		{nOpt, n, None, true},
		{nsF, n, None, true},
		{nsF, typemap.NullOrUndefined, None, true},
		{arrN, typemap.NullOrUndefined, None, true},
		{f, nsF, typemap.WrapNullish, true},
		{arr, nsA, typemap.WrapNullish, true},
		{n, nsF, typemap.NullishNull, true},
		{u, nsA, typemap.NullishUndefined, true},
		{nOpt, nsF, typemap.OptOrNull, true},
		{optF, nsF, typemap.OptOrUndefined, true},
		{arrN, nsA, typemap.RefOrNull, true},
		{arrU, nsA, typemap.RefOrUndefined, true},
		{nsF, f, typemap.UnwrapOpt, true},
		{nsF, nOpt, typemap.NullishOpt, true},
		{nsF, optF, typemap.NullishOpt, true},
		{nsA, arr, typemap.UnwrapOpt, true},
		{nsA, arrN, typemap.NullishRef, true},
		{nsA, arrU, typemap.NullishRef, true},
		{nsF, typemap.String, 0, false},
		{typemap.NullOrUndefined, nsF, 0, false},

		// A catch binding of type unknown, narrowed to an error.
		{typemap.Unknown, typemap.Unknown, None, true},
		{typemap.Unknown, typemap.Error, typemap.AssertError, true},
		{typemap.Error, typemap.Unknown, 0, false},
		{typemap.Unknown, f, 0, false},
		{typemap.Unknown, typemap.Error.OrAbsent(u), typemap.AssertError, true},

		// Mixed unions of primitives: one Go any for all, whatever the
		// members.
		{mixSN, mixSN, None, true},
		{mixSN, mixAll, None, true},
		{mixAll, mixSN, None, true},
		{f, mixSN, typemap.ToMixed, true},
		{typemap.String, mixSN, typemap.ToMixed, true},
		{typemap.Bool, mixAll, typemap.ToMixed, true},
		{u, mixAll, typemap.Nil, true},
		{n, mixAll, typemap.NullToMixed, true},
		{optF, mixAll, typemap.OptToMixed, true},
		{nOpt, mixAll, typemap.NullOptToMixed, true},
		{nsF, mixAll, typemap.NullishToMixed, true},
		{mixSN, f, typemap.Unbox, true},
		{mixAll, typemap.Bool, typemap.Unbox, true},
		{mixAll, optF, typemap.UnboxOpt, true},
		{mixAll, nOpt, typemap.UnboxOpt, true},
		{mixAll, nsF, typemap.UnboxNullish, true},
		{mixAll, u, None, true},
		{mixAll, n, None, true},
		{mixAll, typemap.NullOrUndefined, None, true},
		{arr, mixSN, 0, false},
		{mixSN, arr, 0, false},
		{nsA, mixAll, 0, false},
		{mixAll, nsA, 0, false},
		{mixSN, typemap.Unknown, 0, false},
	}
	for _, tt := range tests {
		got, ok := typemap.Convert(tt.from, tt.to)
		if got != tt.want || ok != tt.ok {
			t.Errorf("Convert(%s, %s) = %v, %v; want %v, %v", tt.from, tt.to, got, ok, tt.want, tt.ok)
		}
	}
}

// TestApply prints the Go expression of each conversion.
func TestApply(t *testing.T) {
	x := func() ast.Expr { return ast.NewIdent("x") }
	optS := typemap.OptOf(typemap.String)
	mixed := typemap.MixedOf(typemap.MixedNumber | typemap.MixedString)
	tests := []struct {
		conv typemap.Conversion
		x    ast.Expr
		to   typemap.Rep
		want string
	}{
		{None, x(), typemap.String, "x"},
		{typemap.UnwrapOpt, x(), typemap.String, "x.Value()"},
		{typemap.UnwrapOpt, &ast.StarExpr{X: x()}, typemap.String, "(*x).Value()"},
		{typemap.WrapSome, x(), optS, "rt.Some[string](x)"},
		{typemap.WrapSome, &ast.BasicLit{Kind: token.INT, Value: "1"}, typemap.OptOf(typemap.Float64), "rt.Some[float64](1)"},
		{typemap.NoneOf, x(), optS, "rt.None[string]()"},
		{typemap.Nil, x(), typemap.ArrayOf(typemap.String), "nil"},
		{typemap.WrapNullish, &ast.BasicLit{Kind: token.INT, Value: "1"}, typemap.NullishOf(typemap.Float64), "rt.NullishOf[float64](1)"},
		{typemap.NullishNull, x(), typemap.NullishOf(typemap.String), "rt.NullishNull[string]()"},
		{typemap.NullishUndefined, x(), typemap.NullishOf(typemap.ArrayOf(typemap.Bool)), "rt.NullishUndefined[*rt.Array[bool]]()"},
		{typemap.OptOrNull, x(), typemap.NullishOf(typemap.String), "x.OrNull()"},
		{typemap.OptOrUndefined, x(), typemap.NullishOf(typemap.String), "x.OrUndefined()"},
		{typemap.RefOrNull, x(), typemap.NullishOf(typemap.ArrayOf(typemap.Bool)), "rt.RefOrNull(x)"},
		{typemap.RefOrUndefined, x(), typemap.NullishOf(typemap.ArrayOf(typemap.Bool)), "rt.RefOrUndefined(x)"},
		{typemap.NullishOpt, x(), typemap.NullOptOf(typemap.String), "x.Opt()"},
		{typemap.NullishRef, x(), typemap.ArrayOf(typemap.Bool), "x.ValueOr(nil)"},
		{typemap.AssertError, x(), typemap.Error, "rt.AsError(x)"},
		{typemap.ToMixed, x(), mixed, "any(x)"},
		{typemap.ToMixed, &ast.BasicLit{Kind: token.INT, Value: "1"}, mixed, "any(float64(1))"},
		{typemap.ToMixed, &ast.UnaryExpr{Op: token.SUB, X: &ast.BasicLit{Kind: token.INT, Value: "1"}}, mixed, "any(float64(-1))"},
		{typemap.ToMixed, &ast.BasicLit{Kind: token.FLOAT, Value: "1.5"}, mixed, "any(1.5)"},
		{typemap.Nil, x(), mixed, "nil"},
		{typemap.NullToMixed, x(), mixed, "rt.Null"},
		{typemap.OptToMixed, x(), mixed, "rt.OptAny(x)"},
		{typemap.NullOptToMixed, x(), mixed, "rt.NullOptAny(x)"},
		{typemap.NullishToMixed, x(), mixed, "rt.NullishAny(x)"},
		{typemap.Unbox, x(), typemap.Float64, "rt.Unbox[float64](x)"},
		{typemap.UnboxOpt, x(), optS, "rt.UnboxOpt[string](x)"},
		{typemap.UnboxNullish, x(), typemap.NullishOf(typemap.Bool), "rt.UnboxNullish[bool](x)"},
	}
	for _, tt := range tests {
		if got := printed(t, tt.conv.Apply(tt.x, tt.to)); got != tt.want {
			t.Errorf("%v.Apply: got %s, want %s", tt.conv, got, tt.want)
		}
	}
	if typemap.Conversion(99).Apply(x(), optS) != nil {
		t.Error("an unknown conversion must give nil")
	}
	for c, want := range map[typemap.Conversion]string{None: "none", typemap.UnwrapOpt: "unwrap-opt", typemap.WrapSome: "wrap-some", typemap.NoneOf: "none-of", typemap.Nil: "nil", typemap.NullishRef: "nullish-ref", typemap.AssertError: "assert-error", 99: "Conversion(?)"} {
		if c.String() != want {
			t.Errorf("Conversion %d prints as %s, want %s", int(c), c, want)
		}
	}
}

// TestMapperConversionTypes checks Mapper.Conversion on declared types, for
// values flowing into slots, and its errors.
func TestMapperConversionTypes(t *testing.T) {
	p := load(t, `declare const n: number;
declare const o: number | undefined;
declare const u: undefined;
declare const a: number[];
declare const ao: number[] | undefined;
declare const str: string;
declare const m: WeakMap<object, number>;
`)
	mp := typemap.New(p.Checker())
	ty := func(name string) tsc.Type { return declaredType(t, p, name) }
	tests := []struct {
		from, to string
		want     typemap.Conversion
	}{
		{"n", "o", typemap.WrapSome},
		{"o", "n", typemap.UnwrapOpt},
		{"u", "o", typemap.NoneOf},
		{"u", "ao", typemap.Nil},
		{"a", "ao", None},
	}
	for _, tt := range tests {
		if got, err := mp.Conversion(ty(tt.from), ty(tt.to)); err != nil || got != tt.want {
			t.Errorf("Conversion(%s, %s) = %v, %v; want %v", tt.from, tt.to, got, err, tt.want)
		}
	}
	if _, err := mp.Conversion(ty("n"), ty("str")); err == nil || err.Error() != "no conversion from number (float64) to string (string)" {
		t.Errorf("Conversion(number, string): got error %v", err)
	}
	for _, pair := range [][2]string{{"m", "n"}, {"n", "m"}} {
		if _, err := mp.Conversion(ty(pair[0]), ty(pair[1])); err == nil {
			t.Errorf("Conversion(%s, %s) must fail", pair[0], pair[1])
		} else if _, ok := err.(*typemap.Unsupported); !ok {
			t.Errorf("Conversion(%s, %s): error %T, want *typemap.Unsupported", pair[0], pair[1], err)
		}
	}
}

// TestRep covers the representation values themselves.
func TestRep(t *testing.T) {
	f := typemap.Float64
	if !f.IsValue() || f.IsReference() || !typemap.OptOf(f).IsValue() {
		t.Error("float64 and rt.Opt are value representations")
	}
	for _, r := range []typemap.Rep{typemap.ArrayOf(f), typemap.FuncOf(nil, typemap.Void)} {
		if !r.IsReference() || r.IsValue() || !r.HasGoType() {
			t.Errorf("%s is a reference representation", r)
		}
	}
	for _, r := range []typemap.Rep{typemap.Void, typemap.Undefined, {}} {
		if r.IsReference() || r.IsValue() || r.HasGoType() || r.GoType() != nil {
			t.Errorf("%s has no Go type", r)
		}
	}
	if (typemap.Rep{}).String() != "invalid" || !(typemap.Rep{}).IsZero() || !(typemap.Rep{}).Elem().IsZero() || !(typemap.Rep{}).Result().IsZero() {
		t.Error("the zero Rep is invalid and has no components")
	}
	params := []typemap.Rep{f}
	fn := typemap.FuncOf(params, f)
	params[0] = typemap.String
	if !fn.Params()[0].Equal(f) {
		t.Error("FuncOf must copy its parameters")
	}
	if fn.Equal(typemap.FuncOf([]typemap.Rep{f, f}, f)) || fn.Equal(typemap.FuncOf([]typemap.Rep{typemap.Bool}, f)) || !fn.Equal(typemap.FuncOf([]typemap.Rep{f}, f)) {
		t.Error("Func equality must compare parameters and result")
	}
	arr := typemap.ArrayOf(f)
	rest := typemap.RestFuncOf([]typemap.Rep{arr}, typemap.Void)
	if !rest.HasRest() || typemap.FuncOf([]typemap.Rep{arr}, typemap.Void).HasRest() || rest.Equal(typemap.FuncOf([]typemap.Rep{arr}, typemap.Void)) ||
		!rest.Equal(typemap.RestFuncOf([]typemap.Rep{arr}, typemap.Void)) || rest.String() != "func(*rt.Array[float64])" {
		t.Error("a rest parameter is part of a Func's equality, not of its Go type")
	}
	fnRef := typemap.FuncOf(nil, typemap.Void)
	for _, tc := range []struct{ r, want typemap.Rep }{
		{f, typemap.OptOf(f)},
		{typemap.OptOf(f), typemap.OptOf(f)},
		{typemap.NullOptOf(f), typemap.NullishOf(f)},
		{typemap.NullishOf(f), typemap.NullishOf(f)},
		{arr, arr.OrAbsent(typemap.Undefined)},
		{fnRef.OrAbsent(typemap.Null), typemap.NullishOf(fnRef)},
	} {
		if got := tc.r.WithUndefined(); !got.Equal(tc.want) || got.Describe() != tc.want.Describe() {
			t.Errorf("%s.WithUndefined() = %s, want %s", tc.r.Describe(), got.Describe(), tc.want.Describe())
		}
	}
	if typemap.KindOpt.String() != "opt" || typemap.Kind(42).String() != "Kind(?)" {
		t.Error("Kind.String")
	}
}

// TestOneStructPerStructure checks WSL-I-0005 decision A: an interface, a
// type alias and an inline object type literal with the same properties,
// optionality and representations are one Go type, named after the first
// declaration that DeclareShape names it with, whatever the order of the
// properties; a different optionality or representation is another struct.
func TestOneStructPerStructure(t *testing.T) {
	p := load(t, `
declare const inline: { y: number; x: number };
interface Point { x: number; y: number }
type P = { readonly x: number; y: number };
interface Later { x: number; y: number }
declare const viaAlias: P;
declare const opt: { x: number; y?: number };
declare const str: { x: string; y: number };
declare const nested: { a: { x: number; y: number }; b?: Point; c: Point[] | null };
`)
	c := p.Checker()
	m := typemap.New(c)
	typeOf := func(name string) tsc.Type {
		return c.DeclaredTypeOfSymbol(c.SymbolAtLocation(p.Identifiers(name)[0]))
	}
	// The inline literal is mapped before any declaration names it.
	inline, err := m.Of(declaredType(t, p, "inline"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Point", "P", "Later"} {
		if err := m.DeclareShape(typeOf(name), name, nil); err != nil {
			t.Fatal(err)
		}
	}
	m.NameShapes(names.NewScope(nil).Fresh)
	point, _ := m.Of(typeOf("Point"))
	alias, _ := m.Of(declaredType(t, p, "viaAlias"))
	later, _ := m.Of(typeOf("Later"))
	for _, r := range []typemap.Rep{inline, alias, later} {
		if !r.Equal(point) || r.Shape() != point.Shape() {
			t.Errorf("%s is not the struct of Point, %s", r.Describe(), point.Describe())
		}
	}
	if got := point.String(); got != "*Point" {
		t.Errorf("the struct of Point is %s, want *Point", got)
	}
	// Fields in the order of the first type mapped: the inline literal's.
	var fields []string
	for _, f := range point.Shape().Fields() {
		fields = append(fields, f.GoName+" "+f.Rep.Describe())
	}
	if got, want := strings.Join(fields, "; "), "y float64; x float64"; got != want {
		t.Errorf("fields of Point: %s, want %s", got, want)
	}

	opt, _ := m.Of(declaredType(t, p, "opt"))
	str, _ := m.Of(declaredType(t, p, "str"))
	for _, r := range []typemap.Rep{opt, str} {
		if r.Equal(point) {
			t.Errorf("%s is the struct of Point", r)
		}
	}
	if f, ok := opt.Shape().Field("y"); !ok || !f.Optional || f.Rep.Describe() != "rt.Opt[float64](undefined)" {
		t.Errorf("the optional field y is %+v", f)
	}
	nested, _ := m.Of(declaredType(t, p, "nested"))
	var got []string
	for _, f := range nested.Shape().Fields() {
		got = append(got, f.Name+" "+f.Rep.Describe())
	}
	want := "a *Point; b *Point(undefined); c *rt.Array[*Point](null)"
	if strings.Join(got, "; ") != want {
		t.Errorf("fields of nested: %s, want %s", strings.Join(got, "; "), want)
	}
	if !strings.HasPrefix(nested.String(), "*Obj_a_b_c") {
		t.Errorf("the synthesized name is %s", nested)
	}
}

// TestRecursiveShapes checks that a data shape may refer to itself, directly
// or through arrays, optional properties and other shapes, and that such a
// shape is a struct of its own (Shape.Recursive), while a shape that only
// refers to a recursive one is shared by structure as usual.
func TestRecursiveShapes(t *testing.T) {
	p := load(t, `
interface L { v: number; next: L | null }
interface M { v: number; next: M | null }
type Tree = { kids: Tree[]; up?: Tree };
interface A { b: B | null }
interface B { a: A; JSObject: number; jsOrder: string }
declare const holder: { l: L };
declare const holder2: { l: L };
`)
	c := p.Checker()
	m := typemap.New(c)
	typeOf := func(name string) tsc.Type {
		return c.DeclaredTypeOfSymbol(c.SymbolAtLocation(p.Identifiers(name)[0]))
	}
	for _, name := range []string{"L", "M", "Tree", "A", "B"} {
		if err := m.DeclareShape(typeOf(name), name, nil); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	m.NameShapes(names.NewScope(nil).Fresh)
	describe := func(r typemap.Rep) string {
		var got []string
		for _, f := range r.Shape().Fields() {
			got = append(got, f.GoName+" "+f.Rep.Describe())
		}
		return strings.Join(got, "; ")
	}
	l, _ := m.Of(typeOf("L"))
	mm, _ := m.Of(typeOf("M"))
	tree, _ := m.Of(typeOf("Tree"))
	a, _ := m.Of(typeOf("A"))
	b, _ := m.Of(typeOf("B"))
	for _, c := range []struct {
		r          typemap.Rep
		recursive  bool
		name, want string
	}{
		{l, true, "*L", "v float64; next *L(null)"},
		{mm, true, "*M", "v float64; next *M(null)"},
		{tree, true, "*Tree", "kids *rt.Array[*Tree]; up *Tree(undefined)"},
		{a, true, "*A", "b *B(null)"},
		// B is mapped inside A: it refers to A, which is recursive, and
		// its fields avoid the names of the generated methods.
		{b, false, "*B", "a *A; JSObject_2 float64; jsOrder_2 string"},
	} {
		if c.r.String() != c.name || c.r.Shape().Recursive() != c.recursive || describe(c.r) != c.want {
			t.Errorf("%s (recursive %v): %s, want %s (recursive %v): %s", c.r, c.r.Shape().Recursive(), describe(c.r), c.name, c.recursive, c.want)
		}
	}
	if l.Equal(mm) {
		t.Errorf("L and M are one struct")
	}
	h1, _ := m.Of(declaredType(t, p, "holder"))
	h2, _ := m.Of(declaredType(t, p, "holder2"))
	if !h1.Equal(h2) {
		t.Errorf("two inline types holding L are different structs: %s and %s", h1, h2)
	}
}

// TestClasses maps classes (WSL-T-0034): one struct per declaration even
// for the same members, fields in JavaScript's definition order (parameter
// properties first), Go names that avoid the generated methods and keep a
// private name apart from a public one, accessors merged, statics named in
// the package scope, the this type as the class, and a class that refers
// to itself.
func TestClasses(t *testing.T) {
	p := load(t, `
class Knot {
    next: Knot | null = null;
    #x = 1;
    x = "pub";
    JSObject = 2;
    self = 3;
    static count = 0;
    constructor(public value: number, readonly tag?: string) {}
    get size(): number { return 1; }
    set size(v: number) {}
    get only(): string { return ""; }
    me(): this { return this; }
    #hidden(): void {}
    static make(): Knot { return new Knot(1); }
}
class Twin { value = 1; }
class Other { value = 1; }
declare const nodes: (Knot | undefined)[];
`)
	c := p.Checker()
	m := typemap.New(c)
	typeOf := func(name string) tsc.Type {
		return c.DeclaredTypeOfSymbol(c.SymbolAtLocation(p.Identifiers(name)[0]))
	}
	node, err := m.Of(typeOf("Knot"))
	if err != nil {
		t.Fatal(err)
	}
	m.NameShapes(names.NewScope(nil).Fresh)
	if node.Kind() != typemap.KindClass || node.String() != "*Knot" || !node.IsReference() {
		t.Fatalf("Knot maps to %s (%s)", node.Describe(), node.Kind())
	}
	cls := node.Class()
	var fields []string
	for _, f := range cls.Fields() {
		s := f.Name + ":" + f.GoName + " " + f.Rep.Describe()
		if f.Hidden {
			s += " hidden"
		}
		fields = append(fields, s)
	}
	want := "value:value float64; tag:tag rt.Opt[string](undefined); next:next *Knot(null); #x:x float64 hidden; x:x_2 string; JSObject:JSObject_2 float64; self:self_2 float64"
	if got := strings.Join(fields, "; "); got != want {
		t.Errorf("fields:\n got %s\nwant %s", got, want)
	}
	var members []string
	for _, mem := range cls.Members() {
		if mem.Kind == tsc.MemberField && !mem.Static {
			continue
		}
		s := mem.Name + ":" + mem.GoName
		if mem.SetGoName != "" {
			s += "/" + mem.SetGoName
		}
		if mem.Static {
			s = "static " + s
		}
		members = append(members, s+" "+mem.Rep.Describe())
	}
	want = "static count:Knot_count float64; size:get_size/set_size float64; only:get_only string; me:me func() *Knot; #hidden:hidden func(); static make:Knot_make func() *Knot"
	if got := strings.Join(members, "; "); got != want {
		t.Errorf("members:\n got %s\nwant %s", got, want)
	}
	if cls.ConstructorName() != "NewKnot" {
		t.Errorf("constructor %s", cls.ConstructorName())
	}
	twin, _ := m.Of(typeOf("Twin"))
	other, _ := m.Of(typeOf("Other"))
	if twin.Equal(other) || twin.Class() == other.Class() {
		t.Errorf("two classes with the same members are one: %s and %s", twin, other)
	}
	if r, err := m.Of(declaredType(t, p, "nodes")); err != nil || r.Describe() != "*rt.Array[*Knot(undefined)]" {
		t.Errorf("nodes: %s, %v", r.Describe(), err)
	}
}

// TestClassHierarchy checks the layout of subclasses (WSL-T-0035): fields
// of the base first, a redeclared field kept at its base's place, the Go
// names of overrides taken from the members they override, new members
// kept apart from every name of the bases (private names, accessors, the
// embedded base's name), a base that refers to its subclass, members found
// through the chain, and the conversions between the classes.
func TestClassHierarchy(t *testing.T) {
	p := load(t, `
class Base {
    #x = 1;
    kids: Leaf[] = [];
    y = 2;
    get v(): number { return 1; }
    set v(n: number) {}
    m(a: number): number { return a; }
    static s = 1;
}
class Mid extends Base {
    x = "own";
    override y = 3;
    Base = 4;
    get_v = 5;
    override get v(): number { return 2; }
    override set v(n: number) {}
    override m(a: number): number { return a + 1; }
    n(): void {}
}
class Leaf extends Mid {
    #x = true;
    override n(): void {}
}
`)
	c := p.Checker()
	m := typemap.New(c)
	typeOf := func(name string) tsc.Type {
		return c.DeclaredTypeOfSymbol(c.SymbolAtLocation(p.Identifiers(name)[0]))
	}
	leaf, err := m.Of(typeOf("Leaf"))
	if err != nil {
		t.Fatal(err)
	}
	mid, _ := m.Of(typeOf("Mid"))
	base, _ := m.Of(typeOf("Base"))
	if leaf.Class().Base() != mid.Class() || mid.Class().Base() != base.Class() || !leaf.Class().Inherits(base.Class()) || base.Class().Inherits(leaf.Class()) {
		t.Fatalf("the chain of bases is wrong")
	}
	fields := func(cls *typemap.Class) string {
		var out []string
		for _, f := range cls.Fields() {
			s := f.Name + ":" + f.GoName
			if f.Hidden {
				s += " hidden"
			}
			out = append(out, s)
		}
		return strings.Join(out, "; ")
	}
	if got, want := fields(leaf.Class()), "#x:x hidden; kids:kids; y:y; x:x_2; Base:Base_2; get_v:get_v_2; #x:x_3 hidden"; got != want {
		t.Errorf("Leaf's fields:\n got %s\nwant %s", got, want)
	}
	if got, want := len(leaf.Class().OwnFields()), 1; got != want {
		t.Errorf("Leaf has %d fields of its own, want %d", got, want)
	}
	for _, tt := range []struct {
		cls           *typemap.Class
		name          string
		static        bool
		owner, goName string
		set           string
		overrides, ok bool
	}{
		{mid.Class(), "v", false, "Mid", "get_v", "set_v", true, true},
		{mid.Class(), "m", false, "Mid", "m", "", true, true},
		{leaf.Class(), "m", false, "Mid", "m", "", true, true},
		{leaf.Class(), "n", false, "Leaf", "n", "", true, true},
		{leaf.Class(), "y", false, "Mid", "y", "", true, true},
		{leaf.Class(), "s", true, "Base", "Base_s", "", false, true},
		{leaf.Class(), "#x", false, "Leaf", "x_3", "", false, true},
		{mid.Class(), "#x", false, "", "", "", false, false},
	} {
		mem, ok := tt.cls.Member(tt.name, tt.static)
		if ok != tt.ok {
			t.Errorf("%s.%s: found %v", tt.cls.Name(), tt.name, ok)
			continue
		}
		if !ok {
			continue
		}
		if mem.Owner.Name() != tt.owner || mem.GoName != tt.goName || mem.SetGoName != tt.set || mem.Overrides != tt.overrides {
			t.Errorf("%s.%s: owner %s, Go names %s/%s, overrides %v", tt.cls.Name(), tt.name, mem.Owner.Name(), mem.GoName, mem.SetGoName, mem.Overrides)
		}
	}
	for _, tt := range []struct {
		from, to typemap.Rep
		want     typemap.Conversion
	}{
		{leaf, base, typemap.Upcast},
		{leaf.OrAbsent(typemap.Undefined), base.OrAbsent(typemap.Undefined), typemap.UpcastNullable},
		{leaf.OrAbsent(typemap.Undefined), base, typemap.Upcast},
		{base, mid, typemap.Downcast},
		{base.OrAbsent(typemap.Null), mid.OrAbsent(typemap.Null), typemap.DowncastNullable},
	} {
		if got, ok := typemap.Convert(tt.from, tt.to); !ok || got != tt.want {
			t.Errorf("Convert(%s, %s) = %v, %v; want %v", tt.from.Describe(), tt.to.Describe(), got, ok, tt.want)
		}
	}
	mid.Class().SetCastName("asMid")
	if got := printed(t, typemap.Downcast.Apply(ast.NewIdent("b"), mid)); got != "asMid(b.self)" {
		t.Errorf("Downcast: %s", got)
	}
	if got := printed(t, typemap.Upcast.Apply(ast.NewIdent("l"), base)); got != "&l.Base" {
		t.Errorf("Upcast: %s", got)
	}
}

func TestErrorSubclass(t *testing.T) {
	p := load(t, `
class NotFound extends Error {
    Error = 1;
    code = 404;
}
class Gone extends NotFound {}
class Bad extends TypeError {}
class Point { x = 1; }
declare const u: Gone | TypeError;
declare const v: Gone | Bad;
`)
	c := p.Checker()
	m := typemap.New(c)
	typeOf := func(name string) tsc.Type {
		return c.DeclaredTypeOfSymbol(c.SymbolAtLocation(p.Identifiers(name)[0]))
	}
	nf, err := m.Of(typeOf("NotFound"))
	if err != nil {
		t.Fatal(err)
	}
	gone, _ := m.Of(typeOf("Gone"))
	bad, _ := m.Of(typeOf("Bad"))
	point, _ := m.Of(typeOf("Point"))
	for _, tt := range []struct {
		r    typemap.Rep
		base string
	}{{nf, "Error"}, {gone, "Error"}, {bad, "TypeError"}, {point, ""}} {
		if got := tt.r.Class().ErrorBase(); got != tt.base || tt.r.Class().IsError() != (tt.base != "") {
			t.Errorf("%s: ErrorBase %q, want %q", tt.r.Class().Name(), got, tt.base)
		}
	}
	if gone.Class().Base() != nf.Class() || nf.Class().Base() != nil {
		t.Errorf("the chain of bases is wrong")
	}
	// The field named Error does not take the embedded rt.Error's name.
	if f := nf.Class().Fields(); len(f) != 2 || f[0].GoName == typemap.ErrorField {
		t.Errorf("NotFound's fields: %+v", f)
	}
	structOf := func(r typemap.Rep) ast.Expr { return r.Class().GoDecl().Specs[0].(*ast.TypeSpec).Type }
	decl := printed(t, structOf(nf))
	if !strings.Contains(decl, "\trt.Error\n") || strings.Contains(printed(t, structOf(gone)), "rt.Error") {
		t.Errorf("only the root embeds rt.Error:\n%s", decl)
	}
	// A union of an error class with an error type of the library is an
	// error, and so is a union of error classes alone (WSL-T-0038).
	if r, err := m.ValueOf(c.TypeOfSymbol(c.SymbolAtLocation(p.Identifiers("u")[0]))); err != nil || !r.Equal(typemap.Error) {
		t.Errorf("Gone | TypeError = %v, %v; want *rt.Error", r, err)
	}
	if r, err := m.ValueOf(c.TypeOfSymbol(c.SymbolAtLocation(p.Identifiers("v")[0]))); err != nil || !r.Equal(typemap.Error) {
		t.Errorf("Gone | Bad = %v, %v; want *rt.Error", r, err)
	}
	for _, tt := range []struct {
		from, to typemap.Rep
		want     typemap.Conversion
		ok       bool
	}{
		{gone, typemap.Error, typemap.ErrorUpcast, true},
		{gone.OrAbsent(typemap.Undefined), typemap.Error.OrAbsent(typemap.Undefined), typemap.ErrorUpcastNullable, true},
		{typemap.Error, gone, typemap.ErrorDowncast, true},
		{typemap.Error.OrAbsent(typemap.Null), gone.OrAbsent(typemap.Null), typemap.ErrorDowncast, true},
		{typemap.Unknown, gone, typemap.AssertClass, true},
		{point, typemap.Error, 0, false},
		{typemap.Unknown, point, 0, false},
	} {
		if got, ok := typemap.Convert(tt.from, tt.to); ok != tt.ok || ok && got != tt.want {
			t.Errorf("Convert(%s, %s) = %v, %v; want %v, %v", tt.from.Describe(), tt.to.Describe(), got, ok, tt.want, tt.ok)
		}
	}
	gone.Class().SetCastName("asGone")
	for _, tt := range []struct {
		conv typemap.Conversion
		to   typemap.Rep
		want string
	}{
		{typemap.ErrorUpcast, typemap.Error, "&g.Error"},
		{typemap.ErrorDowncast, gone, "asGone(g.Self())"},
		{typemap.AssertClass, gone, "asGone(g)"},
	} {
		if got := printed(t, tt.conv.Apply(ast.NewIdent("g"), tt.to)); got != tt.want {
			t.Errorf("%v: %s, want %s", tt.conv, got, tt.want)
		}
	}
	if got := printed(t, typemap.ErrorUpcastNullable.Apply(ast.NewIdent("g"), typemap.Error.OrAbsent(typemap.Undefined))); !strings.Contains(got, "return &o.Error") {
		t.Errorf("ErrorUpcastNullable: %s", got)
	}
}

// TestIfaces checks the mapping of behavioural interfaces (WSL-T-0037): a
// Go interface per declaring symbol, with a method per method signature
// and accessors per data property (a setter unless readonly, undefined
// added for an optional one), Go names kept apart from the names generated
// code uses, a data shape extending a behavioural interface being one, an
// interface referring to itself, the name of its declaration
// (DeclareShape), and Implements between interfaces.
func TestIfaces(t *testing.T) {
	p := load(t, `
interface Named { readonly name: string; label(): string }
interface Greeter extends Named { greet(who: string): string; note?: number; self: number; next: Greeter | null }
interface Data extends Named { x: number }
type Twin = { readonly name: string; label(): string };
interface Plain { x: number }
declare const maybe: Named | undefined;
`)
	c := p.Checker()
	m := typemap.New(c)
	typeOf := func(name string) tsc.Type {
		return c.DeclaredTypeOfSymbol(c.SymbolAtLocation(p.Identifiers(name)[0]))
	}
	of := func(name string) typemap.Rep {
		r, err := m.Of(typeOf(name))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return r
	}
	for _, name := range []string{"Named", "Greeter", "Data", "Twin", "Plain"} {
		if err := m.DeclareShape(typeOf(name), name, nil); err != nil {
			t.Fatal(err)
		}
	}
	named, greeter, data, twin, plain := of("Named"), of("Greeter"), of("Data"), of("Twin"), of("Plain")
	m.NameShapes(names.NewScope(nil).Fresh)
	if r, err := m.Of(declaredType(t, p, "maybe")); err != nil || r.Describe() != "Named(undefined)" {
		t.Errorf("maybe: %s, %v", r.Describe(), err)
	}
	if plain.Kind() == typemap.KindIface || typemap.IsBehavioural(c, typeOf("Plain")) {
		t.Errorf("Plain maps to %s", plain.Describe())
	}
	for _, r := range []typemap.Rep{named, greeter, data, twin} {
		if r.Kind() != typemap.KindIface || !r.IsReference() {
			t.Errorf("%s maps to %s (%s)", r, r.Describe(), r.Kind())
		}
	}
	var members []string
	for _, mem := range greeter.Iface().Members() {
		s := mem.Name + ":" + mem.GoName
		if mem.SetGoName != "" {
			s += "/" + mem.SetGoName
		}
		members = append(members, s+" "+mem.Rep.Describe())
	}
	want := "greet:greet func(string) string; note:get_note/set_note rt.Opt[float64](undefined); self:get_self/set_self float64; next:get_next/set_next Greeter(null); name:get_name string; label:label func() string"
	if got := strings.Join(members, "; "); got != want {
		t.Errorf("members:\n got %s\nwant %s", got, want)
	}
	if named.String() != "Named" || twin.String() != "Twin" || named.Equal(twin) {
		t.Errorf("one interface per declaration: %s, %s", named, twin)
	}
	ni, gi, di, ti := named.Iface(), greeter.Iface(), data.Iface(), twin.Iface()
	for _, c := range []struct {
		i, j *typemap.Iface
		want bool
	}{{gi, ni, true}, {di, ni, true}, {ni, ti, true}, {ti, ni, true}, {ni, gi, false}, {gi, di, false}} {
		if got := c.i.Implements(c.j); got != c.want {
			t.Errorf("%s implements %s: got %v", c.i.Name(), c.j.Name(), got)
		}
	}
}

// TestUnions checks unions of object types (WSL-T-0038): one Union per set
// of member representations, a literal type as part of a data shape's
// structure, the discriminants that make a union unrepresentable, and the
// conversions into and out of a union.
func TestUnions(t *testing.T) {
	p := load(t, `
interface Circle { kind: "circle"; r: number }
interface Rect { kind: "rect"; w: number; h: number }
type Shape = Circle | Rect;
type Shape2 = { kind: "rect"; w: number; h: number } | { kind: "circle"; r: number };
type Wide = { kind: string; r: number };
type Same = Circle | { kind: "circle"; r: number };
type AB = { kind: "a"; x: number } | { kind: 1; y: number };
type PQ = { kind: "p"; x: number } | { kind: "p"; y: string };
type XY = { x: number } | { y: string };
class Dog { name = "d"; }
class Puppy extends Dog {}
class Cat { name = "c"; }
type Pet = Dog | Cat;
declare const maybe: Shape | undefined;
`)
	c := p.Checker()
	m := typemap.New(c)
	of := func(name string) (typemap.Rep, error) {
		return m.Of(c.DeclaredTypeOfSymbol(c.SymbolAtLocation(p.Identifiers(name)[0])))
	}
	must := func(name string) typemap.Rep {
		r, err := of(name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return r
	}
	shape, shape2 := must("Shape"), must("Shape2")
	if shape.Kind() != typemap.KindUnion || !shape.Equal(shape2) || len(shape.Union().Members()) != 2 {
		t.Errorf("Shape = %s, Shape2 = %s: want one union of two members", shape.Describe(), shape2.Describe())
	}
	circle, wide := must("Circle"), must("Wide")
	if circle.Equal(wide) {
		t.Errorf("Circle and Wide are one struct; a literal type must be part of the structure")
	}
	if f, _ := circle.Shape().Field("kind"); f.Literal != `"circle"` {
		t.Errorf("Circle.kind's literal = %q", f.Literal)
	}
	if same := must("Same"); !same.Equal(circle) {
		t.Errorf("Same = %s, want the struct Circle", same.Describe())
	}
	if xy := must("XY"); xy.Kind() != typemap.KindUnion {
		t.Errorf("XY = %s, want a union", xy.Describe())
	}
	for name, want := range map[string]string{
		"AB": "its members disagree on the type of the discriminant 'kind'",
		"PQ": "have the same value \"p\" of the discriminant 'kind'",
	} {
		if _, err := of(name); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error %v, want one containing %q", name, err, want)
		}
	}
	pet, dog, puppy, cat := must("Pet"), must("Dog"), must("Puppy"), must("Cat")
	if !pet.Union().Covers(dog) || !pet.Union().Covers(puppy) || !pet.Union().Covers(cat) || pet.Union().Covers(circle) {
		t.Errorf("Pet covers the wrong classes")
	}
	maybe, err := m.Of(c.TypeOfSymbol(c.SymbolAtLocation(p.Identifiers("maybe")[0])))
	if err != nil || !maybe.Equal(shape) || maybe.Absent().Kind() != typemap.KindUndefined {
		t.Errorf("Shape | undefined = %s, %v", maybe.Describe(), err)
	}
	for _, tt := range []struct {
		from, to typemap.Rep
		want     typemap.Conversion
		ok       bool
	}{
		{circle, shape, typemap.ToUnion, true},
		{circle.OrAbsent(typemap.Undefined), maybe, typemap.ToUnionNullable, true},
		{shape, circle, typemap.FromUnion, true},
		{maybe, circle.OrAbsent(typemap.Undefined), typemap.FromUnion, true},
		{wide, shape, 0, false},
		{shape, wide, 0, false},
		{dog, pet, typemap.ToUnion, true},
		{pet, cat, typemap.FromUnion, true},
	} {
		got, ok := typemap.Convert(tt.from, tt.to)
		if ok != tt.ok || ok && got != tt.want {
			t.Errorf("Convert(%s, %s) = %v, %v; want %v, %v", tt.from.Describe(), tt.to.Describe(), got, ok, tt.want, tt.ok)
		}
	}
	if got := printed(t, typemap.FromUnion.Apply(ast.NewIdent("s"), circle)); got != "rt.Narrow[*"+circle.Shape().GoName()+"](s)" {
		t.Errorf("FromUnion: %s", got)
	}
	if got := printed(t, typemap.ToUnion.Apply(ast.NewIdent("c"), shape)); got != shape.Union().GoName()+"(c)" {
		t.Errorf("ToUnion: %s", got)
	}
}

// TestMixedShapes checks that the members of a mixed union are part of a
// data shape's structure (WSL-T-0039), while every mixed union is the same
// representation.
func TestMixedShapes(t *testing.T) {
	p := load(t, `
type SN = { v: string | number };
type NS = { v: number | string };
type SB = { v: string | boolean };
type SNU = { v?: string | number };
`)
	c := p.Checker()
	m := typemap.New(c)
	must := func(name string) typemap.Rep {
		r, err := m.Of(c.DeclaredTypeOfSymbol(c.SymbolAtLocation(p.Identifiers(name)[0])))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return r
	}
	sn, ns, sb, snu := must("SN"), must("NS"), must("SB"), must("SNU")
	if !sn.Equal(ns) {
		t.Errorf("SN and NS are different structs: %s, %s", sn.Describe(), ns.Describe())
	}
	if sn.Equal(sb) || sn.Equal(snu) {
		t.Errorf("SN is the struct of SB or SNU; the members of a mixed union must be part of the structure")
	}
	fsn, _ := sn.Shape().Field("v")
	fsb, _ := sb.Shape().Field("v")
	fsnu, _ := snu.Shape().Field("v")
	if !fsn.Rep.Equal(fsb.Rep) || fsn.Rep.Describe() != "any(number|string)" || fsnu.Rep.Describe() != "any(number|string|undefined)" {
		t.Errorf("fields %s, %s, %s", fsn.Rep.Describe(), fsb.Rep.Describe(), fsnu.Rep.Describe())
	}
}

// TestTuples maps tuple types (WSL-T-0045): an alias, an inline type, a
// labelled type and a readonly one of one structure are one Go type, named
// after the alias; literal types and the absent values of the elements are
// part of the structure; TupleOf gives the same struct as the type; a
// tuple's struct is never a data shape's; and a tuple may refer to itself.
func TestTuples(t *testing.T) {
	p := load(t, `
declare const inline: [string, number];
type Entry = [string, number];
type Again = readonly [string, number];
declare const labelled: [name: string, count: number];
declare const both: [string, number] | readonly [string, number];
declare const swapped: [number, string];
declare const literal: ["a" | "b", number];
declare const undef: [string, number | undefined];
declare const nul: [string, number | null];
declare const nested: [Entry[], [boolean], Entry | undefined];
declare const long: [number, number, number, number, number];
type List = [number, List | null];
declare const data: { V0: string; V1: number };
`)
	c := p.Checker()
	m := typemap.New(c)
	of := func(name string) typemap.Rep {
		t.Helper()
		r, err := m.Of(declaredType(t, p, name))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return r
	}
	typeOf := func(name string) tsc.Type {
		return c.DeclaredTypeOfSymbol(c.SymbolAtLocation(p.Identifiers(name)[0]))
	}
	// The inline type is mapped before any declaration names it.
	inline := of("inline")
	for _, name := range []string{"Entry", "Again", "List"} {
		if err := m.DeclareShape(typeOf(name), name, nil); err != nil {
			t.Fatal(err)
		}
	}
	made := m.TupleOf(typemap.String, typemap.Float64)
	m.NameShapes(names.NewScope(nil).Fresh)
	entry, _ := m.Of(typeOf("Entry"))
	again, _ := m.Of(typeOf("Again"))
	for name, r := range map[string]typemap.Rep{"inline": inline, "Again": again, "labelled": of("labelled"), "both": of("both"), "TupleOf": made} {
		if !r.Equal(entry) || r.Tuple() != entry.Tuple() || r.String() != "*Entry" {
			t.Errorf("%s is %s, not the struct of Entry, %s", name, r.Describe(), entry.Describe())
		}
	}
	if entry.Kind() != typemap.KindTuple || entry.Shape() != nil || !entry.Tuple().IsTuple() || !entry.IsReference() {
		t.Errorf("Entry is %s of kind %s, with the data shape %v", entry, entry.Kind(), entry.Shape())
	}
	for _, name := range []string{"swapped", "literal", "undef", "nul", "data"} {
		if of(name).Equal(entry) {
			t.Errorf("%s is the struct of Entry", name)
		}
	}
	if of("undef").Equal(of("nul")) {
		t.Errorf("an element that may be undefined and one that may be null are one structure")
	}

	list, _ := m.Of(typeOf("List"))
	for _, c := range []struct {
		r          typemap.Rep
		name, want string
	}{
		{entry, "*Entry", "V0 string; V1 float64"},
		{of("swapped"), "*Tuple_number_string", "V0 float64; V1 string"},
		{of("nested"), "*Tuple_TupleArray_Tuple_Tuple", "V0 *rt.Array[*Entry]; V1 *Tuple_boolean; V2 *Entry(undefined)"},
		{of("long"), "*Tuple_number_number_number_number_etc", "V0 float64; V1 float64; V2 float64; V3 float64; V4 float64"},
		{list, "*List", "V0 float64; V1 *List(null)"},
	} {
		var got []string
		for _, f := range c.r.Tuple().Fields() {
			got = append(got, f.GoName+" "+f.Rep.Describe())
		}
		if c.r.String() != c.name || strings.Join(got, "; ") != c.want {
			t.Errorf("%s: %s, want %s: %s", c.r, strings.Join(got, "; "), c.name, c.want)
		}
	}
}

// TestCollections checks when two maps or sets have one representation (only
// when their keys and values do, literal types and absent values included),
// the entries of a map, and the depths of null values.
func TestCollections(t *testing.T) {
	p := load(t, `export {};
declare const a: Map<string, number>;
declare const b: ReadonlyMap<string, number>;
declare const literal: Map<"a" | "b", number>;
declare const literal2: Map<"b" | "a", number>;
declare const maybe: Map<string, number | undefined>;
declare const nullable: Map<string, number | null>;
declare const arr: Map<string, number[]>;
declare const arrOrNull: Map<string, number[] | null>;
declare const mixed: Set<string | number>;
declare const mixed2: Set<string | boolean>;
declare const entry: [string, number];
declare const literalEntry: ["a" | "b", number];
declare const deep: Map<string, Set<(string | null)[]> | undefined> | null;
declare const conflict: Map<(string | null)[], (string | undefined)[]>;
`)
	m := typemap.New(p.Checker())
	of := func(name string) typemap.Rep {
		t.Helper()
		r, err := m.Of(declaredType(t, p, name))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return r
	}
	for _, tc := range []struct {
		a, b string
		same bool
	}{
		{"a", "b", true}, {"literal", "literal2", true}, {"a", "literal", false}, {"a", "maybe", false}, {"maybe", "nullable", false},
		{"arr", "arrOrNull", false}, {"mixed", "mixed2", false}, {"a", "mixed", false},
	} {
		x, y := of(tc.a), of(tc.b)
		if x.Equal(y) != tc.same || y.Equal(x) != tc.same {
			t.Errorf("%s and %s: Equal = %t, want %t", x.Describe(), y.Describe(), x.Equal(y), tc.same)
		}
		if _, ok := typemap.Convert(x, y); ok != tc.same {
			t.Errorf("%s converts to %s: %t, want %t", x.Describe(), y.Describe(), ok, tc.same)
		}
	}
	for name, entry := range map[string]string{"a": "entry", "literal": "literalEntry"} {
		if got, want := m.EntryOf(of(name)), of(entry); !got.Equal(want) {
			t.Errorf("the entries of %s are %s, want %s", name, got.Describe(), want.Describe())
		}
	}
	for name, want := range map[string]uint64{"a": 0, "maybe": 0, "nullable": 0b10, "deep": 0b1001} {
		if got, ok := of(name).NullMask(); !ok || got != want {
			t.Errorf("%s: NullMask = %b, %t, want %b", name, got, ok, want)
		}
	}
	if mask, ok := of("conflict").NullMask(); ok {
		t.Errorf("conflict: NullMask = %b, want none", mask)
	}
}

// TestArrayFits compares the representations of array types that are one Go
// type (WSL-T-0044): which are Equal, and which value fits which slot.
func TestArrayFits(t *testing.T) {
	const (
		same   = iota // Equal, and each fits the other
		toOnly        // the first fits the second, not the reverse
		none          // neither fits the other
	)
	tests := []struct {
		a, b string
		want int
	}{
		{`("a" | "b")[]`, `("b" | "a")[]`, same},
		{`string[]`, `Array<string>`, same},
		{`boolean[]`, `(true | false)[]`, same},
		{`(boolean | string)[]`, `(string | true | false)[]`, same},
		{`(string | "a")[]`, `string[]`, same},
		{`(Error | TypeError)[]`, `Error[]`, same},
		{`P[]`, `readonly P[]`, same}, // no other elements have *P
		{`string[][]`, `readonly string[][]`, same},
		{`("a" | "b")[]`, `string[]`, none},
		{`1[]`, `(1 | 2)[]`, none},
		{`true[]`, `boolean[]`, none},
		{`(string | number)[]`, `(string | number | boolean)[]`, none},
		{`("a" | number)[]`, `(string | number)[]`, none},
		{`(string | number)[]`, `(string | number | undefined)[]`, none},
		{`("a" | undefined)[]`, `(string | undefined)[]`, none},
		{`("a" | null | undefined)[]`, `(string | null | undefined)[]`, none},
		{`P[]`, `(P | null)[]`, none},
		{`TypeError[]`, `Error[]`, none},
		{`(TypeError | RangeError)[]`, `Error[]`, none},
		{`(() => "a")[]`, `(() => string)[]`, none},
		{`((x: string) => void)[]`, `((x: "a") => void)[]`, none},
		{`(() => never)[]`, `(() => void)[]`, none},
		{`("a" | "b")[][]`, `string[][]`, none},
		{`("a" | "b")[][]`, `readonly string[][]`, none},
		{`string[][]`, `(readonly string[])[]`, none},
		{`("a" | "b")[] | null`, `string[] | null`, none},
		{`Map<string, string[]>`, `Map<string, readonly string[]>`, none},
		{`{ xs: string[] }`, `{ xs: readonly string[] }`, none},
		{`{ f: () => "a" }`, `{ f: () => string }`, none},
		{`[string[], number]`, `[readonly string[], number]`, none},
		{`string[]`, `readonly string[]`, toOnly},
		{`("a" | "b")[]`, `readonly string[]`, toOnly},
		{`"a"[]`, `readonly ("a" | "b" | 1)[]`, none}, // string and any
		{`("a" | 1)[]`, `readonly (string | number)[]`, toOnly},
		{`readonly "a"[]`, `readonly string[]`, toOnly},
		{`"ab"[]`, "readonly `a${string}`[]", toOnly},
		{`P[]`, `readonly (P | null)[]`, toOnly},
		{`(string | number)[]`, `readonly (string | number | undefined)[]`, toOnly},
		{`("a" | "b")[][]`, `readonly (readonly string[])[]`, toOnly},
		{`(xs: readonly string[]) => void`, `(xs: "a"[]) => void`, toOnly},
		{`(xs: string[]) => void`, `(xs: "a"[]) => void`, none},
		{`() => "a"[]`, `() => string[]`, none},
		{`() => "a"[]`, `() => readonly string[]`, toOnly},
		{`(...xs: string[]) => void`, `(...xs: "a"[]) => void`, same}, // the elements, which are copied
		{`(...xs: string[][]) => void`, `(...xs: "a"[][]) => void`, none},
	}
	var src strings.Builder
	src.WriteString("interface P { x: number }\n")
	for i, tc := range tests {
		fmt.Fprintf(&src, "declare const a%d: %s;\ndeclare const b%d: %s;\n", i, tc.a, i, tc.b)
	}
	p := load(t, src.String())
	m := typemap.New(p.Checker())
	for i, tc := range tests {
		a, err1 := m.Of(declaredType(t, p, fmt.Sprintf("a%d", i)))
		b, err2 := m.Of(declaredType(t, p, fmt.Sprintf("b%d", i)))
		if err1 != nil || err2 != nil {
			t.Errorf("%s and %s: %v, %v", tc.a, tc.b, err1, err2)
			continue
		}
		ab, ba := a.Fits(b), b.Fits(a)
		if ab != (tc.want == same || tc.want == toOnly) || ba != (tc.want == same) {
			t.Errorf("%s (%s) and %s (%s): fits %t, reverse %t", tc.a, a.Describe(), tc.b, b.Describe(), ab, ba)
		}
		if a.Equal(b) && !(ab && ba) {
			t.Errorf("%s and %s are Equal but do not fit each other", tc.a, tc.b)
		}
	}
}
