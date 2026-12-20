// try statements (WSL-T-0016, WSL-T-0017). WSL2002: a return, break or
// continue that leaves a finally block (not supported: it would discard the
// pending exception or return value), also from a try statement nested in
// the finally block; a catch binding of type unknown used other than as the
// left operand of instanceof or the operand of throw, or assigned;
// instanceof with anything but Error, TypeError or RangeError on the right,
// or a left operand that is not an error. WSL2001: the type unknown anywhere
// but on a catch binding. WSL2004: a catch binding annotated any.
// @expect WSL2002 @line 26
// @expect WSL2002 @line 33
// @expect WSL2002 @line 38
// @expect WSL2002 @line 46
// @expect WSL2002 @line 54
// @expect WSL2002 @line 55
// @expect WSL2002 @line 56
// @expect WSL2002 @line 57
// @expect WSL2001 @line 59
// @expect WSL2004 @line 61
function early(n: number): number {
    try {
        return n;
    } catch {
        return 0;
    } finally {
        console.log("done");
        return 1;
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
    try { break block; } finally {
        try { break block; } catch { }
    }
}
function nested(): number {
    try {
        return 1;
    } finally {
        try {
            return 2;
        } finally { }
    }
}
console.log(early(1), nested());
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
