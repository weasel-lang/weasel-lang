// Early exits through nested try statements and to labelled statements
// (WSL-T-0017): labelled break and continue across nested loops, out of a
// labelled switch and a labelled block; break and continue from a try in a
// switch case; three nested try/finally statements; a try in a catch and in
// a finally; exceptions and early exits in the same function; a try whose
// every path exits; a call of a function that never returns.

function fail(m: string): never {
    throw new Error(m);
}
function neverRet(b: boolean): number {
    try {
        if (b) {
            return fail("never");
        }
        return 2;
    } catch (e) {
        if (e instanceof Error) {
            console.log("caught", e.message);
        }
        return 3;
    } finally {
        console.log("neverRet finally");
    }
}
console.log(neverRet(true), neverRet(false));
function three(n: number): number {
    try {
        try {
            try {
                if (n > 0) {
                    return n;
                }
            } finally {
                console.log("f1");
            }
        } finally {
            console.log("f2");
        }
    } finally {
        console.log("f3");
    }
    return -1;
}
console.log(three(1), three(0));
// A top-level loop.
for (let i = 0; i < 4; i++) {
    try {
        if (i === 1) {
            continue;
        }
        if (i === 3) {
            break;
        }
        console.log("top", i);
    } finally {
        console.log("top finally", i);
    }
}
// labelled switch, break from try inside it
function lsw(k: number): void {
    loop: for (let i = 0; i < 2; i++) {
        sw: switch (k) {
            case 1:
                for (;;) {
                    try {
                        break sw;
                    } finally {
                        console.log("lsw finally", i);
                    }
                }
            case 2:
                try {
                    continue loop;
                } finally {
                    console.log("continue loop", i);
                }
            default:
                try {
                    break loop;
                } finally {
                    console.log("break loop", i);
                }
        }
        console.log("after switch", i);
    }
}
lsw(1);
lsw(2);
lsw(3);
// try in catch, early exit from inner try, through outer catch
function inCatch(): string {
    try {
        throw new Error("x");
    } catch {
        try {
            return "from inner try in catch";
        } finally {
            console.log("inner finally in catch");
        }
    } finally {
        console.log("outer finally");
    }
}
console.log(inCatch());
// loop inside finally with break and continue, and a try with exits inside finally whose targets stay in finally
function inFinally(): number {
    let s = 0;
    try {
        s = 1;
    } finally {
        for (let i = 0; i < 5; i++) {
            try {
                if (i === 1) {
                    continue;
                }
                if (i === 3) {
                    break;
                }
                s += 10;
            } finally {
                s += 100;
            }
        }
    }
    return s;
}
console.log(inFinally());
// body that never completes but catch does
function catchCompletes(n: number): number {
    for (let i = 0; i < 3; i++) {
        try {
            if (i === n) {
                return i;
            }
            throw new Error("e" + i);
        } catch {
            console.log("catch", i);
        }
    }
    return -1;
}
console.log(catchCompletes(1), catchCompletes(7));
// a try whose every path exits with more than one exit kind
function allExit(xs: number[]): number {
    let last = 0;
    for (const x of xs) {
        try {
            if (x > 10) {
                return x;
            } else if (x > 5) {
                break;
            } else {
                last = x;
                continue;
            }
        } finally {
            console.log("allExit", x);
        }
    }
    return last;
}
console.log(allExit([1, 2, 20]), allExit([1, 7, 3]));
// return value evaluated before finally, with array
function arr(): number[] {
    const xs = [1];
    try {
        return xs;
    } finally {
        xs.push(2);
    }
}
console.log(arr());
// string concatenation / evaluated before finally
function evalOrder(): string {
    let s = "a";
    try {
        return s + "!";
    } finally {
        s = "b";
        console.log("s is", s);
    }
}
console.log(evalOrder());
// nested function with its own try inside a try
function outerFn(): number {
    try {
        const inner = (n: number): number => {
            try {
                return n * 2;
            } finally {
                console.log("inner arrow finally");
            }
        };
        return inner(4);
    } finally {
        console.log("outerFn finally");
    }
}
console.log(outerFn());
// exception passes through after break attempt: throw in catch after early exits
function rethrow(): void {
    for (let i = 0; i < 3; i++) {
        try {
            try {
                if (i === 0) {
                    continue;
                }
                throw new TypeError("t" + i);
            } catch (e) {
                if (i === 2) {
                    throw e;
                }
                continue;
            } finally {
                console.log("rethrow inner finally", i);
            }
        } catch (e) {
            if (e instanceof TypeError) {
                console.log("outer caught", e.message);
            }
            break;
        }
    }
}
rethrow();

function labelThenDecl(b: boolean): number {
    blk: {
        try {
            if (b) {
                break blk;
            }
        } finally {
            console.log("blk finally");
        }
        console.log("in blk");
    }
    try {
        return 1;
    } finally {
        console.log("second");
    }
}
console.log(labelThenDecl(true), labelThenDecl(false));
function unreachableReturn(): number {
    try {
        throw new Error("x");
        return 1;
    } catch {
        console.log("caught");
    }
    return 2;
}
console.log(unreachableReturn());
function voidReturnValue(b: boolean): void {
    try {
        if (b) {
            return console.log("returning");
        }
        console.log("not returning");
    } finally {
        console.log("vr finally");
    }
}
voidReturnValue(true);
voidReturnValue(false);
function innerFinallyThrows(): number {
    try {
        try {
            return 1;
        } finally {
            throw new Error("inner");
        }
    } catch {
        return 2;
    }
}
console.log(innerFinallyThrows());
function caseClauseTry(k: number): string {
    switch (k) {
        case 1:
            try {
                return "one";
            } finally {
                console.log("case finally");
            }
        case 2:
            return "two";
    }
    return "other";
}
console.log(caseClauseTry(1), caseClauseTry(2), caseClauseTry(3));
let result = 5;
function shadow(): number {
    try {
        const result = 7;
        return result + 1;
    } finally {
        console.log("shadow", result);
    }
}
console.log(shadow(), result);
