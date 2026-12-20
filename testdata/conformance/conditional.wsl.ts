// The conditional operator c ? a : b, with a boolean condition: only the
// chosen branch is evaluated.

let calls = 0;
function note(label: string, n: number): number {
    calls++;
    console.log("evaluated", label);
    return n;
}

// As a value, in a call: one branch only.
const big = 10;
console.log(big > 5 ? note("then", 1) : note("else", 2));
console.log(big < 5 ? note("then", 1) : note("else", 2), calls);

// Nested conditionals, both ways round.
function grade(score: number): string {
    return score >= 90 ? "A" : score >= 80 ? "B" : score >= 70 ? "C" : "F";
}
console.log(grade(95), grade(85), grade(75), grade(10));
function sign(x: number): number {
    return x >= 0 ? (x === 0 ? 0 : 1) : -1;
}
console.log(sign(-3), sign(0), sign(7));
const a = 3, b = 9, c = 5;
const largest = a > b ? (a > c ? a : c) : b > c ? b : c;
console.log("largest", largest);

// As a statement: the branches are evaluated for their effects.
let hits = 0;
let misses = 0;
for (let i = 0; i < 5; i++) {
    i % 2 === 0 ? hits++ : misses++;
}
console.log(hits, misses);
big > 0 ? console.log("positive") : console.log("not positive");

// Declarations and assignments.
let label = big > 5 ? "big" : "small";
console.log(label);
label = big > 50 ? "huge" : big > 5 ? "big" : "small";
console.log(label);
let unread = big > 5 ? 1 : 2;
unread = 3;

// Branches of different representations: the result has the checker's type.
const maybe: number | undefined = big > 5 ? big * 2 : undefined;
const none: number | undefined = big > 50 ? big : undefined;
console.log(maybe, none);
function half(x: number): number | undefined {
    return x % 2 === 0 ? x / 2 : undefined;
}
console.log(half(8), half(7));
const flag: boolean = big > 5 ? true : false;
console.log(flag, `${big > 5 ? "yes" : "no"}`, "n=" + (big > 5 ? big : -big));

// Narrowing: the branches see the condition's narrowing.
function orZero(x: number | undefined): number {
    return x !== undefined ? x : 0;
}
console.log(orZero(4), orZero(undefined));
const xs: number[] = [10, 20];
const first = xs[0];
console.log(first === undefined ? -1 : first + 1, xs[7] === undefined ? "missing" : "present");

// Arrays and functions as branches.
const empty = big > 50;
const ys: number[] = empty ? [] : [1, 2, 3];
console.log(ys.length, (empty ? [4] : [5, 6]).length);
const double = (x: number): number => x * 2;
const triple = (x: number): number => x * 3;
const op = big > 5 ? double : triple;
console.log(op(7), (big < 5 ? double : triple)(7));
const pick = (useDouble: boolean): ((x: number) => number) => useDouble ? double : (x) => x + 100;
console.log(pick(true)(1), pick(false)(1));
function apply(f: (x: number) => number, x: number): number {
    return f(x);
}
console.log(apply(big > 5 ? (x) => x - 1 : (x) => x + 1, 10));

// An arrow function whose body is a conditional, with and without a result.
const abs = (x: number): number => (x < 0 ? -x : x);
console.log(abs(-4), abs(4));
const report = (ok: boolean): void => (ok ? console.log("ok") : console.log("failed"));
report(true);
report(false);

// Evaluation order: JavaScript evaluates operands left to right, so k is read
// before the conditional on its right assigns it.
let k = 1;
console.log(k + (big > 5 ? (k = 10) : 0), k);
let m = 2;
function bumpM(): boolean {
    m = 20;
    return true;
}
console.log(m * (bumpM() ? 1 : 0), m);

// A conditional in a loop condition and as an array element.
let steps = 0;
while ((steps < 3 ? steps : 99) < 3) {
    steps++;
}
console.log(steps, [big > 5 ? 1 : 0, big < 5 ? 1 : 0][1]);
