// WSL2009: '==' and '!=' are denied unless both operands have the same
// primitive type, where they mean the same as '===' and '!==', or one of them
// is the literal null ('x == null' tests for null and undefined).
// @expect WSL2009 @line 9
// @expect WSL2009 @line 10
const xs: number[] = [1, 2];
const n: number = 1;
const first = xs[0];
console.log(first == undefined);
console.log(first != n);
const s: string = "a";
console.log(n == 1, s != "b", true == (n > 0));
console.log(first == null, null != first);
