// try/finally and try/catch/finally (WSL-T-0016): finally runs on the
// normal path and on the exceptional one, after catch; an exception thrown
// in catch or left uncaught goes on after finally; a throw in finally
// replaces the pending exception; loops wholly inside a finally block may
// break and continue. The program ends with an exception that passes
// through two finally blocks uncaught: both run, in order, before Node.js
// and the native program report it.

const log: string[] = [];

function step(name: string, fail: boolean): void {
    log.push(name);
    if (fail) {
        throw new Error(name + " failed");
    }
}

function run(fail: boolean): void {
    try {
        step("body", fail);
        log.push("body done");
    } catch (e) {
        if (e instanceof Error) {
            log.push("catch: " + e.message);
        }
    } finally {
        log.push("finally");
    }
    log.push("after");
}
run(false);
console.log(log.join(" | "));
log.splice(0);
run(true);
console.log(log.join(" | "));

// try/finally without catch: the exception goes on after finally.
function noCatch(fail: boolean): string {
    let state = "start";
    try {
        try {
            state = "inner";
            step("inner", fail);
            state = "inner done";
        } finally {
            console.log("inner finally sees", state);
        }
        state = "after inner";
    } catch (e) {
        if (e instanceof Error) {
            state = "caught " + e.message;
        }
    }
    return state;
}
console.log(noCatch(false));
console.log(noCatch(true));

// An exception thrown in catch goes on after finally.
try {
    try {
        throw new TypeError("first");
    } catch (e) {
        if (e instanceof TypeError) {
            throw new RangeError("from catch, after " + e.message);
        }
    } finally {
        console.log("finally after a throwing catch");
    }
} catch (e) {
    if (e instanceof Error) {
        console.log("outer caught", e.name, e.message);
    }
}

// A throw in finally replaces the pending exception, and also an exception
// thrown by catch, and also a normal completion.
function replaced(mode: string): string {
    let result = "nothing";
    try {
        try {
            if (mode === "body") {
                throw new Error("from body");
            }
        } catch (e) {
            if (mode === "catch" && e instanceof Error) {
                throw new TypeError("from catch: " + e.message);
            }
            throw e;
        } finally {
            throw new RangeError("from finally (" + mode + ")");
        }
    } catch (e) {
        if (e instanceof Error) {
            result = e.name + " " + e.message;
        }
    }
    return result;
}
console.log(replaced("body"));
console.log(replaced("catch"));
console.log(replaced("normal"));

// Loops inside finally, with break and continue that stay in the block.
let sum = 0;
try {
    sum = 1;
} finally {
    for (const x of [1, 2, 3, 4, 5, 6]) {
        if (x === 2) {
            continue;
        }
        if (x === 5) {
            break;
        }
        sum += x;
    }
    let k = 0;
    do {
        k++;
    } while (k < 3);
    sum += k;
}
console.log("sum", sum);

// A variable assigned in try, read after a try/finally that completed.
let late: number | undefined;
try {
    late = 4;
} finally {
    console.log("late assigned:", late !== undefined);
}
console.log("late", late * 2);

// Uncaught: both finally blocks run, innermost first, before the report.
function deep(): void {
    try {
        step("deep", true);
    } finally {
        console.log("deep finally");
    }
}
try {
    deep();
} finally {
    console.log("outer finally;", log.length, "steps logged");
}
console.log("not reached");
