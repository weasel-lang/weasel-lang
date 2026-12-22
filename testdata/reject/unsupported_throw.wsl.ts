// WSL2002: only an Error, TypeError or RangeError value can be thrown (not
// yet a string, a number, or an error that may be undefined), and 'new' is
// supported only for these three (not Date, Map or SyntaxError). WSL2003:
// calling Error without 'new', and the options argument (the cause).
// @expect WSL2002 @line 15
// @expect WSL2002 @line 18
// @expect WSL2002 @line 21
// @expect WSL2002 @line 24
// @expect WSL2002 @line 25
// @expect WSL2002 @line 26
// @expect WSL2003 @line 27
// @expect WSL2003 @line 28
function fail(kind: number): void {
    if (kind === 1) {
        throw "a string";
    }
    if (kind === 2) {
        throw 42;
    }
    const maybe: Error | undefined = kind > 3 ? new Error("x") : undefined;
    throw maybe;
}
fail(0);
new Date();
new WeakMap<object, number>();
new SyntaxError("s");
const called = Error("no new");
const withCause = new Error("m", { cause: called });
console.log(withCause.message);
