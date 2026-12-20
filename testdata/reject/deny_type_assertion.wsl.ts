// WSL2007: type assertions are denied, except 'as const'.
// @expect WSL2007 @line 5
// @expect WSL2007 @line 6
const xs: number[] = [1, 2];
const a = xs[0] as number;
const b = <number>xs[1];
const c = 3 as const;
console.log(a, b, c);
