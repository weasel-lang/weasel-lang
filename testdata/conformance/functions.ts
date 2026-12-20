// Function declarations, top-level and nested; parameters and inferred
// return types; hoisting; recursion; void functions.
console.log(square(4)); // called before its declaration
function square(n: number) {
    return n * n;
}
export function cube(n: number): number {
    return n * square(n);
}
console.log(cube(3));

// Mutual recursion between top-level functions.
function isEven(n: number): boolean {
    if (n === 0) return true;
    return isOdd(n - 1);
}
function isOdd(n: number): boolean {
    if (n === 0) return false;
    return isEven(n - 1);
}
console.log(isEven(10), isOdd(7), isEven(3));

// Nested functions are hoisted too: they can be called before their
// declaration and can call each other.
function outer(n: number): number {
    const offset = 10;
    const early = helper(n);
    function helper(k: number): number {
        return k + offset;
    }
    function ping(k: number): number {
        if (k <= 0) return 0;
        return pong(k - 1) + 1;
    }
    function pong(k: number): number {
        if (k <= 0) return 0;
        return ping(k - 1) + 10;
    }
    return early + ping(5);
}
console.log(outer(1));

// A nested function used only after its declaration, and one never used.
function local(n: number): number {
    function twice(k: number): number {
        return 2 * k;
    }
    function unusedHelper(): void {}
    return twice(n) + 1;
}
console.log(local(20));

// Recursion.
function fib(n: number): number {
    if (n < 2) return n;
    return fib(n - 1) + fib(n - 2);
}
console.log(fib(20));

// void functions: return without a value, returning a void call, falling off
// the end.
function log(msg: string): void {
    console.log(msg);
}
function logTwice(msg: string) {
    log(msg);
    return log(msg);
}
function nothing(): void {
    return;
}
logTwice("twice");
nothing();

// A result that may be undefined: falling off the end returns undefined.
function half(n: number): number | undefined {
    if (n % 2 === 0) return n / 2;
}
function wrap(n: number): number[] | undefined {
    if (n > 0) return [n];
    return undefined;
}
console.log(half(4), half(3), wrap(1) === undefined, wrap(0) === undefined);

// Functions are values.
const sq = square;
function apply(f: (x: number) => number, v: number): number {
    return f(v);
}
console.log(sq(5), apply(square, 6), apply(cube, 2));

// Parameters are local variables.
function countdown(n: number): string {
    let out = "";
    while (n > 0) {
        out += n;
        n--;
    }
    return out;
}
console.log(countdown(5));

// Names that are Go keywords or predeclared identifiers, and a collision
// between an exported name and another name.
function len(s: string): number {
    return s.length;
}
function range(n: number): number[] {
    const out: number[] = [];
    for (let i = 0; i < n; i++) out.push(i);
    return out;
}
const type = "keyword";
let nil = 1;
function Cube(): string {
    return "not the exported cube";
}
console.log(len("four"), range(3).length, type, nil, Cube(), cube(2));
