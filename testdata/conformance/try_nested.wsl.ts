// Nested try statements (WSL-T-0016): an inner catch handles what it
// expects and rethrows the rest to an outer one; a throw in catch reaches
// the outer try; finally blocks run innermost first; try statements inside
// catch and finally blocks, in loops, and in functions that call each other
// through several try statements.

const trace: string[] = [];

function level3(n: number): number {
    trace.push("3");
    if (n === 3) {
        throw new RangeError("level 3");
    }
    if (n === 4) {
        throw new TypeError("level 3 type");
    }
    return n * 10;
}

function level2(n: number): number {
    let r = -1;
    try {
        r = level3(n);
    } catch (e) {
        if (e instanceof RangeError) {
            trace.push("2 caught " + e.message);
            r = 0;
        } else {
            trace.push("2 rethrows");
            throw e;
        }
    } finally {
        trace.push("2 finally");
    }
    return r;
}

function level1(n: number): string {
    let out = "";
    try {
        out = "ok " + level2(n);
    } catch (e) {
        if (e instanceof TypeError) {
            out = "1 caught " + e.message;
        }
    } finally {
        trace.push("1 finally");
    }
    return out;
}

for (const n of [1, 3, 4]) {
    trace.splice(0);
    console.log(level1(n), "|", trace.join(", "));
}

// A throw in catch reaches the outer try, and the inner finally runs first.
try {
    try {
        throw new Error("inner");
    } catch (e) {
        if (e instanceof Error) {
            console.log("inner catch:", e.message);
            throw new TypeError("thrown from the inner catch");
        }
    } finally {
        console.log("inner finally");
    }
} catch (e) {
    if (e instanceof TypeError) {
        console.log("outer catch:", e.message);
    }
} finally {
    console.log("outer finally");
}

// A try statement inside a catch block and inside a finally block: the
// pending exception of the outer statement is not disturbed.
try {
    try {
        throw new Error("pending");
    } finally {
        try {
            throw new RangeError("handled in finally");
        } catch (e) {
            if (e instanceof RangeError) {
                console.log("finally's own try:", e.message);
            }
        }
    }
} catch (e) {
    if (e instanceof Error) {
        console.log("the pending one arrives:", e.message);
        try {
            throw new TypeError("in catch");
        } catch (inner) {
            if (inner instanceof TypeError && e instanceof Error) {
                console.log("both bindings:", e.message, "/", inner.message);
            }
        }
    }
}

// Try statements in a loop: each iteration has its own.
let failures = 0;
for (let i = 0; i < 6; i++) {
    try {
        try {
            if (i % 3 === 0) {
                throw new RangeError(`i=${i}`);
            }
            if (i === 4) {
                throw new Error("four");
            }
        } catch (e) {
            if (e instanceof RangeError) {
                failures++;
            } else {
                throw e;
            }
        }
    } catch (e) {
        if (e instanceof Error) {
            console.log("outer loop catch", e.message);
        }
    }
}
console.log("failures", failures);

// A closure that throws, called from inside nested try statements.
const fail = (m: string): void => {
    throw new Error(m);
};
function guarded(m: string): string {
    let result = "not caught";
    try {
        try {
            fail(m);
        } finally {
            trace.push("guard inner");
        }
    } catch (e) {
        if (e instanceof Error) {
            result = "guarded: " + e.message;
        }
    }
    return result;
}
trace.splice(0);
console.log(guarded("closure"), trace.join(","));
