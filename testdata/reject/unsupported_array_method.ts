// WSL2003: the common Array methods are supported, not all of them; reduce
// needs an initial value, since JavaScript throws on an empty array and
// weasel-ts has no exceptions yet.
const xs = [1, 2, 3];
// @expect WSL2003 @line 6
const pairs = xs.flatMap((x) => [x, x]);
// @expect WSL2003 @line 8
const sum = xs.reduce((a, x) => a + x);
// @expect WSL2003 @line 10
xs.forEach((x) => console.log(x), xs);
// @expect WSL2003 @line 12
const m = xs.map;
// @expect WSL2003 @line 14
const nested: number[][] = [[1]].concat([2]);
// @expect WSL2003 @line 16
console.log(xs.filter((x) => [x]));
console.log(pairs, sum, nested, xs.reduce((a, x) => a + x, 0));
