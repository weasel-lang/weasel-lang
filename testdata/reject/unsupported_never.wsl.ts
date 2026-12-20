// WSL2001: the type never is supported only as the result type of a
// function (one that never returns), as the type of a parameter
// (assertNever) and as the type of a variable with an initializer (an
// exhaustiveness check); a variable without an initializer, an optional
// parameter or an array of type never has no Go representation.
// @expect WSL2001 @line 9
// @expect WSL2001 @line 10
// @expect WSL2001 @line 11
let nothing: never;
function take(x?: never): void {}
const none: never[] = [];
