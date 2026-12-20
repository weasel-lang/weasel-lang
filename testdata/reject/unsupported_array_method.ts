// WSL2003: the common Array methods are supported, not all of them.
// reduce without an initial value is supported: it throws a TypeError on an
// empty array, as in JavaScript.
const xs = [1, 2, 3];
// @expect WSL2003 @line 6
const pairs = xs.flatMap((x) => [x, x]);
const sum = xs.reduce((a, x) => a + x);
// @expect WSL2003 @line 9
xs.forEach((x) => console.log(x), xs);
// @expect WSL2003 @line 11
const m = xs.map;
// @expect WSL2003 @line 13
const nested: number[][] = [[1]].concat([2]);
// @expect WSL2003 @line 15
console.log(xs.filter((x) => [x]));
console.log(pairs, sum, nested, xs.reduce((a, x) => a + x, 0));
