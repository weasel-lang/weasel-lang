// Type annotations: primitives, literal types, unions with undefined,
// parenthesized, array and function types.
let n: number = 1;
let s: string = "s";
let b: boolean = true;
const one: 1 = 1;
const dir: "up" | "down" = "down";
const neg: -1 = -1;
const yes: true = true;
const digits: (1 | 2 | 3)[] = [1, 2];
let paren: (number) = 3;
let texts: (string | undefined)[] = ["a", undefined];
console.log(n, s, b, one, dir, neg, yes, digits.length, paren, texts[1], texts.length);

// Function types, including void results and optional function values.
let check: (a: number, b: string) => boolean = (a, b) => b === "x" + a;
let report: () => void = () => {
    console.log("report");
};
let maybeFn: ((x: number) => number) | undefined;
console.log(check(1, "x1"), check(2, "x1"), maybeFn === undefined);
report();
maybeFn = (x) => x * 2;
if (maybeFn !== undefined) console.log(maybeFn(4));
function id(x: number): number {
    return x;
}
const typed: (x: number) => number = id;
console.log(typed(9));
function run(f: () => void): void {
    f();
}
run(report);
run(() => console.log("inline"));

// Unions with undefined of every primitive.
let word: "a" | "b" | undefined = "a";
let flag: boolean | undefined;
let num: number | undefined = 2;
console.log(word, flag, num);
flag = false;
console.log(flag);
function show(x: string | undefined, y: boolean | undefined, z: number | undefined): void {
    console.log(x, y, z);
}
show(undefined, undefined, undefined);
show("x", true, 0);

// Arrays of every element type.
const matrix: number[][] = [[1], [2, 3]];
const bools: boolean[] = [true];
const callbacks: Array<() => string> = [() => "cb"];
const cb = callbacks[0];
if (cb !== undefined) console.log(cb());
console.log(matrix.length, bools.length);

// Inferred types: a function's result, a variable's type.
function pair(a: number, b: number) {
    return [a, b];
}
function nothingToReturn() {}
const p = pair(1, 2);
nothingToReturn();
console.log(p.length, p[1]);
