// WSL2009: '==' and '!=' are denied unless both operands have the same
// primitive type, where they mean the same as '===' and '!=='.
// @expect WSL2009 @line 8
// @expect WSL2009 @line 9
const xs: number[] = [1, 2];
const n: number = 1;
const first = xs[0];
console.log(first == undefined);
console.log(first != n);
const s: string = "a";
console.log(n == 1, s != "b", true == (n > 0));
