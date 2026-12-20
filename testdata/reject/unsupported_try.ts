// try statements (WSL-T-0016). WSL2002: a return, break or continue that
// leaves a try or catch block (not supported yet) or a finally block (not
// supported: it would discard the pending exception); a catch binding of
// type unknown used other than as the left operand of instanceof or the
// operand of throw, or assigned; instanceof with anything but Error,
// TypeError or RangeError on the right, or a left operand that is not an
// error. WSL2001: the type unknown anywhere but on a catch binding.
// WSL2004: a catch binding annotated any.
// @expect WSL2002 @line 22
// @expect WSL2002 @line 24
// @expect WSL2002 @line 31
// @expect WSL2002 @line 33
// @expect WSL2002 @line 37
// @expect WSL2002 @line 43
// @expect WSL2002 @line 44
// @expect WSL2002 @line 45
// @expect WSL2002 @line 46
// @expect WSL2001 @line 48
// @expect WSL2004 @line 50
function early(n: number): number {
    try {
        return n;
    } catch {
        return 0;
    } finally {
        console.log("done");
    }
}
for (let i = 0; i < 3; i++) {
    try {
        break;
    } finally {
        continue;
    }
}
block: {
    try { break block; } catch { }
}
console.log(early(1));
try {
    early(2);
} catch (e) {
    console.log(e);
    e = new Error("replaced");
    console.log(e instanceof Date);
    console.log([1] instanceof Error);
}
function take(x: unknown): void {}
try {
} catch (bad: any) {
}
