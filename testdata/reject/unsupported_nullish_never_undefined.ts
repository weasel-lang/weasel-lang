// WSL2002: '??' and '??=' need a left operand that may be undefined. tsc
// reports a left operand that can never be nullish only in some cases (such
// as a literal), so weasel-ts checks the operand's type itself; here it is
// narrowed to number by the assignment, or declared as number.
// @expect WSL2002 @line 11
// @expect WSL2002 @line 13
// @expect WSL2002 @line 14
let a: number | undefined = undefined;
console.log(a ?? 0);
a = 5;
console.log(a ?? 0);
let b = 1;
b ??= 2;
console.log(b ?? 3);
