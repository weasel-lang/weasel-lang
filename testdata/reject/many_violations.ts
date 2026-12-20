// Validation reports every violation in the file, not just the first, and
// the whole program is still validated after a violation.
// @expect WSL2002 @line 9
// @expect WSL2003 @line 10
// @expect WSL2002 @line 12
// @expect WSL2008 @line 13
// @expect WSL2002 @line 14
// @expect WSL2002 @line 16
var a = 1;
console.log(parseInt("2"));
const xs: number[] = [1];
const flag = xs ? true : false;
const first: number = xs[0]!;
let n: number = 1; n &&= 2;
function f(): void {
    switch (xs) { default: break; }
}
