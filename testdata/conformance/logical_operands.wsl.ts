// '&&' and '||' return an operand, as in JavaScript: a || b is a if a is
// truthy, else b; a && b is a if a is falsy, else b. b is evaluated only
// when it is returned.
let calls = 0;
function str(s: string): string {
    calls++;
    console.log("str", "[" + s + "]");
    return s;
}
function num(n: number): number {
    calls++;
    console.log("num", n);
    return n;
}
function opt(n: number | undefined): number | undefined {
    calls++;
    console.log("opt", n);
    return n;
}

// Defaults with side effects in the right operand.
const strings: string[] = ["", "0", " ", "name"];
for (const s of strings) {
    console.log("||", "[" + (s || str("anonymous")) + "]", "&&", "[" + (s && str("second")) + "]");
}
const nan = 0 / 0;
const numbers: number[] = [0, -0, nan, -1, 1 / 0, 2];
for (const n of numbers) {
    console.log("||", n || num(7), "&&", n && num(8));
}
console.log(calls);

// The left operand is evaluated once.
console.log(str("") || str("b"), str("a") || str("b"), str("") && str("c"), str("a") && str("c"));
console.log(num(0) || num(1), num(3) || num(4), num(nan) && num(5), num(6) && num(7));

// Declarations, assignments, returns and arrow bodies.
function greet(name: string): string {
    return "hello " + (name || "stranger");
}
function pick(a: string, b: string): string {
    return a || b;
}
const both = (a: number, b: number): number => a && b;
console.log(greet(""), greet("Ada"), pick("", "b"), pick("a", "b"), both(0, 1), both(2, 3), both(nan, 1));
let title = "";
title = title || "untitled";
console.log(title);
title = title && str("renamed");
console.log(title);
const nickname = title || str("unused");
console.log(nickname);

// Chains.
const empty: string = "";
const zero: number = 0;
const label0: string = "";
console.log(empty || label0 || "last", empty || "first" || str("unused"), title && "x" && "y");
console.log((empty && "a") || "b", (title || "a") && "c", zero || (zero && 5) || 6, zero || nan || -0);

// Mixed optional and non-optional operands: the result has the type the
// checker gives it.
const optionals: (number | undefined)[] = [undefined, 0, nan, 4];
for (const o of optionals) {
    const orNumber: number = o || 10;
    const orOptional: number | undefined = o || opt(undefined);
    const andNumber: number | undefined = o && 20;
    const numberOr: number | undefined = zero || o;
    console.log(orNumber, orOptional, andNumber, numberOr, o || num(30), o && num(40));
}
const maybeNames: (string | undefined)[] = [undefined, "", "Grace"];
for (const m of maybeNames) {
    const shown = m || "nobody";
    const length: string | undefined = m && m + "!";
    console.log(shown, length, (m || "x") + ((m && "y") || "-"));
}
const flags: (boolean | undefined)[] = [undefined, false, true];
for (const f of flags) {
    const set: boolean = f || false;
    const kept: boolean | undefined = f && true;
    console.log(set, kept);
}

// Arrays and functions that may be undefined.
function sizes(xs: number[] | undefined): number {
    const list = xs || [];
    return list.length;
}
function lengthOf(xs: number[] | undefined): number | undefined {
    return xs && xs.length;
}
function apply(f: ((n: number) => number) | undefined, n: number): number {
    const g = f || ((x: number): number => x);
    return g(n);
}
console.log(sizes(undefined), sizes([1, 2]), lengthOf(undefined), lengthOf([1]), apply(undefined, 3), apply((x) => x * 2, 3));

// Statements: the right operand runs only when the left one does not decide.
let ready = calls > 0;
const label = "";
ready && console.log("ready");
label || console.log("no label");
label && console.log("not printed");
num(0) || num(1);
num(2) && num(3);
str("s") || str("not called");
ready = false;
ready && console.log("not printed");

// As arguments and operands, in order with the other operands.
let k = 0;
function bump(): number {
    k++;
    return k;
}
console.log(k || bump(), k, (k && bump()) + bump(), k);
console.log(calls);

// Assigning an optional variable from itself, and assignments as values.
let o: number | undefined = calls > 1000 ? 1 : undefined;
o = o || 5;
console.log(o);
o = o && 0;
console.log(o);
o = o || undefined;
console.log(o);
let t = "";
console.log((t = t || "assigned") + "!", t);
let cb: (() => void) | undefined;
cb && cb();
function setCallback(f: (() => void) | undefined): void {
    cb = f;
}
setCallback(() => console.log("callback"));
cb && cb();
const count: number | undefined = cb && 1;
console.log(count);

// Inside conditionals, loops and other operators.
const pickName = (first: string, last: string): string => (first || last ? first || last : "?");
console.log(pickName("", ""), pickName("", "L"), pickName("F", "L"));
for (let i = zero || 2; i; i--) {
    console.log("i", i, i && i * 10);
}
const parts: string[] = ["", "b", ""];
let joined = "";
for (const p of parts) {
    joined += p || "_";
}
console.log(joined, (zero || 3) * 2, (title || "x") === "renamed", o ?? (zero || 9));
