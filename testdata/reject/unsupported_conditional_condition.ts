// WSL2002: the condition of '?:' must be a boolean, as the conditions of if
// and the loops (truthiness is not supported yet).
// @expect WSL2002 @line 7
// @expect WSL2002 @line 8
const xs: number[] = [3, 0];
const n = xs.length;
const label = n ? "some" : "none";
const first = xs[0] ? 1 : 0;
console.log(label, first, n > 0 ? "some" : "none");
