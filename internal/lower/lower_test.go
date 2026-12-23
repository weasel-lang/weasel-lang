package lower_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/driver"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/emit"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/lower"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/subset"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
)

const tsconfig = `{
    "compilerOptions": {
        "strict": true,
        "exactOptionalPropertyTypes": true,
        "noUncheckedIndexedAccess": true,
        "target": "esnext",
        "module": "esnext"
    }
}
`

// project writes a project with main.wsl.ts (source) and returns its directory.
func project(t *testing.T, source string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range map[string]string{"tsconfig.json": tsconfig, "main.wsl.ts": source} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// lowerSource loads, validates and lowers source, failing the test on any
// diagnostic before lowering, and returns the lowering's result.
func lowerSource(t *testing.T, source string) (*emit.Unit, []diag.Diagnostic, string) {
	t.Helper()
	dir := project(t, source)
	p, ds := tsc.Load(context.Background(), dir)
	if p == nil || len(ds) != 0 {
		t.Fatalf("loading:\n%s\nsource:\n%s", diag.FormatAll(ds), source)
	}
	defer p.Close()
	if ds := subset.Validate(p); len(ds) != 0 {
		t.Fatalf("validating:\n%s\nsource:\n%s", diag.FormatAll(ds), source)
	}
	u, ds := lower.Lower(p)
	return u, ds, dir
}

// directive matches the line directives of generated code.
var directive = regexp.MustCompile(`(?m)/\*line [^*]*\*/ |^//line .*\n`)

// generate lowers source and returns the generated main.go, formatted and
// self-checked, without its line directives.
func generate(t *testing.T, source string) string {
	t.Helper()
	u, ds, dir := lowerSource(t, source)
	if len(ds) != 0 {
		t.Fatalf("lowering:\n%s\nsource:\n%s", diag.FormatAll(ds), source)
	}
	src, ds := emit.Generate(u, filepath.Join(dir, ".weasel", "gen"))
	if len(ds) != 0 {
		t.Fatalf("generating:\n%s\nsource:\n%s", diag.FormatAll(ds), source)
	}
	return directive.ReplaceAllString(string(src), "")
}

// contains fails the test unless the generated code contains each of want.
func contains(t *testing.T, src string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(src, w) {
			t.Errorf("the generated code lacks %q:\n%s", w, src)
		}
	}
}

// lacks fails the test if the generated code contains any of bad.
func lacks(t *testing.T, src string, bad ...string) {
	t.Helper()
	for _, b := range bad {
		if strings.Contains(src, b) {
			t.Errorf("the generated code contains %q:\n%s", b, src)
		}
	}
}

// run builds source with the default pipeline and runs it.
func run(t *testing.T, source string) (stdout, stderr string, code int) {
	t.Helper()
	if testing.Short() {
		t.Skip("builds and runs a Go program")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go command not found")
	}
	dir := project(t, source)
	res, ds := driver.Default.Build(context.Background(), driver.BuildOptions{Project: dir, OutputDir: dir})
	if diag.HasErrors(ds) {
		t.Fatalf("building:\n%s\nsource:\n%s", diag.FormatAll(ds), source)
	}
	cmd := exec.Command(res.Exe)
	cmd.Dir = dir
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		code = exit.ExitCode()
	case err != nil:
		t.Fatal(err)
	}
	return out.String(), errOut.String(), code
}

// wantOutput runs source and requires exit code 0, no stderr and stdout.
func wantOutput(t *testing.T, source, stdout string) {
	t.Helper()
	out, errOut, code := run(t, source)
	if code != 0 || errOut != "" || out != stdout {
		t.Errorf("exit %d, stdout %q, stderr %q; want stdout %q\nsource:\n%s", code, out, errOut, stdout, source)
	}
}

// TestSum checks the example of WSL-A-0002: the parameter is a
// *rt.Array[float64], the inferred result float64, and for…of iterates with
// the live-length iterator.
func TestSum(t *testing.T) {
	src := generate(t, "export function sum(xs: number[]) {\n    let total = 0;\n    for (const x of xs) {\n        total += x;\n    }\n    return total;\n}\n")
	contains(t, src, `func Sum(xs *rt.Array[float64]) float64 {
	var total float64 = 0
	for x := range xs.Values() {
		total += x
	}
	return total
}`)
}

// TestConstants checks the numeric constant scheme (num.go): constant
// operations that Go would fold differently from JavaScript run at run time.
func TestConstants(t *testing.T) {
	src := generate(t, `let n = 1;
console.log(0.1 + 0.2, 24 * 60 * 60, 1 / 0, 7 / 2, 6 / 3, 0 * -5, -0, 1e400, 3 - 5, 2 ** 53 + 1, n);
const big = 123456789 * 987654321;
console.log(big, 0.5 < 0.25, 1 === 1.0);
`)
	contains(t, src,
		"var n float64 = 1", // := would declare an int
		"rt.ConsoleLog(rt.Num(0.1)+0.2, float64(24*60*60), rt.Num(1)/0, rt.Num(7)/2, float64(6/3), float64(rt.Num(0)*-5), -rt.Num(0), math.Inf(1), float64(3-5), rt.Pow(2, 53)+1, n)",
		"big := float64(rt.Num(123456789) * 987654321)",
		"rt.ConsoleLog(big, 0.5 < 0.25, 1 == 1)",
	)
	wantOutput(t, `console.log(0.1 + 0.2, 0.1 + 0.2 + 0.3, 1 / 0, -1 / 0, 0 / 0, 7 / 2, 0 * -5, -0, 1 / -0, -(1 - 1), 1e400, 2 ** 53 + 1);
`, "0.30000000000000004 0.6000000000000001 Infinity -Infinity NaN 3.5 -0 -0 -Infinity -0 Infinity 9007199254740992\n")
}

// TestNoFusedMultiplyAdd checks that products are rounded before they are
// added: Go may otherwise fuse them into an FMA (gc does on arm64).
func TestNoFusedMultiplyAdd(t *testing.T) {
	source := "let p = 0.1;\nlet q = 10;\nconst prod = p * q;\nconsole.log(p * q - 1, prod - 1);\n"
	contains(t, generate(t, source), "prod := float64(p * q)", "rt.ConsoleLog(float64(p*q)-1, prod-1)")
	wantOutput(t, source, "0 0\n")
}

// TestHoisting checks function hoisting: top-level functions are Go
// functions, nested ones used before their declaration (or recursively) are
// declared at the top of their block, and the variables they use ahead.
func TestHoisting(t *testing.T) {
	source := `console.log(outer(1));
function outer(n: number): number {
    const offset = 10;
    const early = helper(n);
    function helper(k: number): number { return k + offset; }
    function ping(k: number): number { if (k <= 0) return 0; return pong(k - 1) + 1; }
    function pong(k: number): number { if (k <= 0) return 0; return ping(k - 1) + 10; }
    function inPlace(k: number): number { return k * 2; }
    return early + ping(5) + inPlace(1);
}
`
	contains(t, generate(t, source), `func outer(n float64) float64 {
	var offset float64
	var helper func(float64) float64
	var ping func(float64) float64
	var pong func(float64) float64
	helper = func(k float64) float64 {`,
		"offset = 10\n\tearly := helper(n)",
		"inPlace := func(k float64) float64 {",
	)
	wantOutput(t, source, "36\n")
}

// TestTopLevelVariables checks that top-level variables that functions use
// are package-level variables initialized in rt.Main, in source order, and
// that the others are local to the program body.
func TestTopLevelVariables(t *testing.T) {
	source := `const a = 1;
let b = a + 1;
function f(): number { return b * 10; }
const c = f();
console.log(c);
`
	src := generate(t, source)
	contains(t, src, "var b float64\n", "func f() float64 {", "var a float64 = 1", "b = a + 1\n\t\tc := f()")
	lacks(t, src, "var a float64\n", "var c float64\n")
	wantOutput(t, source, "20\n")
}

// TestAssignmentAsValue checks that assignments, ++ and -- used as values
// become function literals, and that statement forms stay plain.
func TestAssignmentAsValue(t *testing.T) {
	source := `let x = 0;
let y = 0;
let i = 0;
x = y = 7;
i++;
x += 1;
console.log(x, y, i++, ++i, (y -= 2), i);
`
	src := generate(t, source)
	contains(t, src,
		"x = func() float64 {\n\t\t\ty = 7\n\t\t\treturn y\n\t\t}()",
		"\t\ti++\n",
		"\t\tx += 1\n",
		"old := i\n\t\t\ti++\n\t\t\treturn old",
	)
	wantOutput(t, source, "8 7 1 3 5 3\n")
}

// TestArrayPatternIterator: an array pattern reads through an iterator where
// a default or a target may change the array, also by assigning an element,
// and by index otherwise.
func TestArrayPatternIterator(t *testing.T) {
	const decls = `const xs: number[] = [1];
const ys: number[] = [1];
const t: [number, number] = [1, 2];
const d: Record<string, number> = {};
const fs: (() => number)[] = [];
`
	for _, stmt := range []string{
		"const [a = (ys[0] = 1), b] = xs; console.log(a, b);",
		"if (ys[0] !== undefined) { const [a = (ys[0] += 1), b] = xs; console.log(a, b); }",
		"if (ys[0] !== undefined) { const [a = ys[0]++, b] = xs; console.log(a, b); }",
		"if (ys[0] !== undefined) { const [a = --ys[0], b] = xs; console.log(a, b); }",
		"const [a = [(ys[0]) = 1].length, b] = xs; console.log(a, b);",
		"const [a = ([ys[0] = 0] = ys).length, b] = xs; console.log(a, b);",
		"const [a = ys.push(1), b] = xs; console.log(a, b);",
		"[ys[0] = 1, ys[1] = 2] = xs;",
	} {
		contains(t, generate(t, decls+stmt), "it := xs.Iter()")
	}
	for _, stmt := range []string{
		"const [a = ys[0], b = ys.length, ...c] = xs; console.log(a, b, c);",
		"const [a = (t[0] === 1 ? 1 : 2), b = d.k] = xs; console.log(a, b);",
		"const [a = (d.k = 1), b = (d[\"m\"] = 2)] = xs; console.log(a, b);",
		"const [a = () => (ys[0] = 1), b = () => ys.push(1)] = fs; console.log(a(), b());",
	} {
		lacks(t, generate(t, decls+stmt), ".Iter()")
	}
}

// TestEvaluationOrder checks that a variable read before a call that
// assigns it is pinned, so that Go reads it first, as JavaScript does.
func TestEvaluationOrder(t *testing.T) {
	source := `let k = 5;
let total = 1;
function bump(): number { total = 100; return 1; }
console.log(k + (k = 10), k, total + bump());
let acc = 1;
function grow(): number { acc = 50; return 1; }
acc += grow();
let safe = 1;
console.log(safe + bump(), acc);
let m = 2;
function setM(): number { m = 10; return 0; }
console.log(m * 3 + setM());
`
	src := generate(t, source)
	contains(t, src, "rt.Num(k)+func() float64 {", "rt.Num(total)+bump()", "acc = rt.Num(acc) + grow()", "rt.ConsoleLog(safe+bump(), acc)",
		"rt.Num(float64(m*3)) + setM()")
	wantOutput(t, source, "15 10 2\n2 2\n6\n")
}

// TestStringConcat checks that string concatenation, template literals and
// += lower to Go '+' (WSL-A-0004), flattened into one chain with adjacent
// texts joined, and that the parts are evaluated in JavaScript's order.
func TestStringConcat(t *testing.T) {
	source := `let s = "a";
let n = 1;
function bump(): string { s = "z"; n = 9; return "!"; }
s += n;
s += "b" + true;
console.log(s + bump() + n);
s = "a";
s += bump();
console.log(s, "<" + ` + "`${n}|${s}`" + ` + ">", ` + "`x${s}` + `y`" + `);
const e = "";
console.log("[" + e + "]", ` + "`${e}`" + ` === "");
`
	src := generate(t, source)
	contains(t, src,
		"s += rt.NumberToString(n)\n",
		`s += "b" + rt.BoolToString(true)`,
		`rt.ConsoleLog(rt.Val(s) + bump() + rt.NumberToString(n))`,
		`s = rt.Val(s) + bump()`,
		`"<"+rt.NumberToString(n)+"|"+s+">"`,
		`"x"+s+"y"`,
		`"["+e+"]"`,
	)
	lacks(t, src, "StrConcat")
	wantOutput(t, source, "a1btrue!9\na! <9|a!> xa!y\n[] true\n")
}

// TestRule0 checks the conversions at references (Rule 0 of WSL-A-0003): a
// T | undefined narrowed to T is unwrapped, and undefined tests use the
// representation's absent value.
func TestRule0(t *testing.T) {
	source := `function f(x: number | undefined, xs: number[] | undefined): number {
    if (x !== undefined && xs !== undefined) {
        return x + xs.length;
    }
    if (x === undefined) {
        return -1;
    }
    return x;
}
const ys = [1];
const y = ys[0];
console.log(f(1, ys), f(undefined, ys), f(2, undefined), y, ys[3] === undefined, y === 1);
let m: number | undefined;
m = 4;
console.log(m * 2);
`
	contains(t, generate(t, source),
		"if x.IsSome() && xs != nil {\n\t\treturn x.Value() + xs.Len()",
		"if !x.IsSome() {",
		"return x.Value()",
		"y := ys.Get(0)",
		"!ys.Get(3).IsSome()",
		"y == rt.Some[float64](1)",
		"m = rt.Some[float64](4)",
		"float64(m.Value() * 2)",
	)
	wantOutput(t, source, "2 -1 2 1 true true\n8\n")
}

// TestNames checks the name mapping: exports are capitalized, Go keywords
// and predeclared names are escaped, and collisions get a suffix.
func TestNames(t *testing.T) {
	source := `export function sum(xs: number[]): number { return xs.length; }
function Sum(): string { return "other"; }
function len(s: string): string { return s + "!"; }
const type = "t";
let $el = 1;
for (const _ of [1]) {}
console.log(sum([1]), Sum(), len("ab"), type, $el);
`
	src := generate(t, source)
	contains(t, src, "func Sum(xs *rt.Array[float64]) float64", "func Sum_2() string", "func len_(s string) string",
		`type_ := "t"`, "var _x24_el float64 = 1", "for range rt.NewArray[float64](1).Values()")
	wantOutput(t, source, "1 other ab! t 1\n")
}

// TestStringLiterals checks that string literals and template texts are Go
// string literals holding UTF-8: a surrogate pair written as escapes, in
// either form, is its code point, and escapes become characters (or Go
// escapes for unprintable ones). Lone surrogates are rejected before
// lowering (WSL-A-0004).
func TestStringLiterals(t *testing.T) {
	source := `const n = 1;
const pair = "\uD83D\uDE00";
console.log(pair, "\u{1F600}", "\u{D83D}\u{DE00}" + "é\t\x41\u00e9", ` + "`<\\uD83D\\uDE00${n}\\u{1F600}>`" + `);
`
	src := generate(t, source)
	contains(t, src, `pair := "😀"`, `rt.ConsoleLog(pair, "😀", "😀é\tAé", "<😀"+rt.NumberToString(n)+"😀>")`)
	lacks(t, src, `\x`, `\u`)
	wantOutput(t, source, "😀 😀 😀é\tAé <😀1😀>\n")
}

// TestUnusedVariables checks that a local that is never read is used with
// _ = x, as Go requires.
func TestUnusedVariables(t *testing.T) {
	source := `function f(): void {
    let unused = 1;
    unused = 2;
    const neverRead = "x";
    function helper(): void {}
}
f();
for (let i = 0; ; i = 1) { break; }
for (let x of [1]) { x = 2; }
console.log("ok");
`
	contains(t, generate(t, source), "_ = unused", "_ = neverRead", "_ = helper", "_ = i", "_ = x")
	wantOutput(t, source, "ok\n")
}

// TestPerIterationBindings checks that each iteration of a for loop has
// its own let binding, as closures see it.
func TestPerIterationBindings(t *testing.T) {
	wantOutput(t, `const fs: (() => number)[] = [];
for (let i = 0; i < 3; i++) { fs.push(() => i); }
for (const f of fs) console.log(f());
`, "0\n1\n2\n")
}

// TestTrapPosition checks that a runtime trap reports the TypeScript file
// and line, through the line directives, and exits with code 70.
func TestTrapPosition(t *testing.T) {
	stdout, stderr, code := run(t, "const xs = [1, 2];\nconsole.log(xs.length);\nxs[5] = 1;\nconsole.log(\"not reached\");\n")
	if code != 70 || stdout != "2\n" ||
		!strings.HasPrefix(stderr, "weasel: runtime error: array index 5 out of range for a write (length 2)\n    at ") ||
		!strings.HasSuffix(stderr, "main.wsl.ts:3\n") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// TestFunctionAdapter checks that a function value whose Go type differs from
// its slot's is wrapped in an adapter where it can be (by its name for a
// function declaration or const, else evaluated once, with nil kept nil),
// that one that cannot be adapted is reported as not supported yet, and
// that an arrow function written in such a slot gets the slot's signature.
func TestFunctionAdapter(t *testing.T) {
	_, ds, _ := lowerSource(t, "function total(xs: (number | undefined)[]): number { return xs.length; }\nconst f: (xs: number[]) => number = total;\nf([1]);\n")
	if len(ds) != 1 || ds[0].Code != diag.UnsupportedSyntax.ID || ds[0].Line != 2 || !strings.Contains(ds[0].Message, "cannot adapt it") {
		t.Errorf("diagnostics:\n%s", diag.FormatAll(ds))
	}
	adapters := `function inc(x: number, by: number = 1): number { return x + by; }
const f: (x: number) => void = inc;
f(1);
let g: (x: number, y?: number) => number = inc;
const h: (x: number) => number = g;
g = (x) => x * 100;
let m: ((x: number, y?: number) => number) | undefined;
const n: ((x: number) => number) | undefined = m;
function sum(...xs: number[]): number { let t = 0; for (const x of xs) t += x; return t; }
const two: (a: number, b: number) => number = sum;
const more: (a: number, ...bs: number[]) => number = sum;
function nested(use: (f: (n: number) => void) => void): void { use((k) => console.log(k)); }
function wants(f: (n: number, m?: number) => void): void { f(4); }
nested(wants);
console.log(h(2), g(2), n === undefined, two(1, 2), more(1), more(1, 2, 3));
`
	contains(t, generate(t, adapters),
		"f := func(p0 float64) {\n\t\t\tinc(p0, rt.None[float64]())\n\t\t}",
		// The program's own f is not captured: the adapter's is f_2.
		"h := func(f_2 func(float64, rt.Opt[float64]) float64) func(float64) float64 {\n\t\t\treturn func(p0 float64) float64 {\n\t\t\t\treturn f_2(p0, rt.None[float64]())",
		"if f_2 == nil {\n\t\t\t\treturn nil\n\t\t\t}",
		"return sum(rt.NewArray[float64](p0, p1))",
		"return sum(rt.NewArray[float64](rt.Concat([]float64{p0}, p1.Spread())...))",
		"return func(p0_2 float64, _ rt.Opt[float64]) {\n\t\t\t\t\tf_2(p0_2)",
	)
	wantOutput(t, adapters, "4\n3 200 true 3 1 6\n")

	source := `let total = 0;
function each(xs: number[], f: (x: number, i: number) => void): void {
    let i = 0;
    for (const x of xs) f(x, i++);
}
each([1, 2, 3], (x) => total += x);
each([4], (x) => { return total += x; });
console.log(total);
`
	contains(t, generate(t, source), "each(rt.NewArray[float64](1, 2, 3), func(x, _ float64) {")
	wantOutput(t, source, "10\n")
}

// TestUnexpectedConstruct checks that lowering a construct outside the
// subset (which the validator would have rejected) is an internal error at
// its position, not a panic or a guess.
func TestUnexpectedConstruct(t *testing.T) {
	dir := project(t, "console.log(1);\nenum E { A }\n")
	p, ds := tsc.Load(context.Background(), dir)
	if p == nil || len(ds) != 0 {
		t.Fatalf("loading:\n%s", diag.FormatAll(ds))
	}
	defer p.Close()
	u, ds := lower.Lower(p)
	if u != nil || len(ds) == 0 || ds[0].Code != diag.Internal.ID || ds[0].Line != 2 {
		t.Errorf("unit %v, diagnostics:\n%s", u != nil, diag.FormatAll(ds))
	}
}

// TestUnreachableCode checks that statements after a return (unreachable in
// JavaScript, and reported by go vet in Go) are left out, that a variable
// read only there is still used, and that a function declared there is
// hoisted.
func TestUnreachableCode(t *testing.T) {
	source := `function f(): number {
    const x = 1;
    return later();
    console.log(x);
    function later(): number { return 2; }
}
console.log(f());
`
	src := generate(t, source)
	contains(t, src, "_ = x\n", "later = func() float64 {")
	lacks(t, src, "rt.ConsoleLog(x)")
	wantOutput(t, source, "2\n")
}

// TestConditional checks the shapes of c ? a : b (WSL-T-0018): if statements
// where the conditional is a statement, a declaration's or assignment's
// value or the returned value, an immediately invoked function literal
// elsewhere, else-if chains for nested conditionals, and branches converted
// to the slot's representation (Rule 0).
func TestConditional(t *testing.T) {
	source := `function grade(n: number): string {
    return n > 8 ? "A" : n > 4 ? "B" : "C";
}
let calls = 0;
function note(n: number): number { calls++; return n; }
const big = grade(9) === "A";
const v = big ? note(1) : note(2);
let w: number | undefined = big ? undefined : 3;
w = big ? 5 : big ? 6 : undefined;
big ? note(3) : note(4);
const xs: number[] = big ? [] : [1];
console.log(grade(5), grade(1), v, w, calls, xs.length, big ? note(7) : -1, calls);
`
	src := generate(t, source)
	contains(t, src,
		"if n > 8 {\n\t\treturn \"A\"\n\t}\n\tif n > 4 {\n\t\treturn \"B\"\n\t}\n\treturn \"C\"",
		"var v float64\n\t\tif big {\n\t\t\tv = note(1)\n\t\t} else {\n\t\t\tv = note(2)\n\t\t}",
		"w = rt.None[float64]()",
		"} else if big {\n\t\t\tw = rt.Some[float64](6)\n\t\t} else {\n\t\t\tw = rt.None[float64]()\n\t\t}",
		"if big {\n\t\t\tnote(3)\n\t\t} else {\n\t\t\tnote(4)\n\t\t}",
		"xs = rt.NewArray[float64]()",
		"func() float64 {\n\t\t\tif big {\n\t\t\t\treturn note(7)\n\t\t\t}\n\t\t\treturn -1\n\t\t}()",
	)
	wantOutput(t, source, "B C 1 5 2 0 7 3\n")
}

// TestNullish checks the shapes of ?? and ??=: ValueOr for an rt.Opt with
// a literal default, an immediately invoked function literal otherwise
// (testing a reference against nil), and an if statement for ??= and for
// ?? as a statement.
func TestNullish(t *testing.T) {
	source := `const xs: number[] = [1];
let f: ((x: number) => number) | undefined;
const g = (x: number): number => x + 1;
function d(): number { console.log("d"); return 9; }
let n: number | undefined;
n ??= 4;
xs[3] ?? d();
console.log(xs[0] ?? 0, xs[2] ?? d(), (f ?? g)(1), n);
`
	src := generate(t, source)
	contains(t, src,
		"xs.Get(0).ValueOr(0)",
		"if v, ok := xs.Get(2).Get(); ok {\n\t\t\t\treturn v\n\t\t\t}\n\t\t\treturn d()",
		"if v := f; v != nil {",
		"if !n.IsSome() {\n\t\t\tn = rt.Some[float64](4)\n\t\t}",
		"if !xs.Get(3).IsSome() {\n\t\t\td()\n\t\t}",
	)
	wantOutput(t, source, "d\nd\n1 9 2 4\n")
}

// TestDoWhile checks that do…while lowers to a for loop that skips the
// condition on the first iteration, so that continue evaluates it, and that
// do…while (true) is a plain for loop, which Go sees as terminating.
func TestDoWhile(t *testing.T) {
	source := `let i = 0;
do {
    i++;
    if (i < 3) continue;
} while (i < 5);
function first(): number {
    let n = 0;
    do { n++; if (n * n > 10) return n; } while (true);
}
console.log(i, first());
`
	src := generate(t, source)
	// The function first takes the name first, so the loop's flag is first_2.
	contains(t, src, "for first_2 := true; first_2 || i < 5; first_2 = false {", "for {\n")
	wantOutput(t, source, "5 4\n")
}

// TestLabels checks labelled statements: a loop keeps its label, a block's
// label follows it and break becomes goto, unused labels are left out, and
// labels are renamed where they are Go keywords or used twice.
func TestLabels(t *testing.T) {
	source := `range: for (let i = 0; i < 3; i++) {
    for (let j = 0; j < 3; j++) {
        if (j > i) continue range;
        if (i === 2) break range;
    }
}
done: {
    for (let i = 0; i < 3; i++) {
        if (i === 1) break done;
    }
    console.log("not reached");
}
unused: for (let i = 0; i < 1; i++) {}
same: for (let i = 0; i < 1; i++) { break same; }
same: for (let i = 0; i < 1; i++) { continue same; }
function count(): number {
    let n = 0;
    outer: while (true) {
        while (true) {
            n++;
            if (n > 3) break outer;
        }
    }
    return n;
}
function gone(): number {
    dead: for (let i = 0; i < 3; i++) {
        return i;
        break dead;
    }
    return -1;
}
console.log(count(), gone());
`
	src := generate(t, source)
	contains(t, src, "range_:\n", "continue range_", "break range_", "goto done", "done:\n", "same:\n", "same_2:\n",
		"break same\n", "continue same_2\n", "break outer", "return n")
	lacks(t, src, "unused", "dead")
	wantOutput(t, source, "4 0\n")
}

// TestBitwise checks the bitwise and shift operators: ToInt32 and ToUint32
// conversions at run time, constant operands converted at compile time,
// constant operations folded, and the compound assignments.
func TestBitwise(t *testing.T) {
	source := `let x = -5.5;
const c = 33;
console.log(x & 255, x >>> 0, x << c, 1 << x, -1 >>> 28, 1 << 31, 2 ** 32 + 3 | 0);
x |= 3;
x >>>= 1;
console.log(x);
`
	src := generate(t, source)
	contains(t, src,
		"float64(rt.ToInt32(x)&255)",
		"float64(rt.ToUint32(x)>>0)",
		"float64(rt.ToInt32(x)<<(rt.ToUint32(c)&31))",
		"float64(int32(1)<<(rt.ToUint32(x)&31))",
		"15.0, -2147483648.0, float64(rt.ToInt32(rt.Pow(2, 32)+3)|0))",
		"x = float64(rt.ToInt32(x) | 3)",
		"x = float64(rt.ToUint32(x) >> 1)",
	)
	wantOutput(t, source, "251 4294967291 -10 134217728 15 -2147483648 3\n2147483645\n")
}

// TestBooleanConditions checks that boolean conditions, '!' on booleans and
// '&&' and '||' between booleans lower exactly as before truthiness:
// to the boolean itself and Go's operators.
func TestBooleanConditions(t *testing.T) {
	source := `function flag(b: boolean): boolean { return b; }
const a = flag(true);
const b = flag(false);
let i = 0;
if (a && !b) { i++; }
while (i < 3 || b) { i++; }
do { i--; } while (!a);
for (; a && i < 5;) { i++; }
const c = a || b;
console.log(i, c, !c, a ? 1 : 2);
`
	src := generate(t, source)
	contains(t, src,
		"if a && !b {",
		"for i < 3 || b {",
		"first || !a",
		"for a && i < 5 {",
		"c := a || b",
		"rt.ConsoleLog(i, c, !c, func() float64 {\n\t\t\tif a {",
	)
	lacks(t, src, "rt.Truthy", "!= \"\"", "ValueOr")
	wantOutput(t, source, "5 true false 1\n")
}

// TestTruthiness checks the inline tests of numbers, strings, optionals and
// optional arrays in conditions and under '!', and rt.Truthy for a number
// that is not a variable.
func TestTruthiness(t *testing.T) {
	source := `function num(x: number): number { return x; }
const n = num(0 / 0);
const s = "";
let o: number | undefined = n > 0 ? 1 : undefined;
let os: string | undefined = n > 0 ? s : undefined;
let xs: number[] | undefined;
if (n) { console.log("n"); }
while (s) { break; }
if (o || os) { console.log("o"); }
if (xs) { console.log("xs"); }
console.log(!n, !s, !o, !xs, num(-0) ? "T" : "F", s && n ? 1 : 2);
`
	src := generate(t, source)
	contains(t, src,
		"if n != 0 && n == n {",
		"for s != \"\" {",
		"if rt.Truthy(o.ValueOr(0)) || os.ValueOr(\"\") != \"\" {",
		"if xs != nil {",
		"n == 0 || n != n, s == \"\", !rt.Truthy(o.ValueOr(0)), xs == nil",
		"if rt.Truthy(num(-rt.Num(0))) {",
		"if s != \"\" && (n != 0 && n == n) {",
	)
	wantOutput(t, source, "true true true true F 2\n")
}

// TestLogicalOperands checks '&&' and '||' that return an operand: if
// statements in place of a declaration, assignment, statement or return,
// the left operand evaluated once, an rt.Opt unwrapped where it decides,
// chains as else-if chains, and a function literal elsewhere.
func TestLogicalOperands(t *testing.T) {
	source := `function str(s: string): string { return s; }
function first(a: string, b: string): string { return str(a) || b; }
function num(n: number): number { return n; }
function zero(n: number): number { return num(0) && n; }
const s = str("");
const named = s || "anon";
let title = s;
title = title || "untitled";
let o: number | undefined = s ? 1 : undefined;
const d = o || 7;
title && console.log("titled");
console.log(named, title, d, first("", "b"), zero(5), s || "x" || "y", s || title || "z", (s || "w") + "!");
`
	src := generate(t, source)
	contains(t, src,
		"var named string\n\t\tif s != \"\" {\n\t\t\tnamed = s\n\t\t} else {\n\t\t\tnamed = \"anon\"\n\t\t}",
		"if title == \"\" {\n\t\t\ttitle = \"untitled\"\n\t\t}",
		"if v, ok := o.Get(); ok && (v != 0 && v == v) {\n\t\t\td = v\n\t\t} else {\n\t\t\td = 7\n\t\t}",
		"if title != \"\" {\n\t\t\trt.ConsoleLog(\"titled\")\n\t\t}",
		"if v := str(a); v != \"\" {\n\t\treturn v\n\t}\n\treturn b",
		"if v := num(0); v == 0 || v != v {\n\t\treturn v\n\t}\n\treturn n",
		"if s != \"\" {\n\t\t\t\treturn s\n\t\t\t}\n\t\t\treturn \"x\"",
		"if s != \"\" {\n\t\t\t\treturn s\n\t\t\t}\n\t\t\tif title != \"\" {\n\t\t\t\treturn title\n\t\t\t}\n\t\t\treturn \"z\"",
	)
	wantOutput(t, source, "titled\nanon untitled 7 b 0 x untitled w!\n")
}

// TestSwitch checks the shapes of switch statements: fallthrough only where
// a clause can complete, no trailing break, grouped cases, default in the
// middle, a tagless switch for switch (true), repeated constants wrapped, a
// labelled switch, and a function that ends in a switch with no panic after
// it.
func TestSwitch(t *testing.T) {
	source := `function f(n: number): string {
    let out = "";
    switch (n) {
        case 1:
        case 2:
            out += "a";
            break;
        default:
            out += "d";
        case 3:
            out += "c";
            if (n > 5) {
                break;
            }
        case 4:
        case 1:
            out += "e";
    }
    return out;
}
function g(s: string): number {
    switch (s) {
        case "x":
            return 1;
        default:
            return 2;
    }
}
function h(n: number): string {
    sw: switch (true) {
        case n > 1:
            for (;;) {
                break sw;
            }
        default:
            return "small";
    }
    return "big";
}
console.log(f(1), f(3), f(4), f(9), g("x"), g("y"), h(0), h(2));
`
	src := generate(t, source)
	contains(t, src, "case 1, 2:\n", "\tdefault:\n\t\tout += \"d\"\n\t\tfallthrough\n\tcase 3:",
		"\t\t\tbreak\n\t\t}\n\t\tfallthrough\n\tcase 4, rt.Num(1):\n\t\tout += \"e\"\n\t}",
		"sw:\n\tswitch {\n\tcase n > 1:", "break sw")
	lacks(t, src, "out += \"a\"\n\t\tbreak", "panic(\"unreachable\")")
	wantOutput(t, source, "a ce e dc 1 2 small big\n")
}

// TestSwitchScope checks a variable declared in one clause and used in
// another: it is declared before the switch with an initialization flag,
// and an access from another clause before the declaration has run throws
// JavaScript's ReferenceError.
func TestSwitchScope(t *testing.T) {
	source := `function f(n: number): void {
    switch (n) {
        case 1:
            let y = 1;
            console.log("one", y);
        case 2:
            console.log("two");
            y = 2;
            console.log(y);
    }
}
f(1);
f(2);
`
	src := generate(t, source)
	contains(t, src, "var y float64\n", "var yInit bool\n", "y = 1\n\t\t\tyInit = true\n",
		"rt.ConsoleLog(\"one\", y)", "y = rt.TDZ(2.0, yInit, \"y\")", "rt.ConsoleLog(rt.TDZ(y, yInit, \"y\"))")
	stdout, stderr, code := run(t, source)
	if code != 1 || stdout != "one 1\ntwo\n2\ntwo\n" ||
		!strings.HasPrefix(stderr, "Uncaught ReferenceError: Cannot access 'y' before initialization\n    at ") ||
		!strings.HasSuffix(stderr, "main.wsl.ts:8\n") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// TestEarlyAccess checks the accesses that may come before a declaration has
// run (WSL-T-0027): they check an initialization flag, which is set after the
// initializer's value is stored, and throw JavaScript's ReferenceError.
func TestEarlyAccess(t *testing.T) {
	source := `function show(): void { console.log(x); }
show();
let x = 1;
`
	src := generate(t, source)
	contains(t, src, "var x float64\n", "var xInit bool\n", "rt.ConsoleLog(rt.TDZ(x, xInit, \"x\"))", "x = 1\n\t\txInit = true\n")
	stdout, stderr, code := run(t, source)
	if code != 1 || stdout != "" ||
		!strings.HasPrefix(stderr, "Uncaught ReferenceError: Cannot access 'x' before initialization\n    at ") ||
		!strings.HasSuffix(stderr, "main.wsl.ts:1\n") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}

	source = `function f(run: (g: () => number) => number): number {
    let sum = 0;
    for (let i = 0; i < 2; i++) {
        const read = (): number => v;
        sum += i === 5 ? run(read) : 0;
        const v = run((): number => i) + 1;
        sum += read();
    }
    return sum;
}
class A { static n = make(); }
function make(): number { return peek(); }
function peek(): number { try { return A.n; } catch (e) { return -1; } }
function later(): number { return A.n; }
console.log(f((g) => g()), later());
`
	src = generate(t, source)
	contains(t, src,
		"{\n\t\tvar v float64\n\t\tvar vInit bool\n\t\tread := func() float64 {\n\t\t\treturn rt.TDZ(v, vInit, \"v\")",
		"+ 1\n\t\tvInit = true\n",
		"A_n = make_()\n\t\tA_init = true", "rt.TDZ(A_n, A_init, \"A\")", "func later() float64 {\n\treturn A_n\n}")
	wantOutput(t, source, "3 -1\n")
}

// TestEarlyParameterProperty checks that the default value of a parameter
// property counts as reachable where its class is named, as this.cb needs no
// name of the parameter, and that one that calls itself by name is still
// supported.
func TestEarlyParameterProperty(t *testing.T) {
	source := `class A {
    constructor(public cb: () => number = () => x, readonly f: (n: number) => number = (n) => (n > 0 ? f(n - 1) + 1 : 0)) {}
}
try { console.log(new A().f(3)); console.log(new A().cb()); } catch (e) { console.log(e instanceof Error ? e.message : "?"); }
let x = 1;
console.log(new A().cb());
`
	contains(t, generate(t, source), "rt.TDZ(x, xInit, \"x\")")
	wantOutput(t, source, "3\nCannot access 'x' before initialization\n1\n")
}

// TestUnsetPatternDefault checks that an assignment in the default value of a
// pattern, which may not run, does not count as one that has assigned the
// variable, while each target of the pattern does.
func TestUnsetPatternDefault(t *testing.T) {
	src := generate(t, `let y: number;
let a: number;
let b: number;
function show(): void { console.log(y); }
function targets(): void { console.log(a, b); }
[a = (y = 5), [b]] = [1, [2]];
show();
targets();
`)
	contains(t, src, "var y rt.Opt[float64]\n", "var a float64\n", "var b float64\n")
}

// TestNoEarlyAccess checks that what no early function can reach has no flag
// and no check: a function created after the declaration, one that is only
// named after it, recursion through a variable or an object, a class used in
// functions, and a variable without an initializer that is assigned before
// the functions that read it can run.
func TestNoEarlyAccess(t *testing.T) {
	source := `function area(r: number): number { return PI * r * r; }
function twice(f: () => number): number { return f() * 2; }
console.log(twice(() => 4));
const PI = 3;
let total = 0;
const add = (n: number): void => { total += n; };
const fact = (n: number): number => (n <= 1 ? 1 : n * fact(n - 1));
const api = { even: (n: number): boolean => n === 0 || api.odd(n - 1), odd(n: number): boolean { return n !== 0 && api.even(n - 1); } };
function build(): Item { return new Item(limit); }
class Item { constructor(readonly n: number) {} }
const limit = 9;
let late: number;
function readLate(): number { return late; }
if (limit > 3) { late = 5; } else { late = 6; }
function counter(): () => number {
    let c: number;
    c = 0;
    return () => { c++; return c; };
}
add(2);
add(area(1));
console.log(total, fact(5), api.even(4), build().n, readLate(), counter()());
`
	src := generate(t, source)
	lacks(t, src, "TDZ", "Init", "_init", "rt.Opt")
	contains(t, src, "return float64(float64(PI*r) * r)", "var late float64\n", "return late\n")
	wantOutput(t, source, "8\n5 120 true 9 5 1\n")
}

// TestUnsetVariable checks a let without an initializer that a function may
// read before it is assigned (WSL-T-0027): it holds undefined, whatever its
// type says, which prints and converts as in JavaScript, and traps where it
// flows on as a value of its type.
func TestUnsetVariable(t *testing.T) {
	source := `let y: number;
let x: number | null;
function show(): void { console.log(y, x, y + 1); }
show();
y = 1;
x = null;
show();
`
	src := generate(t, source)
	contains(t, src, "var y rt.Opt[float64]\n", "var x rt.Nullish[float64]\n", "y = rt.Some[float64](1)")
	lacks(t, src, "TDZ")
	wantOutput(t, source, "undefined undefined NaN\n1 null 2\n")

	stdout, stderr, code := run(t, `let y: number;
function get(): number { return y; }
console.log("first");
console.log(get());
y = 1;
`)
	if code != 70 || stdout != "first\n" || !strings.HasPrefix(stderr, "weasel: runtime error: read of an absent value") || !strings.HasSuffix(stderr, "main.wsl.ts:2\n") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// TestNull checks the lowering of null: T | null as an rt.Opt or a nil
// reference, T | null | undefined as an rt.Nullish, the conversions between
// them, the tests against null and undefined, ?? and truthiness, and the
// marks that make the console print an empty rt.Opt or nil as null.
func TestNull(t *testing.T) {
	source := `function find(xs: number[], x: number): number | null {
    for (const v of xs) if (v === x) return v;
    return null;
}
function lookup(k: number): string | null | undefined {
    if (k === 0) return undefined;
    return k === 1 ? null : "v";
}
function rows(k: number): number[] | null {
    return k > 0 ? [k] : null;
}
const n = find([1, 2], 3);
const s = lookup(1);
const r = rows(0);
const both: number | null | undefined = n;
const cells: (number | null)[] = [1, null];
console.log(n, s, r, cells, cells[1], cells[2], both);
console.log(n === null, n === undefined, s === null, s === undefined, s == null, r == null);
console.log(n ?? 0, s ?? "d", n || 7, s ? 1 : 2, r ? 1 : 2);
const same = n === find([3], 3);
console.log(same);
`
	src := generate(t, source)
	contains(t, src,
		"func find(xs *rt.Array[float64], x float64) rt.Opt[float64] {",
		"return rt.None[float64]()",
		"func lookup(k float64) rt.Nullish[string] {",
		"return rt.NullishUndefined[string]()",
		"return rt.NullishNull[string]()",
		`return rt.NullishOf[string]("v")`,
		"return nil",
		"both := n.OrNull()",
		"cells := rt.NewArray[rt.Opt[float64]](rt.Some[float64](1), rt.None[float64]())",
		"rt.ConsoleLog(rt.WithNulls(n, 0), s, rt.WithNulls(r, 0), rt.WithNulls(cells, 1), rt.NullOptElem(cells.Get(1)), rt.NullOptElem(cells.Get(2)), rt.WithNulls(both.Opt(), 0))",
		"!n.IsSome()",
		"s.IsNull(), s.IsUndefined(), !s.IsPresent(), r == nil",
		"n.ValueOr(0)",
		`s.ValueOr("d")`,
		"r != nil",
		"same := n == find(rt.NewArray[float64](3), 3)",
	)
	wantOutput(t, source, "null null null [ 1, null ] null undefined null\ntrue false true false true true\n0 d 7 2 2\nfalse\n")
}

// TestParameters checks the lowering of optional and default parameters:
// the absent value for a left-out argument, and the shapes of the prologue
// that applies a default (ValueOr for a literal, Get and a test otherwise,
// in place for a reference, a test of the absent value for an rt.Nullish),
// with fresh names for the Go parameters.
func TestParameters(t *testing.T) {
	source := `let calls = 0;
function next(): number { calls++; return calls; }
function f(a: number, b = 2, c: number = a * b, d = next(), b_ = "x"): string {
    return a + " " + b + " " + c + " " + d + " " + b_;
}
function g(xs: number[] = [], cb?: (x: number) => void, n: number | null = 5): number {
    if (cb) cb(xs.length);
    return n ?? -1;
}
function unread(ok: boolean, x: number = next()): boolean { return ok; }
console.log(f(1), f(1, undefined, 3), f(2, 3, undefined, 4, "y"));
console.log(g(), g([1], (x) => console.log("cb", x), null), unread(true), calls);
`
	src := generate(t, source)
	contains(t, src,
		"func f(a float64, b_, c_, d_ rt.Opt[float64], b_2_ rt.Opt[string]) string {",
		"b := b_.ValueOr(2)",
		"c, ok := c_.Get()\n\tif !ok {\n\t\tc = float64(a * b)\n\t}",
		"d, ok := d_.Get()\n\tif !ok {\n\t\td = next()\n\t}",
		"b_2 := b_2_.ValueOr(\"x\")",
		"func g(xs *rt.Array[float64], cb func(float64), n_ rt.Nullish[float64]) float64 {",
		"if xs == nil {\n\t\txs = rt.NewArray[float64]()\n\t}",
		"var n rt.Opt[float64]\n\tif n_.IsUndefined() {\n\t\tn = rt.Some[float64](5)\n\t} else {\n\t\tn = n_.Opt()\n\t}",
		"func unread(ok bool, x_ rt.Opt[float64]) bool {\n\tx, ok_2 := x_.Get()",
		"_ = x",
		"f(1, rt.None[float64](), rt.None[float64](), rt.None[float64](), rt.None[string]())",
		"g(nil, nil, rt.NullishUndefined[float64]())",
	)
	wantOutput(t, source, "1 2 2 1 x 1 2 3 2 x 2 3 6 4 y\ncb 1\n5 -1 true 3\n")
}

// TestSpread checks rest parameters and spread elements: a new array of the
// remaining arguments, copies of spread arrays (converted where the element
// representations differ), and spreads into push and console.log.
func TestSpread(t *testing.T) {
	source := `function sum(...xs: number[]): number { let t = 0; for (const x of xs) t += x; return t; }
function opts(...xs: (number | undefined)[]): number { return xs.length; }
const a = [1, 2];
const b = [...a, 0, ...a];
const c = [...a];
c.push(...a, 3);
const nulls: (number | null)[] = [null];
console.log(sum(), sum(1), sum(...a), sum(0, ...a), opts(...a), b, c);
console.log(...a, "x", ...nulls);
`
	contains(t, generate(t, source),
		"sum(rt.NewArray[float64]())",
		"sum(rt.NewArray[float64](1))",
		"sum(rt.NewArray[float64](a.Spread()...))",
		"sum(rt.NewArray[float64](rt.Concat([]float64{0}, a.Spread())...))",
		"opts(rt.NewArray[rt.Opt[float64]](rt.SpreadMap(a, func(v float64) rt.Opt[float64] {",
		"b := rt.NewArray[float64](rt.Concat(a.Spread(), []float64{0}, a.Spread())...)",
		"c := rt.NewArray[float64](a.Spread()...)",
		"c.Push(rt.Concat(a.Spread(), []float64{3})...)",
		"rt.ConsoleLog(rt.Concat(rt.SpreadAny(a), []any{\"x\"}, rt.SpreadMap(nulls, func(v rt.Opt[float64]) any {\n\t\t\treturn rt.WithNulls(v, 0)\n\t\t}))...)",
	)
	wantOutput(t, source, "0 1 3 3 2 [ 1, 2, 0, 1, 2 ] [ 1, 2, 1, 2, 3 ]\n1 2 x null\n")
}

// TestArrayMethods checks the shapes of the array methods (arrays.go):
// callbacks written in place get the full callback signature, other
// functions an adapter, predicates that do not return a boolean
// rt.Predicate, a type predicate rt.ArrayFilterAs, and omitted index
// arguments their defaults.
func TestArrayMethods(t *testing.T) {
	source := `const xs = [3, 1, 2];
function isOdd(x: number): boolean { return x % 2 === 1; }
const maybe: (number | undefined)[] = [1, undefined];
const nulls: (string | null)[] = ["a", null];
const nums: number[] = maybe.filter((m) => m !== undefined);
console.log(xs.map((x) => x * 2), xs.filter(isOdd), xs.filter((x) => x - 1), nums);
console.log(xs.reduce((a, x, i) => a + x * i, 0), xs.indexOf(1), xs.lastIndexOf(1), xs.includes(2, 1));
console.log(xs.slice(1), xs.splice(0), xs.at(-1), xs.pop(), maybe.pop(), xs.join(), nulls.sort());
console.log(xs.sort((a, b) => a - b), xs.fill(0, 1));
`
	contains(t, generate(t, source),
		"rt.ArrayMap(xs, func(x, _ float64, _ *rt.Array[float64]) float64 {",
		"xs.Filter(func(p0 float64, _ float64, _ *rt.Array[float64]) bool {\n\t\t\treturn isOdd(p0)\n\t\t})",
		"xs.Filter(rt.Predicate(func(x, _ float64, _ *rt.Array[float64]) float64 {",
		"func(r float64) bool {\n\t\t\treturn r != 0 && r == r\n\t\t}",
		"rt.ArrayFilterAs(maybe, func(m rt.Opt[float64], _ float64, _ *rt.Array[rt.Opt[float64]]) bool {",
		"func(v rt.Opt[float64]) float64 {\n\t\t\treturn v.Value()\n\t\t})",
		"rt.ArrayReduce(xs, func(a, x, i float64, _ *rt.Array[float64]) float64 {",
		"rt.ArrayIndexOf(xs, 1, 0), rt.ArrayLastIndexOf(xs, 1, math.Inf(1)), rt.ArrayIncludes(xs, 2, 1)",
		"xs.Slice(1, math.Inf(1)), xs.Splice(0, math.Inf(1)), xs.At(-1), xs.Pop(), maybe.Pop().ValueOr(rt.None[float64]()), xs.Join(\",\"), rt.WithNulls(nulls.SortNulls(), 1)",
		"xs.SortFunc(func(a, b float64) float64 {",
		"xs.Fill(0, 1, math.Inf(1))",
	)
	wantOutput(t, source, "[ 6, 2, 4 ] [ 3, 1 ] [ 3, 2 ] [ 1 ]\n5 1 1 true\n[ 1, 2 ] [ 3, 1, 2 ] undefined undefined undefined  [ 'a', null ]\n[] []\n")
}

// TestStringMethods checks the lowering of the string methods, of for…of
// over a string and of string comparison (WSL-T-0024): Go's own comparison
// where an operand is a literal below U+D800, rt.CompareUTF16 elsewhere.
func TestStringMethods(t *testing.T) {
	source := `const s: string = " a,b ";
const t: string = "😀";
console.log(s.includes("a"), s.startsWith(" "), s.endsWith(t), s.repeat(2), s.replace("a", "$&$&"), s.replaceAll(",", ";"));
console.log(s.split(","), s.trim(), s.trimStart(), s.trimEnd());
for (const ch of t + "é") console.log(ch);
for (const _ of s) {}
console.log(s < t, s >= "b", "\uFF61" > t, t < "\uFF61");
`
	contains(t, generate(t, source),
		"\"strings\"",
		`rt.ConsoleLog(strings.Contains(s, "a"), strings.HasPrefix(s, " "), strings.HasSuffix(s, t), rt.StrRepeat(s, 2), rt.StrReplace(s, "a", "$&$&"), rt.StrReplaceAll(s, ",", ";"))`,
		`rt.ConsoleLog(rt.StrSplit(s, ","), rt.StrTrim(s), rt.StrTrimStart(s), rt.StrTrimEnd(s))`,
		"for ch := range rt.StrValues(t + \"é\") {",
		"for range rt.StrValues(s) {",
		`rt.ConsoleLog(rt.CompareUTF16(s, t) < 0, s >= "b", rt.CompareUTF16("｡", t) > 0, rt.CompareUTF16(t, "｡") < 0)`,
	)
	wantOutput(t, source, "true true false  a,b  a,b   aa,b   a;b \n[ ' a', 'b ' ] a,b a,b   a,b\n😀\né\ntrue false true true\n")
	stdout, stderr, code := run(t, "const e: string = \"\";\nconsole.log(\"ab\".split(e));\nconsole.log(\"a😀\".split(e));\n")
	if code != 70 || stdout != "[ 'a', 'b' ]\n" || !strings.HasPrefix(stderr, "weasel: runtime error: split with an empty separator would split the character U+1F600") ||
		!strings.HasSuffix(stderr, "main.wsl.ts:3\n") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestNumberLibrary(t *testing.T) {
	source := `const s: string = " 42 ";
let n = 2.5;
const b = n > 1;
const xs: number[] = [3, -0, 7];
let r: number | undefined;
console.log(String(n), String(s), String(b), n.toString(), b.toString(), Number(s), Number(b), Number(n), parseInt(s), parseInt(s, r), parseFloat(s));
console.log(n.toFixed(), n.toFixed(1), Number.isInteger(n), isNaN(n), NaN, Infinity, -Infinity);
console.log(Math.floor(n), Math.round(n), Math.pow(n, 2), Math.max(n, 1), Math.min(...xs), Math.hypot(1, ...xs, 2), Math.max());
console.log(Math.PI, Math.SQRT1_2, 2 * Math.PI, Number.MAX_VALUE * 2, Number.MAX_SAFE_INTEGER + 2, Number.NEGATIVE_INFINITY, Math.PI / 0);
`
	contains(t, generate(t, source),
		`rt.ConsoleLog(rt.NumberToString(n), rt.Val(s), rt.BoolToString(b), rt.NumberToString(n), rt.BoolToString(b), rt.StringToNumber(s), rt.BoolToNumber(b), rt.Num(n), rt.ParseInt(s, 0), rt.ParseInt(s, r.ValueOr(0)), rt.ParseFloat(s))`,
		`rt.ConsoleLog(rt.ToFixed(n, 0), rt.ToFixed(n, 1), rt.IsInteger(n), rt.IsNaN(n), math.NaN(), math.Inf(1), -math.Inf(1))`,
		`rt.ConsoleLog(math.Floor(n), rt.MathRound(n), rt.Pow(n, 2), rt.MathMax(n, 1), rt.MathMin(xs.Spread()...), rt.MathHypot(rt.Concat([]float64{1}, xs.Spread(), []float64{2})...), rt.MathMax())`,
		`rt.Num(math.Pi), rt.Num(math.Sqrt2/2), float64(2*rt.Num(math.Pi)), float64(rt.Num(math.MaxFloat64)*2), rt.Num(9007199254740991)+2, math.Inf(-1), rt.Num(math.Pi)/0)`,
	)
	wantOutput(t, source, "2.5  42  true 2.5 true 42 1 2.5 42 42 42\n3 2.5 false false NaN Infinity -Infinity\n2 3 6.25 2.5 -0 7.937253933193772 -Infinity\n"+
		"3.141592653589793 0.7071067811865476 6.283185307179586 Infinity 9007199254740992 -Infinity Infinity\n")
	stdout, stderr, code := run(t, "const n = 1.5;\nconsole.log(n.toFixed(100));\nconsole.log(n.toFixed(101));\n")
	if code != 1 || !strings.HasPrefix(stdout, "1.5000") || !strings.HasPrefix(stderr, "Uncaught RangeError: toFixed() digits argument must be between 0 and 100") ||
		!strings.HasSuffix(stderr, "main.wsl.ts:3\n") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// TestErrors checks the lowering of errors and throw (WSL-T-0015): new to
// rt.NewError and its siblings, message and name to fields, an error in a
// template literal to String, throw to rt.Throw; a case clause that ends in
// a throw does not fall through, and a function with a result whose end
// only throws ends with the panic Go requires. An uncaught exception ends
// the program with rt.Main's report and exit code 1.
func TestErrors(t *testing.T) {
	source := `function check(n: number): number {
    switch (n) {
        case 0:
            throw new RangeError("zero");
        case 1:
            n++;
        default:
            if (n > 9) {
                throw new TypeError();
            } else {
                throw new Error(` + "`n is ${n}`" + `);
            }
    }
}
let m: string | undefined;
const e: Error = new TypeError(m);
console.log(e.name, ` + "`[${e}]`" + `, e.message === "");
check(1);
`
	contains(t, generate(t, source),
		`rt.Throw(rt.NewRangeError("zero"))
	case 1:`,
		"n++\n\t\tfallthrough",
		"rt.Throw(rt.NewTypeError())",
		`rt.Throw(rt.NewError("n is " + rt.NumberToString(n)))`,
		"\tpanic(\"unreachable\")\n}",
		`e := rt.NewTypeError(m.ValueOr(""))`,
		`rt.ConsoleLog(e.Name, "["+e.String()+"]", e.Message == "")`,
	)
	stdout, stderr, code := run(t, source)
	if code != 1 || stdout != "TypeError [TypeError] true\n" || stderr != "Uncaught Error: n is 2\n    at main.wsl.ts:11\n" {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// TestNever checks the lowering of functions that never return (result
// type never, WSL-T-0015): no Go result; a call of one is a statement that
// does not complete, followed by panic("unreachable") where Go requires a
// terminating statement, and where a value is expected it delivers nothing.
// It also checks reduce without an initial value, which throws on an empty
// array.
func TestNever(t *testing.T) {
	source := `function fail(m: string): never {
    throw new Error(m);
}
const halt = () => {
    throw new RangeError("stop");
};
function pick(xs: (number | undefined)[], i: number): number {
    const x = xs[i] ?? fail("none");
    return x > 9 ? x : fail("small");
}
function each(n: number): number {
    switch (n) {
        case 1:
            halt();
        case 2:
            return 2;
    }
    return fail("other");
}
console.log(pick([10], 0), each(2), [3, 4].reduce((a, x) => a * x));
const empty: number[] = [];
console.log(empty.reduce((a, x) => a + x));
`
	contains(t, generate(t, source),
		"func fail(m string) {",
		"halt = func() {",
		"\t\tfail(\"none\")\n\t\tpanic(\"unreachable\")\n\t}()",
		"\tif x > 9 {\n\t\treturn x\n\t}\n\tfail(\"small\")\n\tpanic(\"unreachable\")\n}",
		"\tcase 1:\n\t\thalt()\n\tcase 2:",
		"\tfail(\"other\")\n\tpanic(\"unreachable\")\n}",
		"rt.NewArray[float64](3, 4).Reduce(func(a, x, _ float64, _ *rt.Array[float64]) float64 {",
	)
	stdout, stderr, code := run(t, source)
	if code != 1 || stdout != "10 2 12\n" || stderr != "Uncaught TypeError: Reduce of empty array with no initial value\n    at main.wsl.ts:22\n" {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// TestTry checks the lowering of try statements (WSL-T-0016): rt.Try with a
// function literal per block and nil for an absent one, func(any) for a
// catch without a binding or with one that is never read, instanceof, and
// the catch binding converted with rt.AsError where the checker has
// narrowed it (Rule 0) and rethrown as it is where not. A try statement
// whose try and catch blocks both throw does not complete: a case clause
// that ends with one does not fall through, and a function with a result
// that ends with one gets the panic Go requires.
func TestTry(t *testing.T) {
	source := `function parse(s: string): number {
    if (s === "") {
        throw new TypeError("empty");
    }
    return 1;
}
function classify(n: number): number {
    switch (n) {
        case 1:
            try {
                throw new Error("a");
            } catch {
                throw new RangeError("b");
            }
        case 2:
            return 2;
    }
    return 0;
}
function always(): number {
    try {
        throw new Error("always");
    } finally {
        console.log("finally of always");
    }
}
let n: number | undefined;
try {
    n = parse("");
} catch (e) {
    if (e instanceof TypeError) {
        console.log(e.name, e.message);
    } else {
        throw e;
    }
} finally {
    console.log("finally");
}
try {
    console.log(n ?? 0, classify(2));
} catch (unused) {
}
try {
    always();
} catch {
    console.log("caught always");
}
`
	src := generate(t, source)
	contains(t, src,
		"\trt.Try(func() {\n\t\t\tn = rt.Some[float64](parse(\"\"))\n\t\t}, func(e any) {\n\t\t\tif rt.InstanceOfTypeError(e) {",
		"rt.ConsoleLog(rt.AsError(e).Name, rt.AsError(e).Message)",
		"} else {\n\t\t\t\trt.Throw(e)\n\t\t\t}",
		"}, func() {\n\t\t\trt.ConsoleLog(\"finally\")\n\t\t})",
		"}, func(any) {\n\t\t}, nil)",
		"}, nil, func() {\n\t\trt.ConsoleLog(\"finally of always\")\n\t})\n\tpanic(\"unreachable\")\n}",
		"\t\t}, nil)\n\tcase 2:",
	)
	lacks(t, src, "fallthrough", "unused")
	wantOutput(t, source, "TypeError empty\nfinally\n0 2\nfinally of always\ncaught always\n")
}

// TestTrapInTry checks that a trap is not an exception: catch does not see
// it, finally still runs (innermost first), and the program then stops with
// the trap's report and exit code 70.
func TestTrapInTry(t *testing.T) {
	source := `const xs = [1, 2];
try {
    try {
        console.log("before");
        xs[5] = 1;
        console.log("not reached");
    } catch {
        console.log("inner catch");
    } finally {
        console.log("inner finally");
    }
} catch (e) {
    console.log("outer catch");
} finally {
    console.log("outer finally");
}
console.log("after");
`
	stdout, stderr, code := run(t, source)
	if code != 70 || stdout != "before\ninner finally\nouter finally\n" ||
		!strings.HasPrefix(stderr, "weasel: runtime error: array index 5 out of range for a write (length 2)\n    at ") ||
		!strings.HasSuffix(stderr, "main.wsl.ts:5\n") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// TestTryExits checks both lowerings of a try statement (WSL-T-0017): the
// simple rt.Try where no jump leaves the try or catch block, and rt.TryC
// with completion codes and the dispatch after it where one does: the
// returned value stored before finally runs, codes mapped through a nested
// try statement, an if chain whose last branch has no condition when the
// try statement cannot complete, and a single exit without a condition.
func TestTryExits(t *testing.T) {
	source := `function first(xs: number[], n: number): number {
    let x = 1;
    for (const v of xs) {
        try {
            try {
                if (v === n) {
                    return x;
                }
                if (v < 0) {
                    continue;
                }
            } finally {
                x = 2;
            }
        } catch {
            break;
        }
    }
    try {
        x = 3;
    } finally {
        console.log("simple");
    }
    return -x;
}
function every(xs: number[]): number {
    for (const v of xs) {
        try {
            if (v > 1) {
                return v;
            } else {
                continue;
            }
        } finally {
            console.log("every", v);
        }
    }
    return 0;
}
function once(): number {
    let y = 1;
    try {
        return y;
    } finally {
        y = 2;
    }
}
console.log(first([0, 5, 6], 5), first([-1], 5), every([1, 2]), once());
`
	src := generate(t, source)
	contains(t, src,
		// The simple form is unchanged.
		"\trt.Try(func() {\n\t\tx = 3\n\t}, nil, func() {\n\t\trt.ConsoleLog(\"simple\")\n\t})",
		// The completion form: the result variable before the outermost
		// try statement, codes mapped through the nested one.
		"\t\tvar result float64\n\t\tif exit := rt.TryC(func() rt.Completion {\n\t\t\tif exit := rt.TryC(func() rt.Completion {\n\t\t\t\tif v == n {\n\t\t\t\t\tresult = x\n\t\t\t\t\treturn 1\n\t\t\t\t}",
		"\t\t\t\treturn rt.Normal\n\t\t\t}, nil, func() {\n\t\t\t\tx = 2\n\t\t\t}); exit == 1 {\n\t\t\t\treturn 1\n\t\t\t} else if exit == 2 {\n\t\t\t\treturn 2\n\t\t\t}\n\t\t\treturn rt.Normal\n\t\t}, func(any) rt.Completion {\n\t\t\treturn 3\n\t\t}, nil); exit == 1 {\n\t\t\treturn result\n\t\t} else if exit == 2 {\n\t\t\tcontinue\n\t\t} else if exit == 3 {\n\t\t\tbreak\n\t\t}",
		// Every path exits: no condition on the last branch.
		"}); exit == 1 {\n\t\t\treturn result\n\t\t} else {\n\t\t\tcontinue\n\t\t}",
		// A single exit, which always happens.
		"\tvar result float64\n\trt.TryC(func() rt.Completion {\n\t\tresult = y\n\t\treturn 1\n\t}, nil, func() {\n\t\ty = 2\n\t})\n\treturn result\n}",
	)
	lacks(t, src, "switch", "panic(")
	wantOutput(t, source, "simple\nevery 1\nevery 2\n2 -3 2 1\n")
}

// TestObjects checks the lowering of data shapes (WSL-T-0031): one struct
// per structure, named after the first declaration that names it, declared
// once; a literal written out of the struct's field order keeps its own
// order (Go evaluates keyed elements as written); a contextual type with an
// optional property left out; property reads with Rule 0; compound
// assignments and ++ on fields; a field read pinned before a call that may
// write it; and a shape struct named like a local variable does not clash.
func TestObjects(t *testing.T) {
	source := `const anon = { y: 0, x: 0 };
interface Point { x: number; y: number }
type P = { x: number; y: number };
interface Tagged { label: string; at: { x: number; y: number }; note?: string }
function seq(s: string): number {
    console.log(s);
    return 1;
}
function f(): number {
    const Point = 1;
    const p: P = { y: seq("y"), x: seq("x") };
    return p.x + Point;
}
const t: Tagged = { at: anon, label: "a" };
t.at.x += 2;
t.at.y++;
let n = 0;
function bump(): number {
    t.at.x = 10;
    return 1;
}
n = t.at.x + bump();
if (t.note === undefined) {
    t.note = "set";
}
console.log(f(), t.at === anon, anon.x, anon.y, n, t.note);
`
	src := generate(t, source)
	contains(t, src,
		"type Point struct {\n\tx float64\n\ty float64\n}",
		"type Tagged struct {\n\tlabel string\n\tat    *Point\n\tnote  rt.Opt[string]\n}",
		"anon := &Point{y: 0.0, x: 0.0}",
		"p := &Point{y: seq(\"y\"), x: seq(\"x\")}",
		"t = &Tagged{at: anon, label: \"a\"}",
		"t.at.x += 2",
		"t.at.y++",
		"n = rt.Num(t.at.x) + bump()",
		"if !t.note.IsSome() {\n\t\t\tt.note = rt.Some[string](\"set\")",
	)
	lacks(t, src, "type P ", "Obj_", "type Point_2")
	wantOutput(t, source, "y\nx\n2 true 10 1 3 set\n")
}

// TestObjectOrder checks the property order analysis (WSL-I-0005 decision
// B): a printed struct whose literals all write one order, and none of
// whose optional properties is assigned later, stores no order (the common
// case adds nothing to the struct), even where that order is not the
// declaration's; literals in two orders, or an optional property assigned
// later, give each object its own order; a struct that is never printed gets
// no methods; and printing goes through the generated rt.Object methods.
func TestObjectOrder(t *testing.T) {
	source := `interface Point { x: number; y: number }
interface Flipped { a: number; b: string }
interface Mixed { m: number; n: number }
interface Later { k: number; opt?: string }
interface Hidden { h: number; g: number }
const p: Point = { x: 1, y: 2 };
const f: Flipped = { b: "b", a: 1 };
const f2: Flipped = { b: "c", a: 2 };
const m1: Mixed = { m: 1, n: 2 };
const m2: Mixed = { n: 3, m: 4 };
const l: Later = { k: 1 };
l.opt = "late";
const h: Hidden = { g: 1, h: 2 };
console.log(p, f, f2, m1, m2, l, h.g);
`
	src := generate(t, source)
	contains(t, src,
		// One order, the declaration's: nothing in the struct, nor in the table.
		"type Point struct {\n\tx float64\n\ty float64\n}",
		"var Point_js = rt.ObjectType{Props: []rt.Prop{{Name: \"x\"}, {Name: \"y\"}}}",
		"p := &Point{x: 1.0, y: 2.0}",
		// One order, not the declaration's: the table holds it.
		"type Flipped struct {\n\ta float64\n\tb string\n}",
		"var Flipped_js = rt.ObjectType{Props: []rt.Prop{{Name: \"a\"}, {Name: \"b\"}}, Order: \"\\x01\\x00\"}",
		// Two orders: each object carries its own.
		"type Mixed struct {\n\tm       float64\n\tn       float64\n\tjsOrder rt.Order\n}",
		"m1 := &Mixed{m: 1.0, n: 2.0, jsOrder: \"\\x00\\x01\"}",
		"m2 := &Mixed{n: 3.0, m: 4.0, jsOrder: \"\\x01\\x00\"}",
		"Ordered: true}",
		"func (o *Mixed) JSOrder() rt.Order {\n\treturn o.jsOrder\n}",
		// An optional property assigned later.
		"l := &Later{k: 1.0, jsOrder: \"\\x00\"}",
		"l.opt = rt.Some[string](\"late\")\n\t\tl.jsOrder.Add(1)",
		"{Name: \"opt\", Optional: true}",
		"func (o *Point) JSObject() *rt.ObjectType {\n\tif o == nil {\n\t\treturn nil\n\t}\n\treturn &Point_js\n}",
		"func (o *Point) JSProp(i int) any {\n\tswitch i {\n\tcase 0:\n\t\treturn o.x\n\tcase 1:\n\t\treturn o.y\n\t}\n\treturn nil\n}",
	)
	lacks(t, src, "func (o *Point) JSOrder", "func (o *Flipped) JSOrder", "Hidden_js", "func (o *Hidden)")
	wantOutput(t, source, "{ x: 1, y: 2 } { b: 'b', a: 1 } { b: 'c', a: 2 } { m: 1, n: 2 } { n: 3, m: 4 } { k: 1, opt: 'late' } 1\n")
}

func TestDestructuring(t *testing.T) {
	source := `interface P { a: number; b?: number; c: string }
const p: P = { a: 1, c: "c" };
const { c: renamed } = p;
const { a, b = 2, ...rest } = p;
const xs: number[] = [1, 2, 3];
const [x0, , x2 = 9, ...tail] = xs;
function grow(): number { xs.push(4); return 0; }
const [y0 = grow(), y1] = xs;
let m = 1;
let n = 2;
[m, n] = [n, m];
function f({ a, c }: P): string { return c + a; }
console.log(a, b, renamed, rest, x0, x2, tail, y0, y1, m, n, f(p));
`
	src := generate(t, source)
	contains(t, src,
		"a := p.a",
		"b := p.b.ValueOr(2)",
		"renamed := p.c",
		"o := &Obj_c{}",
		"x0 := xs.Get(0)",
		"x2 := xs.Get(2).ValueOr(9)",
		"tail := xs.Rest(3)",
		// A default that may change the array: an iterator.
		"it := xs.Iter()",
		"if v, ok := it.Next().Get(); ok {",
		"y1 := it.Next()",
		// A swap: the elements first, then the stores.
		"v := n\n\t\t\tv_2 := m\n\t\t\tm = v\n\t\t\tn = v_2",
		"func f(arg *P) string {\n\ta := arg.a\n\tc := arg.c",
	)
	wantOutput(t, source, "1 2 c { c: 'c' } 1 3 [] 1 2 2 1 c1\n")
}

func TestObjectSpread(t *testing.T) {
	source := `interface P { x: number; y: number; p?: number }
const a: P = { x: 1, y: 2 };
function maybe(): P | undefined { return undefined; }
const b: P = { ...a, x: 3 };
const c = { z: 0, ...maybe() };
console.log(b, c);
`
	src := generate(t, source)
	contains(t, src,
		"o := &P{}\n\t\t\to.y = a.y\n\t\t\tif a.p.IsSome() {\n\t\t\t\to.p = a.p\n\t\t\t}\n\t\t\to.x = 3",
		"s := maybe()\n\t\t\tif s != nil {",
	)
	lacks(t, src, "o.x = a.x", "jsOrder")
	wantOutput(t, source, "{ x: 3, y: 2 } { z: 0 }\n")
}

func TestOptionalChaining(t *testing.T) {
	source := `interface In { c: number }
interface P { b: In; o?: In; f?: (x: number) => number }
function mk(k: number): P | undefined { return k > 0 ? { b: { c: k } } : undefined; }
const a = mk(1);
const v = a?.o?.c;
let cb: ((s: string) => void) | undefined;
cb?.("x");
console.log(v, a?.b.c, a?.f?.(1));
`
	src := generate(t, source)
	contains(t, src,
		"var v rt.Opt[float64]\n\t\tif a != nil {\n\t\t\tif v_2 := a.o; v_2 != nil {\n\t\t\t\tv = rt.Some[float64](v_2.c)",
		"if cb != nil {\n\t\t\tcb(\"x\")\n\t\t}",
		"func() rt.Opt[float64] {\n\t\t\tif a != nil {\n\t\t\t\treturn rt.Some[float64](a.b.c)\n\t\t\t}\n\t\t\treturn rt.None[float64]()\n\t\t}()",
	)
	wantOutput(t, source, "undefined 1 undefined\n")
}

// TestClasses checks the lowering of a class (WSL-T-0034): the struct with
// the parameter properties first, the constructor that runs the field
// initializers, then the default values, then the parameter properties,
// then the body; methods and accessors on *C with the receiver this;
// accessors called with the object evaluated once; static fields assigned
// where the class is declared; and the initialization flag of a class that
// a function uses before its declaration could run.
func TestClasses(t *testing.T) {
	source := `function use(): number {
    return new Temp(1).doubled() + Temp.made;
}
function seq(s: string, v: number): number {
    console.log(s);
    return v;
}
class Temp {
    static made = seq("static", 0);
    #reads = 0;
    degrees = seq("field", 0);
    constructor(public base: number, readonly scale = seq("default", 2)) {
        Temp.made++;
        this.degrees = base * scale;
    }
    get value(): number {
        this.#reads++;
        return this.degrees;
    }
    set value(v: number) {
        this.degrees = v;
    }
    doubled(): number {
        return this.value * 2;
    }
}
const t = new Temp(3);
t.value += 1;
console.log(t, use(), t.value);
`
	src := generate(t, source)
	contains(t, src,
		"type Temp struct {\n\tbase    float64\n\tscale   float64\n\treads   float64\n\tdegrees float64\n}",
		"var Temp_made float64",
		"func NewTemp(base float64, scale_ rt.Opt[float64]) (this *Temp) {\n\tthis = &Temp{}\n\tthis.reads = 0.0\n\tthis.degrees = seq(\"field\", 0)\n\tscale, ok := scale_.Get()",
		"\tthis.base = base\n\tthis.scale = scale\n\tTemp_made++\n",
		"func (this *Temp) get_value() float64 {",
		"func (this *Temp) set_value(v float64) {",
		"return float64(this.get_value() * 2)",
		"return NewTemp(1, rt.None[float64]()).doubled() + Temp_made",
		"Temp_made = seq(\"static\", 0)\n",
		"cur := t.get_value()",
		"t.set_value(v)",
		"var Temp_js = rt.ObjectType{Name: \"Temp\", Props: []rt.Prop{{Name: \"base\"}, {Name: \"scale\"}, {Name: \"#reads\", Hidden: true}, {Name: \"degrees\"}}, Accessors: []rt.Accessor{{Name: \"value\", Get: true, Set: true}}}",
	)
	wantOutput(t, source, "static\nfield\ndefault\nfield\ndefault\nTemp { base: 3, scale: 2, degrees: 7 } 6 7\n")
}

// TestClassHierarchy checks the lowering of inheritance (WSL-T-0035): the
// embedded base, self at the root, the interfaces of the members that
// dispatch (a member introduced below the root through its own interface),
// direct calls of members that no subclass overrides and of super's, the
// init function and super(…), downcasts, and printing through JSSelf.
func TestClassHierarchy(t *testing.T) {
	source := `class Base {
    constructor(public n: number) {}
    run(): number { return this.step() + this.fixed(); }
    step(): number { return 1; }
    fixed(): number { return this.n; }
}
class Mid extends Base {
    extra = 2;
    override step(): number { return 10 + super.step(); }
    hook(): number { return 0; }
}
class Leaf extends Mid {
    override hook(): number { return this.extra; }
}
const xs: Base[] = [new Leaf(5), new Mid(1)];
for (const x of xs) {
    console.log(x.run(), x instanceof Mid ? x.hook() : -1);
}
console.log(xs);
`
	src := generate(t, source)
	contains(t, src,
		"type Base struct {\n\tself IBase\n\tn    float64\n}",
		"type IBase interface {\n\trt.Object\n\tstep() float64\n}",
		"type Mid struct {\n\tBase\n\textra float64\n}",
		"type IMid interface {\n\thook() float64\n}",
		"type Leaf struct {\n\tMid\n}",
		"func initBase(this *Base, n float64) {",
		"func initMid(this *Mid, n float64) {\n\tinitBase(&this.Base, n)\n\tthis.extra = 2.0\n}",
		"func NewMid(n float64) (this *Mid) {\n\tthis = &Mid{}\n\tthis.self = this\n\tinitMid(this, n)\n\treturn\n}",
		"func NewLeaf(n float64) (this *Leaf) {\n\tthis = &Leaf{}\n\tthis.self = this\n\tinitMid(&this.Mid, n)\n\treturn\n}",
		"return this.self.step() + this.fixed()",
		"return 10 + this.Base.step()",
		"asMid(x.self).self.(IMid).hook()",
		"func (o *Base) JSSelf() rt.Object {",
		"func (o *Mid) JSSelf() rt.Object {",
		"func (o *Leaf) JSSelf() rt.Object {",
		"&NewLeaf(5).Base",
	)
	lacks(t, src, "func asBase(", "func initLeaf(")
	wantOutput(t, source, "16 2\n12 0\n[ Leaf { n: 5, extra: 2 }, Mid { n: 1, extra: 2 } ]\n")
}

// TestErrorSubclassUnprintableFields pins weasel's uncaught report of an
// object of a subclass of Error whose fields cannot be printed (WSL-T-0036,
// a known difference from Node.js listed in README.md): a field holding a
// function or an error. Node.js lists the error's own properties after
// its stack, a function as [Function: f] and an error with its JavaScript
// stack trace; weasel reports the header and the position only, without
// the property block, and exits with code 1 as Node.js does. A class
// whose fields can all be printed gets the block (the contrast).
func TestErrorSubclassUnprintableFields(t *testing.T) {
	for _, tt := range []struct {
		name, class, stderr string
	}{
		{"function field", `class E extends Error {
    code = 1;
    f = (n: number): number => n * 2;
}`, "Uncaught E [Error]: boom\n    at main.wsl.ts:5\n"},
		{"error field", `class E extends Error {
    constructor(message: string, public inner: Error) {
        super(message);
        this.name = "Wrapped";
    }
}`, "Uncaught Wrapped: boom\n    at main.wsl.ts:7\n"},
		{"printable fields", `class E extends Error {
    code = 1;
    tags = ["a"];
}`, "Uncaught E [Error]: boom\n    at main.wsl.ts:5 {\n  code: 1,\n  tags: [ 'a' ]\n}\n"},
		{"map field with a null in the arrays of its keys and undefined in those of its values", `class E extends Error {
    code = 1;
    m = new Map<(string | null)[], (string | undefined)[]>();
}`, "Uncaught E [Error]: boom\n    at main.wsl.ts:5\n"},
		{"map and set fields", `class E extends Error {
    m = new Map<string, number | null>([["a", null]]);
    s = new Set([1]);
}`, "Uncaught E [Error]: boom\n    at main.wsl.ts:5 {\n  m: Map(1) { 'a' => null },\n  s: Set(1) { 1 }\n}\n"},
	} {
		args := `"boom"`
		if strings.Contains(tt.class, "inner") {
			args = `"boom", new TypeError("inner")`
		}
		source := tt.class + "\nthrow new E(" + args + ");\n"
		stdout, stderr, code := run(t, source)
		if code != 1 || stdout != "" || stderr != tt.stderr {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want exit 1, stderr %q", tt.name, code, stdout, stderr, tt.stderr)
		}
	}
}

// TestTuples checks the Go of tuples (WSL-T-0045): literals built as the
// struct the context expects, in written order, element accesses as fields,
// the base of a compound assignment evaluated once, a literal in the header
// of a for loop, and destructuring that allocates nothing.
func TestTuples(t *testing.T) {
	source := `type Entry = [string, number];
function f(s: string): string {
    console.log(s);
    return s;
}
function make(): Entry { return [f("make"), 1]; }
function first([a]: readonly [name: string, n: number]): string { return a; }
const e: Entry = make();
e[1] += 2;
make()[1] += 2;
const [key, n] = e;
console.log(first(["x", 1]), key, n, e.length, make().length);
for (let i = 0, p: [number, number] = [0, 1]; i < 2; i++) {
    p = [p[1], p[0] + p[1]];
    console.log(p);
}
`
	src := generate(t, source)
	contains(t, src,
		"type Entry struct {\n\tV0 string\n\tV1 float64\n}",
		"return &Entry{V0: f(\"make\"), V1: 1.0}",
		"first(&Entry{V0: \"x\", V1: 1.0})",
		"e.V1 += 2",
		"p := 0.0, (&Tuple_number_number{V0: 0.0, V1: 1.0})",
	)
	lacks(t, src, "Tuple_string_number", "rt.NewArray")
	wantOutput(t, source, "make\nmake\nmake\nx make 3 2 2\n[ 1, 1 ]\n[ 1, 2 ]\n")
}

// TestCollections checks the Go of maps and sets (WSL-T-0046): a loop with a
// [k, v] pattern and new Map([[k, v]]) build no tuple, an unused loop
// variable is left out, the whole entry is one, and a new map or set has the
// types its context expects.
func TestCollections(t *testing.T) {
	source := `const m = new Map([["a", 1], ["b", 2]]);
for (const [k, v] of m) console.log(k, v);
for (const [, v] of m) console.log(v);
for (const [k] of m) console.log(k);
for (const [] of m) console.log("none");
m.forEach((v) => { console.log(v); });
`
	src := generate(t, source)
	contains(t, src,
		`m := rt.MapOf[string, float64](rt.Entry[string, float64]{Key: "a", Value: 1}, rt.Entry[string, float64]{Key: "b", Value: 2})`,
		"for k, v := range m.Entries() {",
		"for _, v := range m.Entries() {",
		"for k := range m.Entries() {",
		"for range m.Entries() {",
		"m.ForEach(func(v float64, _ string, _ *rt.Map[string, float64]) {",
	)
	lacks(t, src, "Tuple_")

	src = generate(t, `const s: Set<string | number> = new Set(["a"]);
const m: Map<string, Set<string | number>> = new Map([["a", new Set([1])]]);
for (const e of m) console.log(e, s);
`)
	contains(t, src, "rt.NewSet[any]("+`any("a")`+")", "rt.NewSet[any](any(1.0))", "e := &Tuple_string_Set_2{V0: k, V1: v}")
}

// TestDictPrototype pins the two listed differences of dictionaries
// (WSL-T-0048, README.md "Known differences from Node.js"): the read of a
// name that every JavaScript object inherits, which is undefined here, and
// the assignment of an object, null or undefined to '__proto__', a TypeError
// here. The keys are known only when the program runs: constant ones are
// rejected.
func TestDictPrototype(t *testing.T) {
	const names = `const names = ["toString", "__proto__"];
const inherited = names[0] ?? "";
const proto = names[1] ?? "";
`
	for _, tt := range []struct {
		name, source, stdout, stderr string
	}{
		{"reads", `const n: Record<string, number> = {};
console.log(n[inherited], typeof n[inherited], n[inherited] ?? 1, n[proto], inherited in n);
n[inherited] = 2;
console.log(n[inherited], n);
`, "undefined undefined 1 undefined true\n2 { toString: 2 }\n", ""},
		{"primitives assigned to __proto__", `const n: Record<string, number | string | undefined> = {};
n[proto] = 1;
n[proto] = undefined;
console.log(n);
`, "{}\n", ""},
		{"undefined assigned to __proto__", `const n: Record<string, number | undefined> = {};
n[proto] = 1;
n[proto] = undefined;
`, "", "Uncaught TypeError: Cannot set the prototype of a dictionary (the key is '__proto__')\n    at main.wsl.ts:6\n"},
		{"an object assigned to __proto__", `const o: Record<string, { a: number }> = {};
try {
    o[proto] = { a: 1 };
} catch (e) {
    if (e instanceof TypeError) console.log(e.message, o);
}
o[proto] = { a: 1 };
`, "Cannot set the prototype of a dictionary (the key is '__proto__') {}\n",
			"Uncaught TypeError: Cannot set the prototype of a dictionary (the key is '__proto__')\n    at main.wsl.ts:10\n"},
		{"null assigned to __proto__", `const o: Record<string, string | null> = {};
o[proto] = "ignored";
o[proto] = null;
`, "", "Uncaught TypeError: Cannot set the prototype of a dictionary (the key is '__proto__')\n    at main.wsl.ts:6\n"},
	} {
		wantCode := 0
		if tt.stderr != "" {
			wantCode = 1
		}
		stdout, stderr, code := run(t, names+tt.source)
		if code != wantCode || stdout != tt.stdout || stderr != tt.stderr {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want exit %d, stdout %q, stderr %q", tt.name, code, stdout, stderr, wantCode, tt.stdout, tt.stderr)
		}
	}
}

// TestStaleNarrowing covers the reads of a reference that a call or an alias
// may have changed since the checker narrowed it (WSL-T-0026): exact where
// the use can take any value, and a listed difference, pinned here, where a
// property or an element flows into the narrower type and has lost it: exit 70
// where Node.js goes on.
func TestStaleNarrowing(t *testing.T) {
	wantOutput(t, `let k: number | undefined = 1;
function clearK(): void { k = undefined; }
clearK();
console.log(k + 1);
`, "NaN\n")

	const decls = `interface P { n: number }
type U = { kind: "a"; x: number } | { kind: "b"; y: string; x: number };
class A { x = 1; }
class B extends A { z = 2; }
class E1 extends Error { code = 7; }
class Acc { get v(): number | undefined { return undefined; } set v(x: number | undefined) { } }
interface HasV { v: number | undefined; m(): void }
class Impl implements HasV { get v(): number | undefined { return undefined; } set v(x: number | undefined) { } m(): void { } }
interface O { v: number | undefined; w: string | null; p: P | undefined; pn: P | null | undefined; u: U; mix: string | number; ab: A; e: Error; t: [number | undefined, P | null]; ps: P[]; d: Record<string, P>; k: "a" | "b" | "c" }
const o: O = { v: 1, w: "w", p: { n: 1 }, pn: { n: 3 }, u: { kind: "a", x: 5 }, mix: "s", ab: new B(), e: new E1("e"), t: [1, { n: 1 }], ps: [{ n: 1 }], d: { a: { n: 1 } }, k: "a" };
function wipe(): void { o.v = undefined; o.w = null; o.p = undefined; o.pn = null; o.u = { kind: "b", y: "z", x: 6 }; o.mix = 5; o.ab = new A(); o.e = new Error("x"); o.t[0] = undefined; o.t[1] = null; o.ps.pop(); delete o.d["a"]; o.k = "c"; }
function take(p: P): void { console.log("got"); }
function pick(): number { if (o.k === "c") { return 0; } wipe(); switch (o.k) { case "a": return 1; case "b": return 2; } }
`
	const (
		absent      = "read of an absent value"
		lost        = "a value narrowed by its type does not have that type"
		unreachable = "reached code that the type checker proves unreachable (a value of type never)"
	)
	for _, tt := range []struct{ name, source, stdout, trap string }{
		{"a primitive", `if (o.v !== undefined) { wipe(); console.log(o.v + 1); const y: number = o.v; console.log(y); }`, "NaN\n", absent + " (null or undefined)"},
		{"null", `if (o.w !== null) { wipe(); const y: string = o.w; console.log(y); }`, "", absent + " (null or undefined)"},
		{"a reference", `if (o.p) { wipe(); const y: P = o.p; console.log("not reached", y); }`, "", absent},
		{"an argument", `if (o.p) { wipe(); take(o.p); }`, "", absent},
		{"one absent value for another", `if (o.pn) { wipe(); const y: P | undefined = o.pn; console.log(y); }`, "", absent},
		{"a tuple element", `if (o.t[1]) { wipe(); const y: P[] = [o.t[1]]; console.log(y); }`, "", absent},
		{"an array element", `if (o.ps[0]) { wipe(); take(o.ps[0]); }`, "", absent},
		{"a dictionary entry", `if (o.d["a"]) { wipe(); take(o.d["a"]); }`, "", absent},
		{"a mixed union", `if (typeof o.mix === "string") { wipe(); console.log(o.mix, typeof o.mix); const y: string = o.mix; console.log(y); }`, "5 number\n", lost},
		{"a subclass", `if (o.ab instanceof B) { wipe(); console.log(o.ab.z); }`, "", lost},
		{"an error class", `if (o.e instanceof E1) { wipe(); console.log(o.e.code); }`, "", lost},
		{"a union member", `if (o.u.kind === "a") { wipe(); console.log(o.u.kind, o.u.x); const y: { kind: "a"; x: number } = o.u; console.log(y); }`, "b 6\n", lost},
		{"assigning through a union", `if (o.u.kind === "a") { wipe(); o.u.x = 1; }`, "", lost},
		{"an accessor", `const c = new Acc(); c.v = 5; console.log(c.v); const y: number = c.v; console.log(y);`, "undefined\n", absent + " (null or undefined)"},
		{"an interface's accessor", `const c: HasV = new Impl(); c.v = 5; console.log(c.v); const y: number = c.v; console.log(y);`, "undefined\n", absent + " (null or undefined)"},
		{"a reference narrowed to never", `function fail(x: never): never { throw new Error("no"); }
switch (o.u.kind) { case "a": wipe(); console.log(o.u.kind); if (o.u.kind !== "a") { fail(o.u); } break; case "b": break; default: fail(o.u); }`, "b\n", unreachable},
		{"a switch without a case", `console.log(pick());`, "", unreachable},
		{"a literal passed on", `function f(x: "a" | "b"): number { switch (x) { case "a": return 1; case "b": return 2; } }
if (o.k !== "c") { wipe(); console.log(f(o.k)); }`, "", unreachable},
	} {
		stdout, stderr, code := run(t, decls+tt.source+"\n")
		if want := "weasel: runtime error: " + tt.trap + "\n    at main.wsl.ts:"; code != 70 || stdout != tt.stdout || !strings.HasPrefix(stderr, want) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want exit 70, stdout %q, stderr %q", tt.name, code, stdout, stderr, tt.stdout, want)
		}
	}
}

// TestStaleDiagnostic covers the diagnostic for a stale variable, once for
// each use.
func TestStaleDiagnostic(t *testing.T) {
	_, diags, _ := lowerSource(t, `let k: number | undefined = 1;
function clearK(): void { k = undefined; }
function f(): number { k = 1; clearK(); return k; }
console.log(f());
`)
	if len(diags) != 1 {
		t.Fatalf("diagnostics: %v; want one", diags)
	}
	got := diags[0].String()
	for _, want := range []string{"(3,48)", "WSL2010", "'k' is used here as 'number'", "'number | undefined'", "const kNow = k;", "test 'k' again"} {
		if !strings.Contains(got, want) {
			t.Errorf("diagnostic %q lacks %q", got, want)
		}
	}
}
