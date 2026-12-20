// WSL2001: the type never is supported only as the result type of a
// function (one that never returns); a variable, a parameter or an array of
// type never has no Go representation, nor does a variable that holds the
// "value" of a call that never returns.
// @expect WSL2001 @line 9
// @expect WSL2001 @line 10
// @expect WSL2001 @line 11
// @expect WSL2001 @line 12
let nothing: never;
function take(x: never): void {}
const none: never[] = [];
const v = fail("x");
function fail(m: string): never {
    throw new Error(m);
}
