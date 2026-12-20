// WSL2008: non-null assertions are denied.
// @expect WSL2008 @line 4
const xs: number[] = [1, 2];
const first: number = xs[0]!;
console.log(first);
