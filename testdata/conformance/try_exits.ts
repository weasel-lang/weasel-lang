// return, break and continue out of try and catch blocks (WSL-T-0017):
// every finally block on the way out runs, in order, and a returned value
// is evaluated before finally runs; break and continue in for, for…of,
// while, do…while and top-level loops; a return of a conditional, a bare
// return, a return in a function without a result; a finally that throws
// over a pending return.

function f(): number {
    let x = 1;
    try {
        return x;
    } finally {
        x = 2;
        console.log("finally f", x);
    }
}
console.log(f());
function g(n: number): string {
    for (let i = 0; i < 5; i++) {
        try {
            if (i === n) {
                return "found " + i;
            }
            if (i % 2 === 0) {
                continue;
            }
            if (i > 3) {
                break;
            }
            console.log("body", i);
        } finally {
            console.log("finally", i);
        }
    }
    return "none";
}
console.log(g(3));
console.log(g(9));

function nested(n: number): string {
    outer: for (let i = 0; i < 3; i++) {
        inner: for (let j = 0; j < 3; j++) {
            try {
                try {
                    if (j === n) {
                        continue outer;
                    }
                    if (i === 2) {
                        break outer;
                    }
                    if (j === 2) {
                        break inner;
                    }
                    if (i === 1 && j === 1) {
                        return `ret ${i} ${j}`;
                    }
                } finally {
                    console.log("inner finally", i, j);
                }
            } catch (e) {
                console.log("never");
            } finally {
                console.log("outer finally", i, j);
            }
        }
        console.log("after inner", i);
    }
    return "end";
}
console.log(nested(5));
console.log(nested(0));
function fromCatch(s: string): number {
    try {
        if (s === "") {
            throw new TypeError("empty");
        }
        return s === "abc" ? 3 : 0;
    } catch (e) {
        if (e instanceof TypeError) {
            console.log("caught", e.message);
            return -1;
        }
        throw e;
    } finally {
        console.log("finally fromCatch", s);
    }
}
console.log(fromCatch("abc"), fromCatch(""));
function sw(k: number): string {
    let out = "";
    for (let i = 0; i < 3; i++) {
        switch (k) {
            case 1:
                try {
                    out += "a";
                    break;
                } finally {
                    out += "f";
                }
            case 2:
                try {
                    out += "b";
                    if (i === 1) {
                        continue;
                    }
                } finally {
                    out += "g";
                }
                out += "c";
                break;
            default:
                out += "d";
        }
        out += ";";
    }
    return out;
}
console.log(sw(1), sw(2), sw(3));
function blk(b: boolean): void {
    block: {
        try {
            if (b) {
                break block;
            }
            console.log("in block");
        } finally {
            console.log("blk finally");
        }
        console.log("end of block");
    }
    console.log("after block");
}
blk(true);
blk(false);
function voidRet(xs: number[]): void {
    for (const x of xs) {
        try {
            if (x < 0) {
                return;
            }
            console.log("x", x);
        } catch {
            return;
        } finally {
            console.log("fin", x);
        }
    }
    console.log("loop done");
}
voidRet([1, 2]);
voidRet([1, -1, 2]);
function doWhile(): number {
    let i = 0;
    let count = 0;
    do {
        try {
            i++;
            if (i === 2) {
                continue;
            }
            if (i === 4) {
                break;
            }
            count += 10;
        } finally {
            count++;
        }
    } while (i < 10);
    return count;
}
console.log(doWhile());
function whileLoop(): number {
    let i = 0;
    while (true) {
        try {
            i++;
            if (i < 3) {
                continue;
            }
            return i * 100;
        } finally {
            console.log("while finally", i);
        }
    }
}
console.log(whileLoop());
function cond(b: boolean): number | undefined {
    try {
        return b ? 1 : undefined;
    } finally {
        console.log("cond finally");
    }
}
console.log(cond(true), cond(false));
function bare(b: boolean): number | undefined {
    try {
        if (b) {
            return;
        }
        return 5;
    } finally {
        console.log("bare");
    }
}
console.log(bare(true), bare(false));
function throwAfter(): number {
    try {
        return 1;
    } finally {
        throw new RangeError("finally wins");
    }
}
try {
    console.log(throwAfter());
} catch (e) {
    if (e instanceof RangeError) {
        console.log("caught", e.message);
    }
}
function mixed(n: number): number {
    let total = 0;
    for (let i = 0; i < n; i++) {
        try {
            if (i === 3) {
                throw new Error("three");
            }
            if (i === 1) {
                continue;
            }
            total += i;
        } catch (e) {
            if (e instanceof Error) {
                console.log("caught", e.message);
            }
            return total;
        } finally {
            console.log("mixed finally", i);
        }
    }
    return -total;
}
console.log(mixed(3), mixed(5));
const fns: (() => number)[] = [];
for (let i = 0; i < 3; i++) {
    try {
        fns.push(() => {
            try {
                return i;
            } finally {
                console.log("closure finally", i);
            }
        });
        if (i === 1) {
            continue;
        }
    } finally {
        console.log("top finally", i);
    }
}
for (const fn of fns) {
    console.log(fn());
}
