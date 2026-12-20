// WSL2002: an array or a function is always truthy, so testing one (as a
// condition, with '!', or as the left operand of '&&' and '||') is rejected
// as a mistake. An array or function that may be undefined can be tested.
// @expect WSL2002 @line 16
// @expect WSL2002 @line 19
// @expect WSL2002 @line 22
// @expect WSL2002 @line 25
// @expect WSL2002 @line 28
// @expect WSL2002 @line 28
// @expect WSL2002 @line 28
// @expect WSL2002 @line 28
// @expect WSL2002 @line 31
// @expect WSL2002 @line 34
// @expect WSL2002 @line 34
function ifArray(xs: number[]): void {
    if (xs) console.log(xs.length);
}
function whileArray(xs: number[]): void {
    while (xs) { break; }
}
function doArray(xs: number[]): void {
    do { console.log(xs.length); } while (xs);
}
function forArray(xs: number[]): void {
    for (; xs;) { break; }
}
function operators(xs: number[]): void {
    console.log(!xs, xs ? 1 : 2, xs && 1, xs || 1);
}
function ifFunction(f: (x: number) => number): void {
    if (f) console.log(f(1));
}
function functionOperators(f: (x: number) => number): void {
    console.log(f ? f(1) : 0, !f);
}
function maybe(xs: number[] | undefined, f: (() => void) | undefined): void {
    if (xs) console.log(xs.length);
    if (f) f();
}
ifArray([]);
whileArray([]);
doArray([]);
forArray([]);
operators([]);
ifFunction((x) => x);
functionOperators((x) => x);
maybe(undefined, undefined);
