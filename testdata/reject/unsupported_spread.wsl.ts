// WSL2002: spread elements are supported for arrays, strings, maps,
// sets and their iterators, in array literals, in the arguments of console.log and console.error, and in
// arguments that fill a rest parameter.
// @expect WSL2002 @line 10
// @expect WSL2002 @line 13
function both(a?: number, b?: number): number {
    return (a ?? 0) + (b ?? 0);
}
const xs: number[] = [1, 2];
console.log(both(...xs));
function sum(...ns: number[]): number { return ns.length; }
// An array literal spread into a call is a tuple.
console.log(sum(...[1, 2]));
console.log(sum(...xs), [...xs]);
