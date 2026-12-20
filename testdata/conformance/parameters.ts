// Optional parameters (x?: T) and parameters with default values (x = e):
// arguments left out, passed, and passed as undefined; defaults evaluated in
// the callee at each call that needs one, left to right, using earlier
// parameters; function types with optional parameters, and functions passed
// where a function type with fewer parameters or no result is expected.

// Optional parameters: left out, passed, and passed as undefined.
function greet(name: string, greeting?: string): string {
    if (greeting === undefined) {
        return "Hello, " + name;
    }
    return greeting + ", " + name;
}
console.log(greet("Ada"), greet("Ada", "Hi"), greet("Ada", undefined), greet("Ada", ""));

function describe(n?: number, flag?: boolean, xs?: number[], cb?: (x: number) => number): string {
    return (n === undefined ? "no n" : "n=" + n) + " " +
        (flag === undefined ? "no flag" : "flag=" + flag) + " " +
        (xs === undefined ? "no xs" : "xs=" + xs.length) + " " +
        (cb === undefined ? "no cb" : "cb=" + cb(2));
}
console.log(describe());
console.log(describe(0, false, [], (x) => x * 3));
console.log(describe(undefined, undefined, undefined, undefined));
console.log(describe(-0, true));

// Truthiness and ?? on optional parameters.
function label(s?: string): string {
    return s || "(empty)";
}
console.log(label(), label(""), label("x"));
function scale(x: number, factor?: number): number {
    return x * (factor ?? 2);
}
console.log(scale(3), scale(3, 0), scale(3, undefined), scale(3, 10));

// An optional parameter that may also be null keeps null and undefined apart.
function kind(v?: number | null): string {
    if (v === undefined) return "undefined";
    if (v === null) return "null";
    return "number " + v;
}
console.log(kind(), kind(undefined), kind(null), kind(4));

// Defaults: evaluated only when the argument is undefined (null is a value),
// at each call, left to right, after the earlier parameters.
let calls = 0;
function tick(label: string): number {
    calls++;
    console.log("default", label, "evaluated, call", calls);
    return calls * 100;
}
function defaults(a: number, b: number = a * 2, c: number = tick("c"), d: string = "d" + (a + b)): string {
    return `a=${a} b=${b} c=${c} d=${d}`;
}
console.log(defaults(1));
console.log(defaults(1, undefined, undefined));
console.log(defaults(1, 5));
console.log(defaults(1, 5, 7, "x"));
console.log(defaults(2, undefined, 3));
console.log("calls", calls);

// null does not select the default.
function orNull(x: number | null = 5): string {
    return x === null ? "null" : "x=" + x;
}
console.log(orNull(), orNull(undefined), orNull(null), orNull(0));
function maybeDefault(x: number | undefined = 7): number | undefined {
    return x;
}
console.log(maybeDefault(), maybeDefault(undefined), maybeDefault(1));

// A default before a required parameter: pass undefined to get it.
function middle(a: number = 10, b: number): number {
    return a + b;
}
console.log(middle(undefined, 1), middle(1, 1));

// Defaults of every representation: strings, booleans, arrays, functions,
// and a default that is a conditional.
function many(
    s: string = "str",
    t: boolean = !s,
    xs: number[] = [s === "str" ? 1 : 2],
    f: (x: number) => number = (x) => x + xs.length,
    pick: string = t ? "yes" : s || "empty",
): string {
    return `${s},${t},${xs.length},${f(10)},${pick}`;
}
console.log(many());
console.log(many(""));
console.log(many("other", true, [1, 2, 3], (x) => -x, "given"));

// A default array is new at each call.
function collect(x: number, into: number[] = []): number[] {
    into.push(x);
    return into;
}
const first = collect(1);
const second = collect(2);
first.push(10);
console.log(first, second);
const shared: number[] = [];
collect(3, shared);
collect(4, shared);
console.log(shared);

// Parameters with defaults can be assigned, and closures (in defaults too)
// see the parameter's current value.
function closures(a: number, b: number = a + 1, get: () => number = () => a + b): number {
    a = 100;
    b++;
    return get();
}
console.log(closures(1), closures(1, 1), closures(1, 1, () => -1));

// A default that is never read is still evaluated.
function unread(a: number, b: number = tick("unread")): number {
    return a;
}
console.log(unread(1), unread(2, 3));

// Arrow functions with optional and default parameters.
const add = (a: number, b: number = 1, c?: number): number => a + b + (c ?? 0);
console.log(add(1), add(1, 2), add(1, 2, 3), add(1, undefined, 3));
const join = (sep: string = ", ", ...parts: string[]): string => {
    let out = "";
    for (const p of parts) out = out === "" ? p : out + sep + p;
    return `[${out}]`;
};
console.log(join(), join(undefined, "a", "b"), join("-", "a", "b", "c"));

// Function types with optional parameters, called with and without the
// argument, through variables and parameters.
const opt: (a: number, b?: number) => number = (a, b) => a + (b ?? 100);
console.log(opt(1), opt(1, 2), opt(1, undefined));
function callTwice(f: (x: number, y?: string) => string): string {
    return f(1) + " " + f(2, "two");
}
console.log(callTwice((x, y) => x + ":" + (y ?? "none")));
console.log(callTwice((x, y = "dflt") => x + ":" + y));
function cbOrNot(cb?: (msg: string) => void): void {
    if (cb) cb("called");
    else console.log("no callback");
}
cbOrNot();
cbOrNot((m) => console.log(m));

// A function with optional parameters or a result where the function type has
// fewer parameters or no result: it gets an adapter.
function inc(x: number, by: number = 1): number {
    return x + by;
}
function apply(g: (x: number) => number): number {
    return g(10);
}
console.log(apply(inc), apply((x) => inc(x, 5)));
function logged(x: number, tag?: string): number {
    console.log(tag ?? "untagged", x);
    return x;
}
const asVoid: (x: number) => void = logged;
asVoid(5);
let current: (x: number, y?: number) => number = (x, y) => x + (y ?? 1);
const snapshot: (x: number) => number = current;
current = (x) => x * 100;
console.log(snapshot(2), current(2));
let maybe: ((x: number, y?: number) => number) | undefined;
const none: ((x: number) => number) | undefined = maybe;
console.log(none === undefined);
function eachTwo(f: (x: number, i: number) => void): void {
    f(7, 0);
    f(8, 1);
}
eachTwo((x) => console.log("x", x));
function shout(x: number, loud: boolean = false): number {
    console.log(loud ? "LOUD" : "quiet", x);
    return x;
}
eachTwo((x, i) => shout(x, i > 0));
const quiet: (x: number) => void = shout;
quiet(9);
function giveCallback(use: (f: (n: number) => void) => void): void {
    use((n) => console.log("n", n));
}
function useOptional(f: (n: number, m?: number) => void): void {
    f(4);
    f(5, 6);
}
giveCallback(useOptional);
