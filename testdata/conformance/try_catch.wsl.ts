// try/catch (WSL-T-0016): catching errors thrown by the try block itself,
// by called functions and by closures, and printing their name and message;
// catch with and without a binding, annotated unknown or not; rethrowing;
// variables assigned in try and read after the statement; loops, switches,
// labelled blocks and nested functions wholly inside a block, whose
// return, break and continue stay in it; and the exceptions that the
// runtime throws itself (repeat, toFixed and reduce).

function parse(s: string): number {
    if (s === "") {
        throw new TypeError("empty input");
    }
    if (s === "big") {
        throw new RangeError("too big: " + s);
    }
    return Number(s);
}

// The binding narrowed with instanceof.
for (const input of ["12", "", "big", "7"]) {
    try {
        console.log("parsed", parse(input));
    } catch (e) {
        if (e instanceof Error) {
            console.log("caught", e.name, e.message);
        }
    }
}

// A variable assigned in try and in catch, read after the statement, where
// the checker has narrowed it to number.
function parseOr(s: string, fallback: number): number {
    let n: number | undefined;
    try {
        n = parse(s);
    } catch {
        n = fallback;
    }
    return n * 2;
}
console.log(parseOr("21", 0), parseOr("", -1), parseOr("big", 5));

// Assigned in try only: still possibly undefined after it.
let partial: number | undefined;
let steps = 0;
try {
    steps++;
    partial = parse("3");
    steps++;
    parse("");
    steps++;
} catch (e: unknown) {
    if (e instanceof TypeError) {
        console.log("partial", partial, "after", steps, "steps:", e.message);
    }
}
console.log(partial ?? -1, steps);

// catch without a binding, and an unused binding.
try {
    throw new Error("ignored");
} catch {
    console.log("caught without a binding");
}
try {
    parse("");
} catch (unused) {
    console.log("binding not used");
}

// An exception from a closure, called by an array method.
const inputs: string[] = ["1", "2", "", "4"];
const seen: number[] = [];
try {
    inputs.forEach((s) => {
        seen.push(parse(s));
    });
} catch (e) {
    if (e instanceof TypeError) {
        console.log("forEach stopped:", seen.join(","), e.message);
    }
}
const check = (x: number): void => {
    if (x < 0) {
        throw new RangeError(`negative: ${x}`);
    }
};
try {
    check(1);
    check(-2);
    console.log("not reached");
} catch (e) {
    if (e instanceof RangeError) {
        console.log(`${e}`);
    }
}

// Rethrowing: the binding as it is, and narrowed.
function rethrowAll(s: string): number {
    let n = 0;
    try {
        n = parse(s);
    } finally {
        console.log("parse attempted for", quoted(s));
    }
    return n;
}
function quoted(s: string): string {
    return '"' + s + '"';
}
function rethrowOthers(s: string): string {
    let result = "";
    try {
        result = "value " + parse(s);
    } catch (e) {
        if (e instanceof RangeError) {
            result = "range: " + e.message;
        } else {
            throw e;
        }
    }
    return result;
}
console.log(rethrowOthers("5"), "/", rethrowOthers("big"));
try {
    console.log(rethrowOthers(""));
} catch (e) {
    if (e instanceof Error) {
        console.log("rethrown:", e.name, e.message);
    }
}
try {
    rethrowAll("");
} catch (e) {
    if (!(e instanceof Error)) {
        throw e;
    }
    console.log("rethrown through finally:", e.message);
}

// Jumps that stay inside a block: a loop with break and continue, a switch,
// a labelled block, and a function that returns.
let total = 0;
try {
    for (let i = 0; i < 10; i++) {
        if (i % 2 === 0) {
            continue;
        }
        if (i > 7) {
            break;
        }
        total += i;
    }
    switch (total) {
        case 16:
            console.log("sixteen");
            break;
        default:
            console.log("other");
    }
    done: {
        if (total > 10) {
            break done;
        }
        console.log("not printed");
    }
    const twice = (x: number): number => {
        return x * 2;
    };
    function thrice(x: number): number {
        return x * 3;
    }
    total = twice(total) + thrice(1);
    parse("");
} catch (e) {
    let count = 0;
    while (true) {
        count++;
        if (count === 3) {
            break;
        }
    }
    if (e instanceof Error) {
        console.log("total", total, "count", count, e.message);
    }
}

// A try block that ends with a call of a function that never returns.
function fail(m: string): never {
    throw new Error(m);
}
try {
    console.log("about to fail");
    fail("by design");
} catch (e) {
    if (e instanceof Error) {
        console.log("failed", e.message);
    }
}

// Exceptions the runtime throws.
try {
    console.log("ab".repeat(-1));
} catch (e) {
    if (e instanceof RangeError) {
        console.log(e.name + ": " + e.message);
    }
}
try {
    console.log((1.5).toFixed(101));
} catch (e) {
    if (e instanceof RangeError) {
        console.log(e.name + ": " + e.message);
    }
}
const none: number[] = [];
try {
    console.log(none.reduce((a, b) => a + b));
} catch (e) {
    if (e instanceof TypeError) {
        console.log(e.name + ": " + e.message);
    }
}
