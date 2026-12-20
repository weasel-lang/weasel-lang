// WSL2002 and WSL2001: spread elements are supported for arrays, in array
// literals, in the arguments of console.log and console.error, and in
// arguments that fill a rest parameter.
// @expect WSL2002 @line 11
// @expect WSL2002 @line 12
// @expect WSL2001 @line 15
function both(a?: number, b?: number): number {
    return (a ?? 0) + (b ?? 0);
}
const xs: number[] = [1, 2];
console.log(both(...xs));
const chars = [..."abc"];
function sum(...ns: number[]): number { return ns.length; }
// An array literal spread into a call is a tuple, which has no Go type yet.
console.log(sum(...[1, 2]));
console.log(sum(...xs), [...xs]);
