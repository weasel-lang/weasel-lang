package subset_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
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

// validate writes a project with main.wsl.ts (source) into a temporary
// directory, loads it, fails the test on any load diagnostic (every snippet
// must be valid TypeScript), and returns the validator's diagnostics.
func validate(t *testing.T, source string) []diag.Diagnostic {
	t.Helper()
	dir := t.TempDir()
	for name, content := range map[string]string{"tsconfig.json": tsconfig, "main.wsl.ts": source} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p, ds := tsc.Load(context.Background(), dir)
	if p == nil || len(ds) != 0 {
		t.Fatalf("loading the snippet:\n%s\nsource:\n%s", diag.FormatAll(ds), source)
	}
	defer p.Close()
	return subset.Validate(p)
}

// short renders diagnostics as "line:col CODE", one per element.
func short(ds []diag.Diagnostic) []string {
	out := make([]string, len(ds))
	for i, d := range ds {
		out[i] = fmt.Sprintf("%d:%d %s", d.Line, d.Col, d.Code)
	}
	return out
}

// allowed is a program that uses every construct of the slice. It must
// validate without a diagnostic.
const allowed = `export function sum(xs: number[]): number {
    let total = 0;
    for (const x of xs) {
        total += x;
    }
    return total;
}
export const answer = 42;
function outer(n: number): () => number {
    let count = n;
    function inner(): number { count++; return count; }
    const add = (a: number, b: number) => a + b;
    const block = (a: number): number => { return add(a, 1); };
    return () => block(inner());
}
const xs: number[] = [1, 2, 3];
const ys: readonly number[] = xs;
const zs: Array<string> = ["a"];
const empty: string[] = [];
const nested: number[][] = [[1], []];
xs.push(4, 5);
xs[0] = 7;
const first = xs[0];
if (first !== undefined) { console.log(first + 1); }
let s = "abc" + 1 + true;
s += "x";
s += 2;
console.log(s, xs.length, ys.length, zs[0], empty.length, nested.length);
const t = ` + "`n=${xs.length} s=${s} b=${true}`" + `;
console.log(t, ` + "`plain`" + `);
let i = 0;
while (i < 10) {
    i++;
    if (i % 2 === 0) { continue; } else if (i > 7) { break; }
}
for (let j = 0; j < 3; j = j + 1) { --i; i--; ++i; }
for (;;) { break; }
const b: boolean = !(i >= 3) && (i <= 4 || i > 5);
console.error(-i, +i, ~i, 2 ** 3, 7 / 2, 7 * 2, 7 - 2, 7 % 2, b);
const lit: 1 | 2 = 1;
const neg: -1 = -1;
const dir: "up" | "down" = "up";
const u: number | undefined = undefined;
console.log(u === undefined, lit == 1, neg != -1, s == "b", b != false, dir);
const f: (x: number) => void = (x) => { console.log(x); };
const g: ((x: number) => number)[] = [(x) => x * 2];
f(1);
outer(1)();
const c = 5 as const;
let v: string | undefined;
v = "q";
console.log(v, c, g.length);
const n2 = (1 + 2) * 3;
i *= 2; i /= 2; i %= 3; i -= 1; i **= 2;
console.log(n2, i, 0x1f, 1e3, true, false, sum([1, 2]));
function noResult(): void { return; }
noResult();
function voidInferred() { console.log("x"); }
voidInferred();
function each(values: number[], fn: (x: number) => void): void {
    for (const x of values) { fn(x); }
}
each(xs, (x) => console.log(x));
let late: number;
late = 1;
console.log(late, undefined);
console.log();
"use strict";
`

func TestAllowed(t *testing.T) {
	t.Parallel()
	if ds := validate(t, allowed); len(ds) != 0 {
		t.Errorf("the allowed program has diagnostics:\n%s", diag.FormatAll(ds))
	}
}

// TestSum checks the example of WSL-A-0002, which the walking skeleton
// compiles end to end.
func TestSum(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile(filepath.Join("..", "tsc", "testdata", "sum", "main.wsl.ts"))
	if err != nil {
		t.Fatal(err)
	}
	if ds := validate(t, string(src)); len(ds) != 0 {
		t.Errorf("sum has diagnostics:\n%s", diag.FormatAll(ds))
	}
}

var rejectCases = []struct {
	name string
	src  string
	want []string // "line:col CODE", sorted by position
	msg  string   // a substring of the first diagnostic's message, if not ""
}{
	// Deny rules.
	{"any written", "let a: any = 1;\n", []string{"1:8 WSL2004"}, "The type 'any' is not allowed"},
	{"any in an array type", "let a: any[] = [];\n", []string{"1:8 WSL2004"}, ""},
	{"any as a parameter", "function f(x: any): void {}\n", []string{"1:15 WSL2004"}, ""},
	{"any inferred from JSON.parse", "const v = JSON.parse(\"1\");\n", []string{"1:7 WSL2004", "1:11 WSL2003"}, "The type of variable 'v' is 'any'"},
	{"any inferred without initializer", "let w;\nw = 3;\n", []string{"1:5 WSL2004"}, ""},
	{"any[] inferred from an empty array", "const xs = [];\nxs.push(1);\n", []string{"1:7 WSL2004"}, "'any[]'"},
	{"any as an inferred result", "function f(s: string) { return JSON.parse(s); }\n", []string{"1:10 WSL2004", "1:32 WSL2003"}, "the result of function 'f'"},
	{"any-typed operands are not reported again", "let a: any = 1;\nif (a) {}\nconsole.log(a && true, a, `${a}`, -a);\n", []string{"1:8 WSL2004"}, ""},
	{"any as a callback parameter", "JSON.parse(\"1\", (k, v) => v);\n", []string{"1:1 WSL2003", "1:21 WSL2004"}, ""},
	{"eval", "eval(\"1 + 1\");\n", []string{"1:1 WSL2005"}, "'eval' is not allowed"},
	{"eval in parentheses", "(eval)(\"1\");\n", []string{"1:1 WSL2005"}, ""},
	{"globalThis.eval", "globalThis.eval(\"1\");\n", []string{"1:1 WSL2005"}, ""},
	{"eval as a value", "const e: (x: string) => number = eval;\n", []string{"1:34 WSL2005"}, ""},
	{"eval arguments are validated", "eval(\"x\".toUpperCase());\n", []string{"1:1 WSL2005", "1:6 WSL2003"}, ""},
	{"new Function", "new Function(\"return 1\");\n", []string{"1:1 WSL2006"}, "'Function' constructor"},
	{"Function call", "Function(\"return 1\");\n", []string{"1:1 WSL2006"}, ""},
	{"as", "const s = (\"a\" as string);\n", []string{"1:12 WSL2007"}, "'as string'"},
	{"angle-bracket assertion", "const n = <number>1;\n", []string{"1:11 WSL2007"}, "'<number>'"},
	{"angle-bracket const", "const n = <const>1;\n", []string{"1:11 WSL2007"}, ""},
	{"as any is one diagnostic", "const n = 1 as any;\n", []string{"1:11 WSL2007"}, ""},
	{"eval's result is not reported as any", "const r = eval(\"1\");\n", []string{"1:11 WSL2005"}, ""},
	{"nor a function's", "function f() { return eval(\"1\"); }\n", []string{"1:23 WSL2005"}, ""},
	{"non-null", "const xs: number[] = [1];\nconst y: number = xs[0]!;\n", []string{"2:19 WSL2008"}, "non-null assertion"},
	{"== with undefined", "const xs: number[] = [1];\nconst o = xs[0];\nconsole.log(o == undefined);\n", []string{"3:13 WSL2009"}, "Use '===' instead"},
	{"!= with a union", "const xs: number[] = [1];\nconst o = xs[0];\nconsole.log(o != 1);\n", []string{"3:13 WSL2009"}, "Use '!==' instead"},
	{"== between arrays", "const a: number[] = [];\nconsole.log(a == a);\n", []string{"2:13 WSL2009"}, ""},

	// Declarations and modules.
	{"class", "class C {\n    x = 1;\n    y: number;\n    #p = 2;\n    static n = 0;\n    constructor(public a: number, private b = 2, protected readonly c?: string) {\n        this.y = a;\n        this.show();\n    }\n    show(): this { console.log(this.x, this.#p); return this; }\n    get size(): number { return this.x; }\n    set size(v: number) { this.x = v; }\n    #twice(): number { return this.x * 2; }\n    f = (k: number): number => this.x + k + this.#twice();\n    static make(): C { C.n++; return new C(C.n); }\n}\nconst c = C.make();\nc.size += 1;\nconsole.log(c instanceof C, c === c, c.f(1), C.n);\n", nil, ""},
	{"class implementing an interface", "interface I { x: number }\nclass C implements I { x = 1; }\n", nil, ""},
	{"class in a function", "function f(): void { class C {} }\n", []string{"1:28 WSL2002"}, "Classes declared inside a function or block are not supported yet"},
	{"generic class", "class C<T> { v?: T; }\n", []string{"1:7 WSL2002"}, "Generic classes are not supported yet."},
	{"class extends", "abstract class B {\n    constructor(public n: number) {}\n    abstract m(): number;\n    get v(): number { return this.m(); }\n}\nclass C extends B {\n    k = 1;\n    constructor() { const a = 2; super(a); this.k = super.v; }\n    override m(): number { return this.k; }\n}\nconst b: B = new C();\nconsole.log(b.m(), b instanceof C, b === new C());\n", nil, ""},
	{"extends Error", "class E extends Error {}\nclass F extends E { constructor(public code: number) { super(); this.name = \"F\"; } }\nclass T extends TypeError {}\ntry { throw new F(1); } catch (e) { if (e instanceof E) { console.log(`${e}`, e.message); } }\nconst x: Error = new T();\nconsole.log(x instanceof F, x.name);\n", nil, ""},
	{"extends SyntaxError", "class E extends SyntaxError {}\n", []string{"1:17 WSL2002"}, "Extending 'SyntaxError', which the library declares, is not supported yet"},
	{"error subclass name write", "class E extends Error { m(): void { this.name = \"x\"; } }\nnew E().name = \"y\";\n", []string{"1:37 WSL2003", "2:1 WSL2003"}, "Assigning the name of an error is supported only as a statement 'this.name = …'"},
	{"error subclass member names", "class E extends Error { cause = 1; constructor(public stack: string) { super(); } }\n", []string{"1:25 WSL2002", "1:55 WSL2002"}, "A member named 'cause' in a subclass of Error is not supported"},
	{"error subclass arguments", "class E extends Error {}\nclass F extends E { constructor() { super(\"a\", { cause: 1 }); } }\nconst m: string | null = null;\nnew E(m ?? undefined, {});\n", []string{"2:48 WSL2003", "4:23 WSL2003"}, "The options argument of 'super'"},
	{"error subclass printed", "class E extends Error {}\nconsole.log([new E()]);\n", []string{"2:13 WSL2003"}, "Printing a value of type 'E[]' is not supported"},
	{"extends a generic class", "class B<T> { v?: T; }\nclass C extends B<number> {}\n", []string{"1:7 WSL2002", "2:17 WSL2002"}, ""},
	{"abstract field", "abstract class B { abstract x: number; }\n", []string{"1:20 WSL2002"}, "Abstract fields and accessors are not supported yet"},
	{"nested super call", "class B {}\nclass C extends B { constructor(f: boolean) { if (f) { super(); } else { super(); } } }\n", []string{"2:56 WSL2002", "2:74 WSL2002"}, "A 'super(…)' call is supported only as a statement of its own"},
	{"return before super", "class B {}\nclass C extends B { constructor(f: boolean) { if (f) { throw new Error(); } super(); return; } }\nclass D extends B { constructor(f: boolean) { if (f) { return; } super(); } }\n", []string{"3:56 WSL2002"}, "A 'return' before 'super(…)' is not supported"},
	{"super method read", "class B { m(): number { return 1; } }\nclass C extends B { n(): () => number { return super.m; } }\n", []string{"2:48 WSL2002"}, "Reading the method 'm' without calling it"},
	{"super in a static method", "class B { static m(): number { return 1; } }\nclass C extends B { static n(): number { return super.m(); } }\n", []string{"2:49 WSL2002"}, "'super' is supported only in a constructor, an instance method or accessor"},
	{"inherited static assigned", "class B { static n = 1; }\nclass C extends B {}\nC.n = 2;\nC.n++;\nB.n = 3;\nconsole.log(C.n);\n", []string{"3:1 WSL2002", "4:1 WSL2002"}, "JavaScript would give 'C' a static field 'n' of its own"},
	{"override with another signature", "class B { m(x: number): number { return x; } }\nclass C extends B { override m(x?: number): number { return 1; } }\n", []string{"2:7 WSL2001"}, "its method 'm' overrides the method of 'B' with a different signature (in Go)"},
	{"override of a getter and setter by a getter", "class B { get v(): number { return 1; } set v(x: number) {} }\nclass C extends B { override get v(): number { return 2; } }\n", []string{"2:7 WSL2001"}, "its member 'v' is an accessor with a getter only where it overrides an accessor with a getter and a setter of 'B'"},
	{"field redeclared with another type", "class B { x: number | undefined = 1; }\nclass C extends B { override x: number = 2; }\n", []string{"2:7 WSL2001"}, "its member 'x' redeclares the member of 'B' with a different type (in Go)"},
	{"field redeclared without initializer", "class B { x = 1; }\nclass C extends B { override x: number; constructor() { super(); this.x = 2; } }\nclass D extends B { constructor(public override x: number) { super(); } }\n", []string{"2:7 WSL2001", "3:7 WSL2001"}, "its field 'x' redeclares the field of 'B' without an initializer"},
	{"this type in a hierarchy", "class B { me(): this { return this; } f: this | null = null; }\nclass C extends B {}\n", []string{"1:42 WSL2001"}, "the type 'this' is supported only as the result type of a method or getter"},
	{"decision E: overridden method", "class B { constructor() { this.m(); } m(): void {} }\nclass C extends B { y = 1; override m(): void { console.log(this.y); } }\n", []string{"1:27 WSL2002"}, "the class 'C' overrides it, and while an object of a subclass of 'B' is being constructed"},
	{"decision E: through a method", "class B { constructor() { this.n(); } n(): void { this.m(); } m(): void {} }\nclass C extends B { override m(): void {} }\n", []string{"1:27 WSL2002"}, "Calling the method 'n' of 'this' in the constructor is not supported here: it leads to using the member 'm' of 'this' (line 1)"},
	{"decision E: this passed", "function f(b: B): void {}\nclass B { constructor() { f(this); } }\nclass C extends B {}\nclass L { constructor() { f2(this); } }\nfunction f2(l: L): void {}\n", []string{"2:29 WSL2002"}, "Using 'this' as a value in the constructor is not supported here"},
	{"decision E: allowed uses", "class B {\n    x = 1;\n    f = () => this.m();\n    constructor() { this.x++; this.n(); this.f = () => this.m(); }\n    n(): number { return this.x + this.w; }\n    get w(): number { return this.x; }\n    m(): number { return 0; }\n}\nclass C extends B { override m(): number { return 1; } }\n", nil, ""},
	{"class merged with an interface", "interface C { y: number }\nclass C { x = 1; y = 2; }\n", []string{"2:7 WSL2002"}, "A class merged with an interface"},
	{"method read", "class C { m(): number { return 1; } }\nconst f = new C().m;\n", []string{"2:11 WSL2002"}, "Call it inside an arrow function instead, as in '(x) => new C().m(x)'."},
	{"method assigned", "class C { m(): number { return 1; } }\nnew C().m = () => 2;\n", []string{"2:1 WSL2002"}, "Assigning the method 'm' is not supported"},
	{"class as a value", "class C {}\nconst K = C;\n", []string{"2:11 WSL2002"}, "Using the class 'C' as a value is not supported yet"},
	{"class name property", "class C {}\nconsole.log(C.name);\n", []string{"2:13 WSL2002"}, "The property 'name' of the class 'C' itself is not supported"},
	{"member named toString", "class C { toString(): string { return \"\"; } }\n", []string{"1:11 WSL2002"}, "A class member named 'toString' is not supported"},
	{"static field without initializer", "class C { static n: number; static m?: number; }\n", []string{"1:18 WSL2002"}, "A static field without an initializer is not supported here"},
	{"definite assignment of a field", "class C { x!: number; }\n", []string{"1:11 WSL2002"}, "Definite assignment assertions"},
	{"static accessor", "class C { static get x(): number { return 1; } }\n", []string{"1:22 WSL2002"}, "Static getters and setters are not supported yet."},
	{"private accessor", "class C { get #x(): number { return 1; } }\n", []string{"1:15 WSL2002"}, "Private names are supported only on fields and methods yet."},
	{"setter without getter read", "class C { set x(v: number) {} }\nconsole.log(new C().x);\n", []string{"2:13 WSL2002"}, "which has a setter but no getter"},
	{"this outside a class", "function f(this: unknown): void {}\nconsole.log(this);\n", []string{"1:12 WSL2002", "2:13 WSL2002"}, ""},
	{"this in a static member", "class C { static n = 1; static m(): number { return this.n; } }\n", []string{"1:53 WSL2002"}, "'this' in a static member is not supported yet"},
	{"this before the fields are assigned", "class C {\n    u: number;\n    constructor() {\n        this.m();\n        this.u = 1;\n        this.m();\n    }\n    m(): void {}\n}\n", []string{"4:9 WSL2002"}, "until the constructor has assigned 'u'"},
	{"this in a field initializer", "class C {\n    a = 1;\n    b = this.m();\n    c = this.a + 1;\n    f = () => this.m();\n    m(): number { return this.a; }\n}\n", []string{"3:9 WSL2002"}, "In a field initializer, 'this' is supported only to read or assign a field"},
	{"this in an arrow that runs", "class C {\n    t: number;\n    constructor() {\n        [1].forEach((x) => { this.t = x; });\n        this.t = 0;\n    }\n}\n", []string{"4:30 WSL2002"}, ""},
	{"fields whose zero is undefined", "class C {\n    a: number | undefined;\n    b?: string;\n    c: number[] | undefined;\n    constructor() { console.log(this); }\n}\n", nil, ""},
	{"static initializer before other statics", "class S {\n    static a = S.make();\n    static b = 2;\n    static c = S.b;\n    static make(): number { return S.b; }\n}\n", []string{"2:16 WSL2002"}, "Here the class 'S' is supported only to read a static field"},
	{"brand check", "class C { #x = 1; is(o: C): boolean { return #x in o; } }\n", []string{"1:46 WSL2002"}, "'#x in …'"},
	{"returning from a constructor", "class C { constructor() { return {}; } }\n", []string{"1:27 WSL2002"}, "Returning a value from a constructor is not supported"},
	{"instanceof of another type", "class C {}\nclass D {}\nconst d = new D();\nconsole.log(d instanceof C, [1] instanceof C);\n", []string{"4:13 WSL2002", "4:29 WSL2002"}, "is never an instance of 'C'"},
	{"comparing objects of two classes", "class C { x = 1; }\nclass D { x = 1; }\nconsole.log(new C() === new D());\n", []string{"3:13 WSL2002"}, "they are never the same object"},
	{"printing a class with a function field", "class C { f = (): number => 1; }\nconsole.log(new C());\n", []string{"2:13 WSL2003"}, ""},
	{"class expression", "const K = class { m(): void { eval(\"x\"); } };\n", []string{"1:11 WSL2002"}, "Class expressions are not supported yet."},
	{"interface", "interface I { a: number }\nfunction f(i: I): void {}\n", nil, ""},
	{"type alias", "type T = number;\nconst x: T = 1;\n", nil, ""},
	{"type alias of void and undefined", "type V = void;\ntype U = undefined;\nfunction f(): V {}\nlet u: U;\n", []string{"4:8 WSL2001"}, "'undefined' is supported only in a union"},
	{"type alias of an unsupported type", "type M = WeakMap<object, number>;\nlet m: M;\n", []string{"1:10 WSL2001"}, ""},
	{"type alias of a recursive shape", "type L = { v: number; next: L | null };\nconst l: L = { v: 1, next: null };\nl.next = l;\nconsole.log(l);\n", nil, ""},
	{"recursive array type", "type R = R[];\nlet r: R;\n", []string{"1:6 WSL2001"}, "recursive types are not supported yet"},
	{"generic interface", "interface Box<T> { v: T }\nconst b: Box<number> = { v: 1 };\n", []string{"1:11 WSL2002"}, "Generic interfaces are not supported yet."},
	{"generic type alias", "type Box<T> = { v: T };\nconst b: Box<number> = { v: 1 };\n", []string{"1:6 WSL2002"}, "Generic type aliases are not supported yet."},
	{"interface extends", "interface A { a: number }\ninterface B extends A { b: number }\nconst b: B = { a: 1, b: 2 };\nconsole.log(b);\n", nil, ""},
	{"interface extends a class", "class C { a = 1; m(): number { return 1; } }\ninterface B extends C { b: number }\nlet b: B;\n", []string{"2:21 WSL2002"}, "Extending 'C' is not supported yet: an interface may extend only interfaces and type aliases of the program"},
	{"interface extends a generic interface", "interface G<T> { v: T }\ninterface B extends G<number> { b: number }\nlet b: B;\n", []string{"1:11 WSL2002", "2:21 WSL2002"}, "Generic interfaces are not supported yet."},
	{"interface with a method", "interface R { get(): number }\nlet r: R;\n", nil, ""},
	{"interface with an optional method", "interface R { get?(): number }\nlet r: R;\n", []string{"1:15 WSL2002"}, "Optional methods ('get?(): …') are not supported yet"},
	{"interface with a generic method", "interface R { get<T>(x: T): T }\nlet r: R;\n", []string{"1:15 WSL2002"}, "Generic methods are not supported yet."},
	{"interface with a toString method", "interface R { toString(): string }\nlet r: R;\n", []string{"1:15 WSL2002"}, "A method named 'toString' is not supported"},
	{"method of an interface read", "interface R { get(): number }\nconst r: R = { get: () => 1 };\nconst f = r.get;\n", []string{"3:11 WSL2002"}, "Reading the method 'get' without calling it is not supported"},
	{"method of an interface assigned", "interface R { get(): number }\nconst r: R = { get: () => 1 };\nr.get = () => 2;\n", []string{"3:1 WSL2002"}, "Assigning the method 'get' is not supported"},
	{"property of an interface in a pattern", "interface R { x: number; get(): number }\nconst r: R = { x: 1, get: () => 1 };\n({ x: r.x } = { x: 2 });\n", []string{"3:7 WSL2002"}, "in a destructuring pattern is not supported yet"},
	{"this in an object literal method", "const o = { x: 1, m() { return this.x; } };\n", []string{"1:32 WSL2002"}, "'this' in a method of an object literal is not supported"},
	{"spread into a behavioural literal", "interface R { x: number; get(): number }\nconst a = { x: 1 };\nconst r: R = { ...a, get: () => 1 };\n", []string{"3:16 WSL2002"}, "Spreading into an object literal whose type is a behavioural interface"},
	{"printing an interface holding a function", "interface R { f: () => number; get(): number }\nconst r: R = { f: () => 1, get: () => 1 };\nconsole.log(r);\n", nil, ""},
	{"printing an interface holding an assigned function", "interface R { f: () => number; get(): number }\nconst r: R = { f: () => 1, get: () => 1 };\nr.f = () => 2;\nconsole.log(r);\n", []string{"4:13 WSL2003"}, "Printing a value of type 'R' is not supported yet: it may hold the object literal at line 2, whose property 'f' holds a function whose name is not known before the program runs"},
	{"printing an interface holding a class with a function field", "interface R { f: () => number; get(): number }\nclass C { f = (): number => 1; get(): number { return 1; } }\nconst r: R = new C();\nconsole.log(r);\n", []string{"4:13 WSL2003"}, "it may hold an object of the class 'C', which cannot be printed"},
	{"printing an interface holding an unnamed method", "interface R { get(): number }\nconst g = (): number => 1;\nconst r: R = { get: g };\nconsole.log(r);\n", []string{"4:13 WSL2003"}, "whose method 'get' holds a function whose name is not known before the program runs"},
	{"printing an interface holding an error", "interface R { get(): number }\nclass E extends Error { get(): number { return 1; } }\nconst r: R = new E();\nconsole.log(r);\n", []string{"4:13 WSL2003"}, "it may hold an object of the class 'E', which cannot be printed"},
	{"interface with an index signature", "interface D { [k: string]: number }\nlet d: D;\n", nil, ""},
	{"empty interface", "interface E {}\nlet e: E = { a: 1 };\n", []string{"1:11 WSL2001"}, "an object type without properties is not supported"},
	{"empty object type", "let e: {} = 1;\n", []string{"1:8 WSL2001"}, "an object type without properties"},
	{"empty object literal", "const e = {};\n", []string{"1:7 WSL2001"}, ""},
	{"optional property with undefined", "interface O { a?: number | undefined }\nconst o: O = {};\n", []string{"1:15 WSL2001"}, "The optional property 'a?: number | undefined' is not supported yet: an optional property may not have undefined in its type, as it could then be both missing and present holding undefined. Write 'a?: number' instead"},
	{"optional property with undefined in a type literal", "let o: { a?: string | undefined; b: number };\n", []string{"1:10 WSL2001"}, "'a?: string | undefined'"},
	{"optional property with null", "interface O { a?: number | null }\nconst o: O = { a: null };\nconsole.log(o.a === null);\n", nil, ""},
	{"recursive interface", "interface L { v: number; next: L | null }\ninterface T { kids: T[]; up?: T }\nlet l: L;\nlet t: T;\n", nil, ""},
	{"recursive interface, its containers mapped first", "interface T { kids: T[]; m: Map<string, T>; d: Record<string, T> }\nconst a: { q: T[] } = { q: [] };\nconst b: Map<string, T> = new Map();\nconst c: Record<string, T> = {};\n", nil, ""},
	{"dictionary of itself", "interface S { [k: string]: S }\n", []string{"1:11 WSL2001"}, "recursive types are not supported yet"},
	{"property named __proto__", "interface P { __proto__: number }\nconst o = { __proto__: 1, a: 2 };\nconst __proto__ = 3;\nconst q = { __proto__ };\n", []string{"1:15 WSL2002", "2:13 WSL2002", "4:13 WSL2002"}, "A property named '__proto__' is not supported: in an object literal, '__proto__: v' sets the object's prototype rather than creating a property"},
	{"string-named property", "interface S { \"a-b\": number }\n", []string{"1:15 WSL2002"}, "Property names other than identifiers are supported only in the object literal of a dictionary"},
	{"string-named literal property", "const o = { \"a\": 1 };\n", []string{"1:13 WSL2002"}, "Property names other than identifiers"},
	{"computed property", "const k = \"a\";\nconst o = { [k]: 1 };\n", []string{"2:13 WSL2002"}, "Computed property names are supported only in the object literal of a dictionary"},
	{"object spread", "const a = { x: 1 };\nconst b = { ...a, y: 2 };\nfunction f(k: number): { x: number } | null { return k > 0 ? a : null; }\nconst c = { ...f(1), ...f(0) };\n", nil, ""},
	{"spread of a non-object", "const xs = [1];\nconst b = { ...xs };\n", []string{"2:13 WSL2002"}, "Spreading a value of type 'number[]' into an object is not supported yet"},
	{"object literal method", "const o = { m() { return 1; } };\nconsole.log(o.m(), o);\n", nil, ""},
	{"object literal getter", "const o = { get a() { return 1; } };\n", []string{"1:17 WSL2002"}, "Getters and setters in object literals are not supported yet."},
	{"shorthand of a global", "const o = { NaN };\n", []string{"1:13 WSL2002"}, "write 'NaN: NaN' instead"},
	{"readonly outside a property", "function f(xs: readonly number[]): void {}\nlet t: readonly [number];\n", nil, ""},
	{"printing an object", "interface O { a: number; b: { c: string }[]; d: number | undefined; e: string | null }\nconst o: O = { a: 1, b: [{ c: \"x\" }], d: undefined, e: null };\nconst ps: ({ a: number } | null)[] = [];\nconsole.log(o, ps, ...ps);\nconsole.log(\"%s %j %o %O %d\", o, o, o, o, o);\n", nil, ""},
	{"printing an object with a function", "const o = { a: 1, f: (x: number) => x };\nconsole.log(o);\nconsole.log([{ inner: o }]);\n", []string{"2:13 WSL2003", "3:13 WSL2003"}, "Printing a value of type '{ a: number; f: (x: number) => number; }' is not supported yet: console.log and console.error print numbers, strings, booleans, null and undefined, and arrays and objects of these (not functions or errors inside them)."},
	{"printing an object with an error", "const o = { e: new Error(\"x\") };\nconsole.log(o);\n", []string{"2:13 WSL2003"}, ""},
	{"object in a template", "const o = { a: 1 };\nconsole.log(`${o}`);\n", []string{"2:16 WSL2002"}, ""},
	{"comparing different shapes", "const a = { x: 1 };\nconst b = { x: 1, y: 2 };\nconsole.log(a === b);\n", []string{"3:13 WSL2002"}, "Comparing an object of type '{ x: number; }' with one of type '{ x: number; y: number; }' is not supported"},
	{"shape property access", "interface P { x: number; length: number }\nconst p: P = { x: 1, length: 2 };\np.x += p.length;\np.length++;\nconsole.log(p.x, p.length);\n", nil, ""},
	{"testing an object", "let o: { a: number } | undefined;\nif (o) { console.log(o.a); }\nconst p = { a: 1 };\nif (p) {}\n", []string{"4:5 WSL2002"}, "A condition of type '{ a: number; }' is not supported: an object is always truthy"},
	{"testing an object that may be null", "function f(o: { a: number } | null, u?: { a: number }): number {\n    if (!o) return 0;\n    const v = u && u.a;\n    const w = (u || o).a;\n    const x = u ? u.a : 0;\n    while (u) { u = undefined; }\n    return x + o.a + (v ?? 0) + w;\n}\n", nil, ""},
	{"enum", "enum E { A }\n", []string{"1:6 WSL2002"}, ""},
	{"namespace", "namespace N { }\n", []string{"1:11 WSL2002"}, ""},
	{"export declaration", "const a = 1;\nexport { a };\n", []string{"2:1 WSL2002"}, ""},
	{"default export", "export default function f(): void {}\n", []string{"1:8 WSL2002"}, ""},
	{"declare", "declare const d: number;\n", []string{"1:1 WSL2002"}, ""},
	{"export in a function", "function f(): void {}\nexport const g = f;\n", nil, ""},

	// Variables.
	{"using", "function f(d: Disposable): void {\n    using x = d;\n}\n", []string{"1:15 WSL2001", "2:5 WSL2002"}, "Type 'Disposable'"},
	{"var", "var x = 1;\n", []string{"1:1 WSL2002"}, "'var' declarations are not supported yet"},
	{"destructuring", "const [a, b] = [1, \"s\"];\nconst xs: number[] = [];\nconst [c, , d = 1, ...e] = xs;\nconst o = { p: 1, q: { r: \"s\" } };\nconst { p, q: { r: rr }, ...rest } = { ...o, z: 2 };\nfor (const { p: pp } of [o]) {}\n", nil, ""},
	{"destructuring a tuple", "const [[a, b]] = [[1, 2]];\nconst t: [x: number, y?: string] = [1];\nfunction f([n, s = \"\"]: readonly [number, string | undefined]): void {}\nlet p: [number, string] = [1, \"a\"];\n[p[0], , ] = [2, p[1]];\n", []string{"2:10 WSL2001"}, "optional elements in tuple types are not supported yet"},
	{"destructuring a string", "const [c] = \"ab\";\nconst { length: n } = [1];\n", []string{"1:7 WSL2002", "2:7 WSL2002"}, "only arrays and tuples can be destructured"},
	{"computed and quoted keys in patterns", "const o = { a: 1 };\nconst k = \"a\";\nconst { [k]: x } = o;\nconst { \"a\": y } = o;\nlet z = 0;\n({ [k]: z } = o);\n", []string{"3:9 WSL2002", "4:9 WSL2002", "6:4 WSL2002"}, "Computed keys in destructuring patterns are not supported yet"},
	{"destructuring in a for loop", "for (let [i] = [0]; ; ) { break; }\n", []string{"1:10 WSL2002"}, "Destructuring the variables of a 'for' loop"},
	{"nested rest in an assignment", "const o = { a: { b: 1, c: 2 } };\nlet r = { c: 0 };\nlet b = 0;\n({ a: { b, ...r } } = o);\n", []string{"4:12 WSL2002"}, "An object rest element in a nested destructuring pattern"},
	{"definite assignment", "let d!: number;\n", []string{"1:5 WSL2002"}, ""},
	{"destructuring assignment", "let a = 1;\nlet b = 2;\n[a, b] = [b, a];\nconst o = { a: 3, b: 4 };\n({ a, b } = o);\nconsole.log(({ a } = o));\n", nil, ""},
	{"swap used as a value", "let a = 1;\nlet b = 2;\nconst t = ([a, b] = [b, a]);\n", []string{"3:12 WSL2002"}, "used as a value is not supported yet"},

	// Functions.
	{"optional, default and rest parameters", "function f(a: number, x?: number, y: string = \"y\", ...z: boolean[]): void {}\nf(1);\nconst g = (h: (n?: number) => void = () => {}, ...r: number[][]): void => {};\n", nil, ""},
	{"a default before a required parameter", "function f(a: number = 1, b: number): number { return a + b; }\nf(undefined, 2);\n", nil, ""},
	{"optional parameter of an unsupported type", "function f(x?: WeakMap<object, number>): void {}\n", []string{"1:16 WSL2001"}, "Type 'WeakMap<object, number>'"},
	{"rejected default value", "function f(x = new Date()): void {}\n", []string{"1:16 WSL2002"}, "'new' is supported only for the program's classes and for Map, Set, Error, TypeError and RangeError"},
	{"rejected default value with a type", "function f(x: number = Math.sin(1)): void {}\n", []string{"1:24 WSL2003"}, ""},
	{"denied default value", "function f(x = eval(\"1\")): void {}\n", []string{"1:16 WSL2005"}, ""},
	{"destructuring parameter", "function f([a]: number[], { b = 1 }: { b?: number } = {}): void {}\nconst g = ({ x }: { x: number }) => x;\n", nil, ""},
	{"rest parameter pattern", "function f(...[a]: number[]): void {}\n", []string{"1:12 WSL2002"}, "A rest parameter that is a pattern"},
	{"tuple rest parameter", "function f(...x: [number, string]): void {}\n", []string{"1:18 WSL2001"}, ""},
	{"this parameter", "function f(this: number): void {}\n", []string{"1:12 WSL2002"}, ""},
	{"generic function", "function id<T>(x: T): T { return x; }\n", []string{"1:10 WSL2002"}, ""},
	{"async function", "async function f(): Promise<void> {}\n", []string{"1:16 WSL2002"}, ""},
	{"async arrow", "const f = async () => 1;\n", []string{"1:11 WSL2002"}, ""},
	{"generator", "function* g(): Generator<number> {}\n", []string{"1:11 WSL2002"}, ""},
	{"overload", "function f(x: number): void;\nfunction f(x: number) {}\n", []string{"1:10 WSL2002"}, ""},
	{"function expression", "const f = function () { return 1; };\n", []string{"1:7 WSL2002"}, ""}, // tsc's error span of an anonymous function expression is the variable's name
	{"unsupported parameter type", "function f(m: WeakMap<object, number>): void {}\n", []string{"1:15 WSL2001"}, "Type 'WeakMap<object, number>' is not supported yet."},
	{"unsupported result type", "function f(): null { return null; }\n", []string{"1:15 WSL2001"}, ""},
	{"undefined result", "const f = () => undefined;\n", []string{"1:11 WSL2001"}, ""},
	{"function equality", "const f = (): void => {};\nconsole.log(f === f);\n", []string{"2:13 WSL2002"}, "Comparing functions"},
	{"function compared with undefined", "let f: (() => void) | undefined;\nf = () => {};\nconsole.log(f !== undefined, undefined === f);\n", nil, ""},

	// Statements.
	{"labelled loops and blocks", "outer: while (true) { inner: for (;;) { continue outer; } }\nb: { break b; }\nd: do { continue d; } while (false);\n", nil, ""},
	{"labelled if", "check: if (true) { break check; }\n", []string{"1:1 WSL2002"}, "A label on this statement is not supported yet"},
	{"switch", "const n: number = 1;\nswitch (n) { case 1: break; default: }\nconst s: string = \"a\";\nswitch (s) { case \"a\": }\nswitch (true) { case n > 0: }\nl: switch (n) { case 1: break l; }\n", nil, ""},
	{"switch on an array", "const xs: number[] = [];\nswitch (xs) { default: }\n", []string{"2:9 WSL2002"}, "A 'switch' on a value of type 'number[]' is not supported yet"},
	{"switch on an optional", "let o: number | undefined;\nfunction set(): void { o = 1; }\nset();\nswitch (o) { case 1: }\n", []string{"4:9 WSL2002"}, "A 'switch' on a value of type 'number | undefined'"},
	{"optional case", "const n: number = 1;\nlet o: number | undefined;\nswitch (n) { case o: break; case undefined: }\n", []string{"3:19 WSL2002", "3:34 WSL2002"}, "A 'case' of type 'number | undefined' in a 'switch' on a value of type 'number' is not supported yet"},
	{"function in a case", "const n: number = 1;\nswitch (n) {\n    case 1:\n        function f(): void {}\n        f();\n}\n", []string{"4:18 WSL2002"}, "A function declaration directly in a 'case'"},
	{"function in a block in a case", "const n: number = 1;\nswitch (n) {\n    case 1: {\n        function f(): void {}\n        f();\n    }\n}\n", nil, ""},
	{"do while", "do { } while (false);\n", nil, ""},
	{"number condition of do while", "let n = 1;\ndo { n--; } while (n);\n", nil, ""},
	{"array condition of do while", "const xs: number[] = [];\ndo { } while (xs);\n", []string{"2:15 WSL2002"}, "A condition of type 'number[]' is not supported: an array is always truthy"},
	{"for in", "const xs: number[] = [];\nfor (const k in xs) {}\n", []string{"2:17 WSL2002"}, "it would visit the indices as strings. Use 'for…of'"},
	{"?? after delete", "const d: Record<string, number> = { a: 1 };\ndelete d.a;\nconsole.log(d.a ?? 1);\n", []string{"3:13 WSL2002"}, "that TypeScript knows to be 'undefined' here, as after 'delete'"},
	{"for in over an absent dictionary", "function f(d: Record<string, number> | null | undefined): void {\n    for (const k in d) { console.log(k); }\n}\n", nil, ""},
	{"for of a string", "for (const c of \"abc\") {}\nconst s: string = \"\";\nfor (let c of s + \"x\") { c += c; }\n", nil, ""},
	{"for of an existing variable", "let x = 0;\nconst xs: number[] = [];\nfor (x of xs) {}\n", []string{"3:6 WSL2002"}, ""},
	{"throw in try", "try { throw 1; } catch { }\n", []string{"1:13 WSL2002"}, "Throwing a value of type '1'"},

	// try statements and catch bindings (WSL-T-0016).
	{"try statements", "try { } catch (e) { }\ntry { } catch { } finally { }\ntry { } finally { }\ntry { } catch (e: unknown) { if (e instanceof Error) { console.log(e.message); } else { throw e; } }\n", nil, ""},
	{"catch binding annotated any", "try { } catch (e: any) { }\n", []string{"1:19 WSL2004"}, ""},
	{"unknown parameter", "function f(x: unknown): void {}\n", []string{"1:15 WSL2001"}, "The type 'unknown' is supported only as the type of a catch binding"},
	{"unknown result", "function f(): unknown { return 1; }\n", []string{"1:15 WSL2001"}, ""},
	{"unknown array", "const xs: unknown[] = [];\n", []string{"1:11 WSL2001"}, ""},
	{"printing a catch binding", "try { } catch (e) { console.log(e); }\n", []string{"1:33 WSL2002"}, "Using the catch binding 'e' of type 'unknown' here is not supported yet"},
	{"catch binding in a variable", "try { } catch (e) { const x = e; }\n", []string{"1:31 WSL2002"}, ""},
	{"catch binding in a condition", "try { } catch (e) { if (e) { } }\n", []string{"1:25 WSL2002"}, ""},
	{"catch binding compared", "try { } catch (e) { console.log(e === undefined); }\n", []string{"1:33 WSL2002"}, ""},
	{"catch binding in a template", "try { } catch (e) { console.log(`${e}`); }\n", []string{"1:36 WSL2002"}, ""},
	{"catch binding in a closure", "try { } catch (e) { const f = () => e; }\n", []string{"1:37 WSL2002"}, ""},
	{"catch binding in an array", "try { } catch (e) { const xs = [e]; }\n", []string{"1:33 WSL2002"}, ""},
	{"catch binding assigned", "try { } catch (e) { e = new Error(); }\n", []string{"1:21 WSL2002"}, "Assigning to the catch binding 'e'"},
	{"narrowed catch binding", "try { } catch (e) { if (e instanceof RangeError) { const r: Error = e; throw r; } }\n", nil, ""},
	{"rethrow in parentheses", "try { } catch (e) { throw (e); }\n", nil, ""},
	{"inferred result after a rethrow", "function f() { try { } catch (e) { throw e; } return null; }\n", []string{"1:10 WSL2001"}, ""},
	{"instanceof of a function", "const g = (): void => {};\nconsole.log(g instanceof Error);\n", []string{"2:13 WSL2002"}, "'instanceof' on a value of type '() => void'"},
	{"instanceof Date", "try { } catch (e) { console.log(e instanceof Date); }\n", []string{"1:46 WSL2002"}, "'instanceof Date' is not supported yet"},
	{"instanceof a function", "const f = (): void => {};\ntry { } catch (e) { console.log(e instanceof f); }\n", []string{"2:46 WSL2002"}, ""},
	{"instanceof an optional error", "let m: Error | undefined;\nconsole.log(m instanceof TypeError);\n", nil, ""},
	{"instanceof an array of errors", "const es: Error[] = [];\nconsole.log(es instanceof Error);\n", []string{"2:13 WSL2002"}, ""},

	// Leaving a try statement's block (WSL-T-0017): out of try and catch
	// blocks, but not out of a finally block.
	{"return from try", "function f(): number {\n    try { return 1; } finally { }\n}\n", nil, ""},
	{"return from catch", "function f(): void {\n    try { } catch { return; }\n}\n", nil, ""},
	{"break out of a loop from try", "for (;;) {\n    try { break; } catch { }\n}\n", nil, ""},
	{"continue out of a loop from catch", "for (let i = 0; i < 2; i++) {\n    try { } catch { continue; }\n}\n", nil, ""},
	{"labelled break out of a block", "b: {\n    try { break b; } catch { }\n}\n", nil, ""},
	{"break out of a switch around try", "const n: number = 1;\nswitch (n) {\n    case 1:\n        try { break; } catch { }\n}\n", nil, ""},
	{"return out of nested try blocks", "function f(): number {\n    try { try { return 1; } catch { return 2; } } finally { }\n}\n", nil, ""},
	{"return from finally", "function f(): number {\n    try { } finally { return 1; }\n    return 2;\n}\n", []string{"2:23 WSL2002"}, "'return' out of a 'finally' block is not supported: it would discard the pending exception or return value"},
	{"break out of a loop from finally", "while (true) {\n    try { } finally { break; }\n}\n", []string{"2:23 WSL2002"}, "'break' out of a 'finally' block"},
	{"labelled continue out of a nested try", "outer: for (;;) {\n    try { for (;;) { try { } finally { continue outer; } } } catch { }\n}\n", []string{"2:40 WSL2002"}, "'continue outer' out of a 'finally' block"},
	{"return from try inside finally", "function f(): number {\n    try { } finally { try { return 1; } catch { } }\n    return 2;\n}\n", []string{"2:29 WSL2002"}, "'return' out of a 'finally' block"},
	{"break from catch inside finally", "for (;;) {\n    try { } finally { try { } catch { break; } }\n}\n", []string{"2:39 WSL2002"}, "'break' out of a 'finally' block"},
	{"break of a switch around finally", "const n: number = 1;\nswitch (n) {\n    case 1:\n        try { } finally { break; }\n}\n", []string{"4:27 WSL2002"}, ""},
	{"jumps inside the blocks", "function f(): number {\n    try {\n        for (const x of [1]) { if (x) { continue; } break; }\n        const g = (): number => { return 1; };\n        function h(): number { return 2; }\n        const n: number = g() + h();\n        switch (n) { case 1: break; }\n        l: for (;;) { break l; }\n        b: { break b; }\n    } catch {\n        while (true) { break; }\n    } finally {\n        do { continue; } while (false);\n    }\n    return 0;\n}\n", nil, ""},
	{"empty statement", ";\n", []string{"1:1 WSL2002"}, ""},
	{"truthiness conditions", "const n: number = 1;\nconst s: string = \"\";\nlet o: number | undefined;\nlet os: \"a\" | \"b\" | undefined;\nif (n) {}\nwhile (s) {}\nfor (; o;) {}\nif (os) {}\nif (undefined === o || !o || !s) {}\n", nil, ""},
	{"array conditions", "function f(xs: number[]): void {\n    if (xs) {}\n}\nfunction g(xs: number[]): void {\n    while (xs) {}\n}\nfunction h(xs: number[]): void {\n    for (; xs;) {}\n}\n", []string{"2:9 WSL2002", "5:12 WSL2002", "8:12 WSL2002"}, "an array is always truthy, even when it is empty"},
	{"function condition", "const f = (): number => 1;\nif (f) { f(); }\n", []string{"2:5 WSL2002"}, "A condition of type '() => number' is not supported: a function is always truthy"},
	{"optional array and function conditions", "let xs: number[] | undefined;\nlet f: (() => void) | undefined;\nif (xs) {}\nif (f) { f(); }\nconsole.log(!xs);\n", nil, ""},

	// Expressions and operators.
	{"bitwise and shift", "console.log(1 & 2, 1 >>> 0);\nlet m = 1;\nm <<= 1;\n", nil, ""},
	{"bitwise operands are validated", "const s: string = \"1\";\nlet n = 1;\nn |= s.length;\n", []string{"3:6 WSL2003"}, ""},
	{"logical assignment", "let m = true;\nm &&= false;\nm ||= true;\n", []string{"2:3 WSL2002", "3:3 WSL2002"}, "The logical assignment '&&='"},
	{"nullish coalescing", "const xs: number[] = [];\nconst n = xs[0] ?? 0;\nlet m: number | undefined;\nm ??= n;\n", nil, ""},
	{"?? on a number", "function f(n: number): number { return n ?? 0; }\n", []string{"1:40 WSL2002"}, "'??' on an operand of type 'number' is not supported: the operand cannot be null or undefined here"},
	{"?? on a narrowed variable", "let n: number | undefined = 1;\nconsole.log(n ?? 0);\n", []string{"2:13 WSL2002"}, ""},
	{"??= on a number", "let n = 1;\nn ??= 2;\n", []string{"2:1 WSL2002"}, "'??=' on an operand of type 'number'"},
	{"??= on an element", "const xs: (number | undefined)[] = [];\nxs[0] ??= 1;\n", []string{"2:1 WSL2002"}, "'??=' is supported only on a variable"},
	{"?? of mixed types", "const xs: number[] = [];\nconst v = xs[0] ?? \"none\";\n", nil, ""},
	{"?? of a number and an array", "const xs: number[] = [];\nconst v = xs[0] ?? [1];\n", []string{"2:11 WSL2001"}, "a union of primitive types with object types, arrays or functions is not supported yet"},
	{"comma", "let a = 0;\na = (a++, a);\n", []string{"2:9 WSL2002"}, ""},
	{"conditional", "const q = 1 > 0 ? 1 : 2;\n", nil, ""},
	{"number condition of ?:", "const n: number = 1;\nconst q = n ? 1 : 2;\n", nil, ""},
	{"array condition of ?:", "const xs: number[] = [];\nconst q = xs ? 1 : 2;\n", []string{"2:11 WSL2002"}, "an array is always truthy"},
	{"conditional of mixed types", "let b = false;\nconst v = b ? 1 : \"a\";\n", nil, ""},
	{"conditional of a string and an object", "let b = false;\nconst v = b ? \"a\" : { a: 1 };\n", []string{"2:11 WSL2001"}, "a union of primitive types with object types"},
	{"conditional with a rejected branch", "let b = false;\nconst v = b ? 1 : { ...[1] };\n", []string{"2:21 WSL2002"}, ""},
	{"object literal", "const o = { a: 1 };\n", nil, ""},
	{"null", "let n: number | null = null;\nconst ns: (string | null)[] = [null, \"a\"];\nlet b: boolean | null | undefined = null;\nfunction f(x: number[] | null): number[] | null { return x; }\n", nil, ""},
	{"the type null alone", "let n: null = null;\nconst m = null;\n", []string{"1:8 WSL2001", "2:7 WSL2001"}, "Type 'null' is not supported yet: 'null' is supported only in a union 'T | null'."},
	{"null | undefined alone", "let n: null | undefined;\n", []string{"1:8 WSL2001"}, "Type 'null | undefined' is not supported yet."},
	{"== null", "let n: number | null = null;\nlet s: string | undefined;\nconst xs: number[] = [];\nconsole.log(n == null, s != null, null == xs, (n) == (null));\n", nil, ""},
	{"== between null and a value", "let n: number | null = null;\nconsole.log(n == 1, n != undefined);\n", []string{"2:13 WSL2009", "2:21 WSL2009"}, "or compare with null"},
	{"comparing different types that may be null", "function f(n: number | null, s: string | null | undefined, xs: number[] | null, ys: string[] | null): void {\n    console.log(n === s, xs !== ys, n === null, n === n);\n}\n", []string{"2:17 WSL2002", "2:26 WSL2002"}, "Comparing a value of type 'number | null' with one of type 'string | null | undefined' is not supported yet: they can be equal only where both are null or undefined."},
	{"function compared with null", "let f: (() => void) | null = null;\nconsole.log(f === null, null !== f, f == null);\n", nil, ""},
	{"conditions and ?? with null", "function f(n: number | null, s: string | null | undefined, xs: number[] | null): void {\n    if (n || s || xs || null) {}\n    const m = n ?? 0;\n    const t = s ?? \"d\";\n    const ys: number[] = xs ?? [];\n    n ??= 1;\n}\n", nil, ""},
	{"?? on a non-null value", "function f(n: number | null): number {\n    if (n === null) return 0;\n    return n ?? 1;\n}\n", []string{"3:12 WSL2002"}, "the operand cannot be null or undefined here"},
	{"&& and || with null", "function f(n: number | null, xs: number[] | null, ys: number[] | null | undefined): void {\n    const a = n || 5;\n    const b = xs && xs.length;\n    const c = n && 1;\n    const d = ys && ys.length;\n    const e = ys || [];\n}\n", nil, ""},
	{"conditional typed by its context", "function f(n: number): string | null | undefined {\n    return n > 0 ? \"p\" : n < 0 ? null : undefined;\n}\nconst c = 1 > 0 ? null : undefined;\n", []string{"4:11 WSL2001"}, "Type 'null | undefined' is not supported yet."},
	{"new", "const m = new WeakMap<object, number>();\n", []string{"1:11 WSL2002"}, ""},
	{"errors", "function f(e: Error, m?: string): TypeError | undefined {\n    const r: RangeError[] = [new RangeError(m), new RangeError(undefined)];\n    return e.message === \"\" ? undefined : new TypeError(`${e}: ${e.name}` + r.length);\n}\n", nil, ""},
	{"throw of a union of errors", "function f(b: boolean): void {\n    throw b ? new TypeError(\"t\") : new RangeError(\"r\");\n}\n", nil, ""},
	{"condition on an error", "const e = new Error();\nif (e) {}\n", []string{"2:5 WSL2002"}, "an error is always truthy"},
	{"error that may be undefined in a template", "let e: Error | undefined;\nconsole.log(`${e}`);\n", []string{"2:16 WSL2002"}, "placeholders must be numbers, strings, booleans, mixed unions of these, or errors"},
	{"never results", "function fail(m: string): never {\n    throw new Error(m);\n}\nconst f = (): number => fail(\"x\");\nconst g: (h: (m: string) => never) => void = (h) => h(\"y\");\nconst n: number = [1][0] ?? fail(\"z\");\n", nil, ""},
	{"never as a variable type", "let x: never;\n", []string{"1:8 WSL2001"}, "supported only as the result type of a function"},
	{"Error as a value", "const E = Error;\n", []string{"1:11 WSL2003"}, "supported only in 'new Error(…)'"},
	{"an error type outside the subset", "let s: SyntaxError | undefined;\n", []string{"1:8 WSL2001"}, "Type 'SyntaxError' is not supported yet"},
	{"optional chaining", "let xs: number[] | undefined;\nconsole.log(xs?.length, xs?.map((x) => x), xs?.[0]);\nfunction g(f: (() => void) | null): void {\n    f?.();\n}\n", nil, ""},
	{"optional chain of void used as a value", "let f: (() => void) | undefined;\nconst v = f?.();\n", []string{"2:11 WSL2001"}, ""},
	{"spread", "const xs: number[] = [];\nconst ys = [...xs, 1];\nxs.push(...ys);\nfunction f(a: number, ...b: number[]): void {}\nf(1, ...xs, 2, ...ys);\nconsole.log(...xs, 1);\n", nil, ""},
	{"spread of a string", "const ys = [...\"ab\"];\n", nil, ""},
	{"spread for an optional parameter", "const xs: number[] = [];\nfunction f(a?: number): void {}\nf(...xs);\n", []string{"3:3 WSL2002"}, "only where it fills a rest parameter"},
	{"spread of an unprintable array", "const fs: (() => void)[] = [];\nconsole.log(...fs);\n", []string{"2:16 WSL2003"}, "Printing a value of type '(() => void)[]'"},
	{"spread of a rejected value", "const ys = [...new Array<number>()];\n", []string{"1:16 WSL2002"}, "'new' is supported only for the program's classes and for Map, Set, Error, TypeError and RangeError"},
	{"hole", "const xs = [1, , 2];\n", []string{"1:15 WSL2002"}, ""},
	{"typeof", "let s: string | number = 1;\nconsole.log(typeof 1, typeof s, typeof [s], typeof (() => s));\ntry {} catch (e) { console.log(typeof e); }\n", nil, ""},
	{"typeof type", "let s = 1;\nlet t: typeof s = 2;\n", []string{"2:8 WSL2001"}, "'typeof' types are not supported yet"},
	{"typeof a narrowed catch binding", "try {} catch (e) {\n    if (typeof e === \"string\") console.log(e);\n}\n", []string{"2:44 WSL2002"}, "The catch binding 'e' narrowed to the type 'string' is not supported yet"},
	{"regex and bigint", "const r = /a/;\nconst b = 1n;\n", []string{"1:11 WSL2002", "2:11 WSL2002"}, ""},
	{"tagged template", "const t = String.raw`x`;\n", []string{"1:11 WSL2002"}, ""},
	{"&& and || on numbers and strings", "const n: number = 1;\nconst s: string = \"\";\nlet o: number | undefined;\nconsole.log(n && 2, s || \"x\", o || n, o && n, !n, !s, !o);\n", nil, ""},
	{"&& and || of mixed types", "const n: number = 1;\nconst s: string = \"\";\nconst r = n && s;\nlet b = n > 0;\nconsole.log(b || n);\n", nil, ""},
	{"&& of a number and an array", "const n: number = 1;\nconst xs: number[] = [];\nconst r = n && xs;\n", []string{"3:11 WSL2001"}, "Type '0 | number[]' is not supported yet"},
	{"|| on an operand narrowed to false", "const n: number = 1;\nlet b = false;\nconsole.log(b || n);\n", []string{"3:13 WSL2002"}, "'||' with a left operand of type 'false' is not supported: the checker has concluded that the operand is always falsy here"},
	{"&& on an operand narrowed to truthy", "const one = 1;\nconst s: string = \"\";\nconsole.log(one && s);\n", []string{"3:13 WSL2002"}, "always truthy here"},
	{"|| on a variable narrowed to undefined", "let s: string | undefined = undefined;\nconsole.log(s || \"d\");\nlet o: string | undefined = undefined;\nconsole.log(o || 5);\n", []string{"4:13 WSL2002"}, "'||' with a left operand of type 'undefined'"},
	{"&& of mixed types tested", "const n: number = 1;\nconst s: string = \"\";\nif (n && s) {}\nwhile (!(s || n)) {}\nconst q = (n && s) || (s && n) ? 1 : 2;\n", nil, ""},
	{"&& as a statement", "function v(): void {}\nlet ok = true;\nconst n: number = 1;\nok && v();\nn || v();\n", nil, ""},
	{"|| on an array", "const xs: number[] = [];\nconsole.log((xs || [1]).length);\n", []string{"2:14 WSL2002"}, "an array is always truthy"},
	{"! on an array", "const xs: number[] = [];\nconsole.log(!xs);\n", []string{"2:14 WSL2002"}, "an array is always truthy"},
	{"unary minus on a string", "const s = \"1\";\nconsole.log(-s);\n", []string{"2:13 WSL2002"}, ""},
	{"string comparison", "const a = \"a\";\nconst b: string = \"b\";\nconsole.log(a < \"b\", b >= a, `${a}` <= b, b > \"😀\");\n", nil, ""},
	{"+ with undefined", "const xs: string[] = [];\nconsole.log(\"a\" + xs[0]);\n", []string{"2:13 WSL2002"}, ""},
	{"template placeholder", "const xs: number[] = [];\nconsole.log(`${xs}`);\n", []string{"2:16 WSL2002"}, ""},
	{"mixed array literal", "console.log([1, \"a\"].length);\n", nil, ""},
	{"array literal of a number and an array", "console.log([1, [2]].length);\n", []string{"1:13 WSL2001"}, ""},
	{"tuple from as const", "const t = [1, 2] as const;\nconst e = [] as const;\n", []string{"2:11 WSL2001"}, "an empty tuple is not supported"},

	// Lone surrogates in literal values (WSL-A-0004); a pair written as two
	// escapes is one code point.
	{"lone high surrogate", "console.log(\"\\uD83D\");\n", []string{"1:13 WSL2002"}, `This string literal holds the lone surrogate '\uD83D', which weasel-ts cannot represent: weasel-ts strings are UTF-8 Go strings`},
	{"lone low surrogate", "const s = \"a\\uDE00b\";\n", []string{"1:11 WSL2002"}, `lone surrogate '\uDE00'`},
	{"lone surrogate lower case", "const s = \"\\udfff\";\n", []string{"1:11 WSL2002"}, `lone surrogate '\uDFFF'`},
	{"lone surrogate in braces", "const s = \"\\u{D83D}\";\n", []string{"1:11 WSL2002"}, `lone surrogate '\uD83D'`},
	{"lone surrogates first named", "const s = \"\\uD800!\\uDC00\";\n", []string{"1:11 WSL2002"}, `lone surrogate '\uD800'`},
	{"swapped pair", "const s = \"\\uDE00\\uD83D\";\n", []string{"1:11 WSL2002"}, `lone surrogate '\uDE00'`},
	{"halves concatenated", "const s = \"\\uD83D\" + \"\\uDE00\";\n", []string{"1:11 WSL2002", "1:22 WSL2002"}, ""},
	{"lone surrogate in a no-substitution template", "const s = `\\uD83D`;\n", []string{"1:11 WSL2002"}, `This template literal holds the lone surrogate '\uD83D'`},
	{"lone surrogates in template parts", "const n = 1;\nconsole.log(`a\\uD83D${n}b\\uDC00${n}\\uDBFF`);\n", []string{"2:13 WSL2002", "2:24 WSL2002", "2:35 WSL2002"}, "template literal"},
	{"lone surrogate in a literal type", "const s: \"\\uD800\" = \"\\uD800\";\n", []string{"1:10 WSL2002", "1:21 WSL2002"}, ""},
	{"lone surrogate in a placeholder", "console.log(`${\"\\uD83D\"}`);\n", []string{"1:16 WSL2002"}, ""},
	{"surrogate pairs", "const s = \"\\uD83D\\uDE00\" + \"\\u{1F600}\" + \"\\u{D83D}\\u{DE00}\" + \"\\uD83D\\u{DE00}\" + \"\\ud83d\\ude00\" + \"😀\";\nconst n = 1;\nconsole.log(s, `\\uD83D\\uDE00${n}\\u{1F600}${n}\\uDBFF\\uDFFF`, `\\uD800\\uDC00`, \"\\uD7FF\\uE000\");\n", nil, ""},

	// Library globals and members.
	{"Math.sin", "console.log(Math.sin(1.5));\n", []string{"1:13 WSL2003"}, "'Math.sin' is not supported yet: V8 computes it with its own port of fdlibm, whose results Go's math package does not reproduce exactly, so it needs an exact port of V8's fdlibm."},
	{"Math.cbrt", "console.log(Math.cbrt(8), Math.log(2), Math.atan2(1, 2));\n", []string{"1:13 WSL2003", "1:27 WSL2003", "1:40 WSL2003"}, "'Math.cbrt' is not supported yet: V8 computes it with its own port of fdlibm"},
	{"Math members that are not fdlibm functions", "console.log(Math.fround(1.5), Math.imul(2, 3), Math.clz32(1));\n", []string{"1:13 WSL2003", "1:31 WSL2003", "1:48 WSL2003"}, "'Math.fround' is not supported yet: the supported members of Math are the functions abs, ceil,"},
	{"number functions", "const s: string = \"12\";\nlet n = 2.5;\nconst b = n > 1;\nconst xs: number[] = [1, 2];\nconst r: number | undefined = undefined;\nconsole.log(String(n), String(s), String(b), String(), Number(s), Number(b), Number(n), Number(), parseInt(s), parseInt(s, 16), parseInt(s, r), parseFloat(s), Number.parseInt(s), Number.parseFloat(s));\nconsole.log(n.toString(), b.toString(), s.toString(), n.toFixed(), n.toFixed(2), n.toFixed(r), isNaN(n), isFinite(n), Number.isNaN(n), Number.isFinite(n), Number.isInteger(n), Number.isSafeInteger(n));\nconsole.log(NaN, Infinity, -Infinity, Number.NaN, Number.EPSILON, Number.MAX_SAFE_INTEGER, Number.MIN_SAFE_INTEGER, Number.MAX_VALUE, Number.MIN_VALUE, Number.POSITIVE_INFINITY, Number.NEGATIVE_INFINITY);\nconsole.log(Math.PI, Math.E, Math.LN2, Math.LN10, Math.LOG2E, Math.LOG10E, Math.SQRT2, Math.SQRT1_2, Math.floor(n), Math.ceil(n), Math.trunc(n), Math.round(n), Math.abs(n), Math.sign(n), Math.sqrt(n), Math.pow(n, 2), Math.random(), Math.min(n, 1), Math.max(...xs), Math.hypot(1, ...xs), Math.min());\n", nil, ""},
	{"library functions as values", "const xs: string[] = [\"1\"];\nconsole.log(xs.map(parseInt), xs.map(Number));\nconst f = Math.floor;\nconst g = Number.isNaN;\nconst n = 1.5;\nconst h = n.toFixed;\n", []string{"2:20 WSL2003", "2:38 WSL2003", "3:11 WSL2003", "4:11 WSL2003", "6:11 WSL2003"}, "'parseInt' is supported only when called directly, as in 'parseInt(…)'."},
	{"Math as a value", "const m = Math;\nconsole.log(Number);\n", []string{"1:11 WSL2003", "2:13 WSL2003"}, "'Math' is supported only in member accesses such as 'Math.floor(x)' and 'Math.PI'."},
	{"String and Number of other types", "const xs: number[] = [1];\nconsole.log(String(xs), Number(xs), String(null));\nfunction f(o?: number): number { return Number(o); }\n", []string{"2:20 WSL2003", "2:32 WSL2003", "2:44 WSL2003", "3:48 WSL2003"}, "'String(x)' with an argument of type 'number[]' is not supported yet: it converts a number, a string or a boolean, or a mixed union of these."},
	{"Number predicates of other types", "console.log(Number.isInteger(\"5\"), Number.isNaN(null));\n", []string{"1:30 WSL2003", "1:49 WSL2003"}, "'Number.isInteger' with an argument of type '\"5\"' is not supported yet: it takes a number."},
	{"toString with a radix", "const n = 255;\nconsole.log(n.toString(16));\n", []string{"2:24 WSL2003"}, "'toString' with a radix is not supported yet"},
	{"other members of numbers, booleans and Number", "const n = 1;\nconst b = true;\nconsole.log(n.toPrecision(2), b.valueOf(), Number.prototype);\n", []string{"3:13 WSL2003", "3:31 WSL2003", "3:44 WSL2003"}, "The number property 'toPrecision' is not supported yet: the supported ones are the methods toFixed and toString."},
	{"assigning NaN", "NaN = 1;\n", []string{"1:1 WSL2003"}, ""},
	{"string method", "console.log(\"x\".toUpperCase());\n", []string{"1:13 WSL2003"}, "The string property 'toUpperCase' is not supported yet: the supported ones are the methods endsWith, includes,"},
	{"string methods", "const s: string = \" a,b \";\nconst sep: string = \",\";\nconsole.log(s.includes(\"a\"), s.startsWith(\"a\"), s.endsWith(\"b\"), s.repeat(2), s.replace(\"a\", \"$&\"), s.replaceAll(sep, \"\"), s.replace(\"\", \"-\"), s.replaceAll(sep, sep), s.split(sep), s.trim(), s.trimStart(), s.trimEnd());\nfor (const p of \"a,b\".split(\",\")) { console.log(p.trim().split(\" \").join()); }\n", nil, ""},
	{"string method depending on the encoding", "const s: string = \"abc\";\nconsole.log(s.slice(1), s.indexOf(\"b\"), \"x\".padStart(3), s.at(0), s.charCodeAt(0));\n", []string{"2:13 WSL2003", "2:25 WSL2003", "2:41 WSL2003", "2:58 WSL2003", "2:67 WSL2003"}, "The string method 'slice' is not available: weasel-ts strings are UTF-8 Go strings"},
	{"string method as a value", "const s: string = \"abc\";\nconst f = s.trim;\n", []string{"2:11 WSL2003"}, "'trim' is supported only when called directly"},
	{"string search position", "const s: string = \"abc\";\nconsole.log(s.includes(\"b\", 1), s.startsWith(\"b\", 1), s.endsWith(\"b\", 2));\n", []string{"2:29 WSL2003", "2:51 WSL2003", "2:71 WSL2003"}, "The position argument of 'includes' is not available: it counts UTF-16 code units"},
	{"split with an empty separator", "const s: string = \"abc\";\nconst e = \"\";\nconsole.log(s.split(\"\"), s.split(e), s.split(``));\n", []string{"3:21 WSL2003", "3:34 WSL2003", "3:46 WSL2003"}, "'split' with an empty separator is not available"},
	{"split with a limit", "const s: string = \"a,b\";\nconsole.log(s.split(\",\", 1));\n", []string{"2:26 WSL2003"}, "The 'limit' argument of 'split' is not supported yet"},
	{"replaceAll with an empty pattern", "const s: string = \"abc\";\nconsole.log(s.replaceAll(\"\", \"-\"), s.replace(\"\", \"-\"));\n", []string{"2:26 WSL2003"}, "'replaceAll' with an empty search string is not available"},
	{"replace with a function", "const s: string = \"abc\";\nconsole.log(s.replace(\"b\", (m) => m), s.replaceAll(\"b\", () => \"x\"));\n", []string{"2:28 WSL2003", "2:57 WSL2003"}, "A replacement of type '(m: string) => string' is not supported yet: 'replace' takes a replacement string, not a function."},
	{"string method with a spread argument", "const s: string = \"abc\";\nconst xs: [string] = [\"b\"];\nconsole.log(s.includes(...xs));\n", []string{"3:24 WSL2003"}, ""},
	{"string length", "const s: string = \"abc\";\nconsole.log(s.length);\n", []string{"2:13 WSL2003"}, "The string property 'length' is not available: weasel-ts strings are UTF-8 Go strings"},
	{"string literal length", "console.log(\"abc\".length);\n", []string{"1:13 WSL2003"}, "The string property 'length' is not available"},
	{"literal-typed string length", "const s: \"a\" | \"b\" = \"a\";\nconsole.log(s.length);\n", []string{"2:13 WSL2003"}, "The string property 'length'"},
	{"template literal length", "const n = 1;\nconsole.log(`a${n}`.length, `b`.length);\n", []string{"2:13 WSL2003", "2:29 WSL2003"}, "The string property 'length'"},
	{"template literal type length", "function f(s: `a${number}`): void { console.log(s.length); }\n", []string{"1:15 WSL2001", "1:49 WSL2003"}, ""},
	{"string length as an index", "const xs: number[] = [];\nconst s = \"abc\";\nconsole.log(xs[s.length]);\n", []string{"3:16 WSL2003"}, ""},
	{"string index", "const s: string = \"abc\";\nconsole.log(s[0]);\n", []string{"2:13 WSL2003"}, "Indexing a string is not available: weasel-ts strings are UTF-8 Go strings"},
	{"string literal index", "console.log(\"abc\"[1]);\n", []string{"1:13 WSL2003"}, "Indexing a string is not available"},
	{"template literal index", "const n = 1;\nconsole.log(`a${n}`[0]);\n", []string{"2:13 WSL2003"}, "Indexing a string is not available"},
	{"string index in a loop", "const s = \"abc\";\nfor (let i = 0; i < 3; i++) { console.log(s[i]); }\n", []string{"2:43 WSL2003"}, "Indexing a string"},
	{"string array index and length", "const ss: string[] = [\"ab\"];\nconst first = ss[0];\nconsole.log(ss.length, first);\n", nil, ""},
	{"array method", "const xs: number[] = [];\nconst ys = xs.flatMap((x) => [x, x]);\n", []string{"2:12 WSL2003"}, "The array property 'flatMap' is not supported yet: the supported ones are length and the methods at,"},
	{"array methods", "const xs: number[] = [3, 1];\nconst ys = xs.map((x, i) => `${x}${i}`).filter((s) => s !== \"\").sort();\nconsole.log(ys.join(), xs.reduce((a, x) => a + x, 0), xs.at(-1), xs.find((x) => x > 1), xs.indexOf(1), xs.slice(1), xs.splice(0, 1, 5), xs.concat(xs, 1));\nxs.forEach((x) => console.log(x));\n", nil, ""},
	{"map as a value", "const xs: number[] = [];\nconst m = xs.map;\n", []string{"2:11 WSL2003"}, "'map' is supported only when called directly"},
	{"reduce without an initial value", "const xs: number[] = [1];\nconsole.log(xs.reduce((a, x) => a + x), xs.reduce((a: number, x: number) => a * x));\n", nil, ""},
	{"thisArg", "const xs: number[] = [1];\nxs.forEach((x) => console.log(x), xs);\n", []string{"2:35 WSL2003"}, "The 'thisArg' argument of 'forEach'"},
	{"spread into concat", "const xs: number[] = [1];\nconst ys = xs.concat(...[xs]);\n", []string{"2:22 WSL2003"}, "A spread argument to 'concat'"},
	{"spread into unshift and splice", "const xs: number[] = [1];\nxs.unshift(...xs);\nxs.splice(0, 0, ...xs);\n", nil, ""},
	{"indexOf of a function", "const fs: (() => void)[] = [];\nconsole.log(fs.indexOf(() => {}));\n", []string{"2:13 WSL2003"}, "'indexOf' on an array of functions"},
	{"join of functions", "const fs: (() => void)[] = [];\nconsole.log(fs.join());\n", []string{"2:13 WSL2003"}, "'join' on an array of type '(() => void)[]'"},
	{"sort of functions", "const fs: (() => void)[] = [];\nfs.sort();\nfs.sort((a, b) => 0);\n", []string{"2:1 WSL2003"}, "'sort' on an array"},
	{"predicate returning an array", "const xs: number[] = [];\nconsole.log(xs.filter((x) => [x]));\n", []string{"2:23 WSL2003"}, "A predicate of 'filter' that returns 'number[]'"},
	{"predicate returning a number", "const xs: number[] = [];\nconsole.log(xs.filter((x) => x % 2), xs.some((x) => x));\n", nil, ""},
	{"map to void", "const xs: number[] = [];\nxs.map((x) => console.log(x));\n", []string{"2:1 WSL2001"}, ""},
	{"concat of an element to an array of arrays", "const xs: number[][] = [];\nconst ys = xs.concat([1], [[2]]);\n", []string{"2:22 WSL2003"}, "'concat' of a single element"},
	{"concat of another element type", "const xs: (number | undefined)[] = [];\nconst ys: number[] = [1];\nconst zs = xs.concat(ys);\n", []string{"3:22 WSL2003"}, "'concat' of an array of type 'number[]'"},
	{"global function", "console.log(encodeURIComponent(\"1\"));\n", []string{"1:13 WSL2003"}, "The global 'encodeURIComponent'"},
	{"global value", "console.log(globalThis);\n", []string{"1:13 WSL2003"}, ""},
	{"console.info", "console.info(1);\n", []string{"1:1 WSL2003"}, ""},
	{"console as a value", "const c = console;\n", []string{"1:11 WSL2003"}, ""},
	{"console.log as a value", "const l = console.log;\n", []string{"1:7 WSL2004", "1:11 WSL2003"}, ""},
	{"push as a value", "const xs: number[] = [];\nconst p = xs.push;\n", []string{"2:11 WSL2003"}, ""},
	{"length assignment", "const xs: number[] = [];\nxs.length = 0;\n", []string{"2:1 WSL2003"}, ""},
	{"length increment", "const xs: number[] = [];\nxs.length++;\n", []string{"2:1 WSL2003"}, ""},
	{"length assignment in parentheses", "const xs: number[] = [];\n(xs.length) = 1;\n", []string{"2:2 WSL2003"}, ""},
	{"optional element access", "function f(xs: number[] | null, s: string | undefined): void {\n    console.log(xs?.[0], s?.[0]);\n}\n", []string{"2:26 WSL2003"}, ""},
	{"arguments", "function f(): number { return arguments.length; }\n", []string{"1:31 WSL2003"}, "'arguments.length'"},
	{"printing a function or undefined", "const fs: (() => void)[] = [];\nconsole.log(fs[0]);\n", []string{"2:13 WSL2003"}, ""},
	{"printing an array", "const xs: (number | null)[][] = [];\nlet ys: string[] | null | undefined;\nconsole.log(xs, ys, [true], null);\n", nil, ""},
	{"printing an array of functions", "const fs: (() => void)[] = [];\nconsole.log(fs);\n", []string{"2:13 WSL2003"}, "Printing a value of type '(() => void)[]' is not supported yet: console.log and console.error print numbers, strings, booleans, null and undefined, and arrays and objects of these (not functions or errors inside them)."},
	{"string-keyed index", "const xs: number[] = [];\nconsole.log(xs[\"length\"]);\n", []string{"2:16 WSL2002"}, ""},

	// Types.
	{"unknown", "let k: unknown;\n", []string{"1:8 WSL2001"}, "The type 'unknown' is supported only as the type of a catch binding"},
	{"tuple types", "let t: [number, string];\nlet u: readonly [a: number, b: [string]] | undefined;\ntype R = [number, R | null];\nlet r: R;\n", nil, ""},
	{"tuple type with a rest element", "let t: [number, ...string[]];\n", []string{"1:8 WSL2001"}, "rest elements in tuple types are not supported yet"},
	{"tuple type with an unsupported element", "let t: [a: number, b: WeakMap<object, number>];\n", []string{"1:23 WSL2001"}, "Type 'WeakMap<object, number>'"},
	{"map and set", "const m = new Map<string, number>([[\"a\", 1]]);\nconst s: Set<number> = new Set();\nm.set(\"b\", 2).delete(\"a\");\nfor (const [k, v] of m) s.add(v);\ns.union(new Set([1])).forEach((v, k, all) => { console.log(all, m.size); });\n", nil, ""},
	{"new Map without a type", "const m = new Map();\nm.set(1, 2);\n", []string{"1:7 WSL2004"}, "The type of variable 'm' is 'Map<any, any>'"},
	{"new Set without a type, as an argument", "console.log(new Set());\n", []string{"1:13 WSL2001"}, "Type 'Set<unknown>' is not supported yet because of 'unknown'"},
	{"map with function keys", "let m: Map<() => void, number>;\n", []string{"1:8 WSL2001"}, "the keys of a Map may not be '() => void': weasel-ts cannot compare functions"},
	{"unsupported type in a map", "let m: Map<string, WeakMap<object, number>>;\n", []string{"1:20 WSL2001"}, "Type 'WeakMap<object, number>'"},
	{"map iterators", "const m = new Map([[1, 2]]);\nm.keys();\nfor (const k of m.values()) {}\n", []string{"2:1 WSL2001"}, "it can only be consumed at once, by 'for…of', a spread, 'Array.from', 'new Map', 'new Set' or 'Object.fromEntries'. Make an array of its values instead, with 'Array.from(m.keys())'"},
	{"iterating a set without a type", "for (const x of new Set([1]).union(new Set())) {}\n", []string{"1:17 WSL2001"}, "Set<unknown>"},
	{"condition on a set", "const s = new Set([1]);\nif (s) {}\n", []string{"2:5 WSL2002"}, "a Map or a Set is always truthy, even when it is empty"},
	{"map method as a value", "const m = new Map([[1, 2]]);\nconst g = m.get;\n", []string{"2:11 WSL2003"}, "'get' is supported only when called directly"},
	{"set method of a map", "const s = new Set([1]);\ns.union(new Map([[1, 2]]));\n", []string{"2:9 WSL2003"}, "the argument must be a Set"},
	{"new Map of a map", "const m = new Map([[1, 2]]);\nnew Map(m);\nnew Set(m.keys());\n", nil, ""},
	{"iterator in a conditional operand", "const m = new Map([[1, 2]]);\nfor (const k of m.size > 1 ? m.keys() : m.values()) {}\n", []string{"2:30 WSL2001", "2:41 WSL2001"}, "Array.from(m.keys())"},
	{"iterator helper", "const xs = [1];\nfor (const x of xs.values().map((x) => x)) {}\n", []string{"2:17 WSL2001"}, "Array.from(xs.values())"},
	{"iterator type", "function f(it: Iterable<number>): void {}\n", []string{"1:16 WSL2001"}, "an iterator is not a value in weasel-ts"},
	{"set pattern", "const [a] = new Set([1]);\n", []string{"1:7 WSL2001"}, "Array.from(…)"},
	{"Array.from of a length", "Array.from({ length: 2 }, (_, i) => i);\nArray.from({ length: 2 }, (x) => x);\nArray.from({ length: 2 });\n", []string{"2:28 WSL2003", "3:1 WSL2003"}, "it is always undefined, whatever its type says"},
	{"the program's own Map", "class Map { a = 1; }\nconst m = new Map();\nconsole.log(m.a);\nexport const x = m;\n", nil, ""},
	{"union of tuple types", "let t: [number] | readonly [x: number];\nlet u: [number] | [string];\n", []string{"2:8 WSL2001"}, "a union of tuple types with different elements"},
	{"tuple length and elements", "const t: [number, string] = [1, \"a\"];\nt[0] += t.length;\nconst b = t[(1)];\nconst same = t === t;\n", nil, ""},
	{"tuple index", "const t: [number, number] = [1, 2];\nlet i = 0;\nconst x = t[i];\nt[i] = 1;\n", []string{"3:13 WSL2001", "4:3 WSL2001"}, "the index must be a number literal, as in 't[0]'. Destructure the tuple instead"},
	{"array method on a tuple", "const t: [number, number] = [1, 2];\nconst x = t.map((n) => n);\n", []string{"2:11 WSL2003"}, "The array method 'map' on a tuple of type '[number, number]' is not supported yet: weasel-ts represents a tuple by a Go struct, not by an array. Destructure it"},
	{"object type", "let o: { a: number };\n", nil, ""},
	{"object type with an unsupported property", "let o: { a: WeakMap<object, number> };\n", []string{"1:13 WSL2001"}, ""},
	{"ReadonlyArray", "let r: ReadonlyArray<number> = [];\n", []string{"1:8 WSL2001"}, ""},
	{"union of primitives", "let u: number | string | boolean | null | undefined = 1;\nconst v: (\"a\" | 1)[] = [];\n", nil, ""},
	{"union of a primitive and an array", "let u: number | number[] = 1;\n", []string{"1:8 WSL2001"}, "Type 'number | number[]' is not supported yet: a union of primitive types with object types, arrays or functions is not supported yet"},
	{"comparison and switch with a mixed union", "function f(u: number | string, n: number, o: string | undefined): void {\n    switch (u) { case 1: case \"a\": case n: break; }\n    console.log(u === n, o === u, u !== \"x\");\n}\n", nil, ""},
	{"mixed union in an ordering comparison", "function f(u: number | string): boolean { return typeof u === \"number\" && u < 1; }\nfunction g(u: number | string): number { return -u; }\n", []string{"2:49 WSL2002"}, "it takes numbers only"},
	{"generic function type", "let g: <T>(x: T) => T;\n", []string{"1:8 WSL2001"}, ""},
	{"keyof", "let k: keyof number[];\n", []string{"1:8 WSL2001"}, ""},

	// Unions of object types (WSL-T-0038).
	{"discriminated union", "type S = { k: \"a\"; x: number } | { k: \"b\"; y: string };\nfunction f(s: S): number {\n    switch (s.k) {\n        case \"a\": return s.x;\n        case \"b\": return 0;\n        default: { const n: never = s; return n; }\n    }\n}\n", nil, ""},
	{"union of classes", "class A { m(): number { return 1; } }\nclass B { m(): number { return 2; } }\nfunction f(u: A | B): number { return u instanceof A ? u.m() : u.m() + 1; }\n", nil, ""},
	{"assertNever", "function assertNever(x: never): never { throw new Error(\"bad \" + x + `${x}`); }\n", nil, ""},
	{"never variable without initializer", "let n: never;\n", []string{"1:8 WSL2001"}, "The type 'never' is supported only"},
	{"discriminants of different types", "type S = { k: \"a\" } | { k: 1 };\n", []string{"1:6 WSL2001"}, "disagree on the type of the discriminant 'k'"},
	{"discriminants that overlap", "type S = { k: \"a\"; x: number } | { k: \"a\"; y: number };\n", []string{"1:6 WSL2001"}, "the same value \"a\" of the discriminant 'k'"},
	{"in on a union of shapes", "type S = { a: number } | { b?: string };\nfunction f(s: S): boolean { return \"a\" in s || \"b\" in s; }\n", nil, ""},
	{"in without the property", "function f(s: { a: number }): boolean { return \"b\" in s; }\n", []string{"1:48 WSL2002"}, "intersection"},
	{"in on classes", "class A { a = 1; }\nclass B { b = 1; }\nfunction f(s: A | B): boolean { return \"a\" in s; }\n", []string{"3:40 WSL2002"}, "'in' on a value of type 'A | B'"},
	{"in with a variable", "function f(s: { a: number }, k: string): boolean { return k in s; }\n", []string{"1:59 WSL2002"}, "string literal"},
	{"assigning through a union", "type S = { k: \"a\"; x: number } | { k: \"b\"; x: number };\nfunction f(s: S): void { s.x = 1; }\n", []string{"2:26 WSL2002"}, "Assigning the property 'x'"},
	{"reading a mixed property", "type S = { k: \"a\"; x: number } | { k: \"b\"; x: string };\nfunction f(s: S) { return s.x; }\n", nil, ""},
}

func TestReject(t *testing.T) {
	for _, tt := range rejectCases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ds := validate(t, tt.src)
			if got := short(ds); !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q:\n%s\nsource:\n%s", got, tt.want, diag.FormatAll(ds), tt.src)
			}
			if tt.msg != "" && (len(ds) == 0 || !strings.Contains(ds[0].Message, tt.msg)) {
				t.Errorf("want the first message to contain %q:\n%s", tt.msg, diag.FormatAll(ds))
			}
		})
	}
}

// TestAllViolationsSorted checks that every violation of a file is reported,
// in position order, although the walk finds them in another order (a
// function's result type is checked after its body).
func TestAllViolationsSorted(t *testing.T) {
	t.Parallel()
	src := `function f(s: string) {
    var x = 1;
    return JSON.parse(s);
}
enum E { A }
console.log(Math.sin(1.5), void 1);
const n: number = (1 as number)!;
`
	ds := validate(t, src)
	want := []string{"1:10 WSL2004", "2:5 WSL2002", "3:12 WSL2003", "5:6 WSL2002", "6:13 WSL2003", "6:28 WSL2002", "7:19 WSL2008", "7:20 WSL2007"}
	if got := short(ds); !slices.Equal(got, want) {
		t.Errorf("got %q, want %q:\n%s", got, want, diag.FormatAll(ds))
	}
	for _, d := range ds {
		if !strings.HasSuffix(d.File, "/main.wsl.ts") || d.Category != diag.Error {
			t.Errorf("unexpected file or category: %s", diag.Format(d))
		}
		if _, ok := diag.Lookup(d.Code); !ok {
			t.Errorf("unregistered code %s", d.Code)
		}
	}
}
