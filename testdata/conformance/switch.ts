// switch on numbers, strings and booleans: strict equality, fallthrough,
// default anywhere, the order in which case expressions are evaluated, break
// and continue, labels, and the one scope of the whole switch.

// Number, string and boolean switches.
function digit(n: number): string {
    switch (n) {
        case 0:
            return "zero";
        case 1:
            return "one";
        case 2.5:
            return "two and a half";
        default:
            return "many";
    }
}
console.log(digit(0), digit(1), digit(2.5), digit(7), digit(-1));

function greet(lang: string): string {
    let out = "";
    switch (lang) {
        case "en":
            out = "hello";
            break;
        case "fr":
            out = "bonjour";
            break;
        case "":
            out = "(empty)";
            break;
        default:
            out = "?";
    }
    return out;
}
console.log(greet("en"), greet("fr"), greet(""), greet("de"), greet("EN"));

function yesNo(b: boolean): string {
    switch (b) {
        case true:
            return "yes";
        case false:
            return "no";
    }
}
console.log(yesNo(true), yesNo(false));

// A literal union as the value, and switch (true) over conditions.
function hex(c: "red" | "green" | "blue"): string {
    switch (c) {
        case "red":
            return "#f00";
        case "green":
            return "#0f0";
        case "blue":
            return "#00f";
    }
}
console.log(hex("red"), hex("green"), hex("blue"));

function size(n: number): string {
    switch (true) {
        case n < 10:
            return "small";
        case n < 100:
            return "medium";
        default:
            return "large";
    }
}
console.log(size(3), size(42), size(1000), size(0 / 0));

// Strict equality: NaN matches no case, not even NaN; -0 matches 0, and 0
// matches -0.
function classify(x: number): string {
    switch (x) {
        case 0 / 0:
            return "NaN case";
        case -0:
            return "zero case";
        case 1 / 0:
            return "Infinity case";
        default:
            return "default";
    }
}
console.log(classify(0 / 0), classify(0), classify(-0), classify(1 / 0), classify(-1 / 0));
switch (-0) {
    case 0:
        console.log("-0 matches 0");
}

// Fallthrough, and default first, in the middle and last.
function first(n: number): void {
    const seen: string[] = [];
    switch (n) {
        default:
            seen.push("default");
        case 1:
            seen.push("one");
        case 2:
            seen.push("two");
            break;
        case 3:
            seen.push("three");
    }
    console.log("first", n, seen.length, seen[0] ?? "-", seen[1] ?? "-", seen[2] ?? "-");
}
first(0);
first(1);
first(2);
first(3);

function middle(n: number): void {
    switch (n) {
        case 1:
            console.log("middle", n, "one");
        default:
            console.log("middle", n, "default");
        case 2:
            console.log("middle", n, "two");
            break;
        case 3:
            console.log("middle", n, "three");
    }
}
middle(1);
middle(2);
middle(3);
middle(4);

function last(s: string): void {
    switch (s) {
        case "a":
            console.log("last", s, "a");
        case "b":
            console.log("last", s, "b");
        default:
            console.log("last", s, "default");
    }
}
last("a");
last("b");
last("c");

// Grouped cases, also before default, and a default that falls into a
// group.
function group(n: number): string {
    switch (n) {
        case 1:
        case 2:
        case 3:
            return "low";
        case 4:
        default:
            return "other";
        case 5:
        case 6:
            return "high";
    }
}
console.log(group(1), group(3), group(4), group(5), group(6), group(9));

// A case written twice: the second never matches. 1 and 1.0 are the same
// number, and -0 is 0.
function twice(n: number, s: string): string {
    let out = "";
    switch (n) {
        case 1:
            out += "a";
            break;
        case 1.0:
            out += "b";
            break;
        case 0:
        case -0:
            out += "z";
    }
    switch (s) {
        case "x":
        case "x":
            out += "x";
            break;
        case "y":
            out += "y";
    }
    return out;
}
console.log(twice(1, "x"), twice(0, "y"), twice(-0, "x"), twice(2, "q"));

// Case expressions are evaluated top to bottom only until one matches, and
// default is taken only after every case has been evaluated, also the ones
// written after it.
function c(v: number): number {
    console.log("  evaluate", v);
    return v;
}
function order(x: number): void {
    console.log("order", x);
    switch (x) {
        case c(1):
            console.log("  one");
            break;
        default:
            console.log("  default");
            break;
        case c(2):
            console.log("  two");
            break;
        case c(3):
            console.log("  three");
    }
}
order(1);
order(2);
order(3);
order(4);

// The value is evaluated once, before the cases, even if a case changes it.
let current = 1;
function bump(v: number): number {
    current = 10;
    return v;
}
switch (current) {
    case bump(10):
        console.log("matched the new value");
        break;
    case bump(1):
        console.log("matched the value before the cases", current);
}
let calls = 0;
function value(): string {
    calls++;
    return "v";
}
switch (value()) {
    case "a":
    case "b":
    case "v":
        console.log("value evaluated", calls, "time");
}

// switch in loops: break leaves the switch, continue goes on with the loop.
for (let i = 0; i < 6; i++) {
    switch (i % 3) {
        case 0:
            continue;
        case 1:
            console.log("loop", i, "one");
            break;
        default:
            if (i > 4) {
                break;
            }
            console.log("loop", i, "two");
    }
    console.log("after switch", i);
}
let count = 0;
while (true) {
    count++;
    switch (count) {
        case 1:
        case 2:
            continue;
        case 4:
            break;
        default:
            console.log("while", count);
    }
    if (count >= 5) {
        break;
    }
}
let d = 0;
do {
    d++;
    switch (d) {
        case 2:
            continue;
    }
    console.log("do", d);
} while (d < 3);
for (const w of ["a", "stop", "b"]) {
    switch (w) {
        case "stop":
            console.log("for of stop");
            break;
        default:
            console.log("for of", w);
    }
}

// Labelled break and continue from inside a switch, and a labelled switch.
outer: for (let i = 0; i < 3; i++) {
    for (let j = 0; j < 3; j++) {
        switch (j) {
            case 1:
                continue outer;
            case 2:
                break outer;
        }
        console.log("labels", i, j);
    }
}
search: while (true) {
    switch (count) {
        case 5:
            count = 6;
            continue search;
        case 6:
            break search;
    }
}
console.log("count", count);
function labelled(n: number): string {
    let out = "";
    choose: switch (n) {
        case 1:
            for (let i = 0; i < 5; i++) {
                if (i === 2) {
                    break choose;
                }
                out += i;
            }
            out += "!";
        case 2:
            out += "two";
    }
    return out;
}
console.log(labelled(1), labelled(2), labelled(3));
function block(n: number): void {
    switch (n) {
        case 1:
            done: {
                if (n > 0) {
                    break done;
                }
                console.log("not reached");
            }
            console.log("after the block");
        case 2:
            console.log("block", n);
    }
}
block(1);
block(2);

// A return from a case, and a function that ends in a switch.
function findIndex(xs: number[], want: number): number {
    for (let i = 0; i < xs.length; i++) {
        const x = xs[i];
        if (x === undefined) {
            continue;
        }
        switch (x) {
            case want:
                return i;
        }
    }
    return -1;
}
console.log(findIndex([4, 5, 6], 5), findIndex([4, 5, 6], 7));
function sign(n: number): number {
    switch (true) {
        case n > 0:
            return 1;
        case n < 0:
            return -1;
        default:
            console.log("zero or NaN");
            return n;
    }
}
console.log(sign(3), sign(-3), sign(0));

// Nested switches.
function pair(a: string, b: number): string {
    switch (a) {
        case "x":
            switch (b) {
                case 1:
                    return "x1";
                default:
                    break;
            }
            return "x?";
        default:
            switch (b) {
                case 1:
                case 2:
                    break;
                default:
                    return "??";
            }
    }
    return a + b;
}
console.log(pair("x", 1), pair("x", 2), pair("y", 1), pair("y", 3));

// One scope for the whole switch: a variable declared in one case and
// assigned in a later case that the first falls into, read in a closure
// defined in another case, and shadowed in a block.
function scope(n: number): void {
    const later: (() => string)[] = [];
    switch (n) {
        case 1:
            let note = "one";
            let total = 1;
            console.log("scope", n, note, total);
        case 2:
            note = "two";
            total = 2;
            later.push(() => note + " " + total);
        case 3: {
            const note = "inner";
            console.log("scope", n, note);
            break;
        }
        default:
            console.log("scope", n, "default");
    }
    for (const f of later) {
        console.log("later", f());
    }
}
scope(1);
scope(3);
scope(4);

// The value may name a variable that a case declares again: the value is
// the outer one.
const tag: string = "outer";
let show = (): string => "none";
switch (tag) {
    case "outer":
        const tag = "inner";
        console.log("tag", tag);
    case "other":
        show = () => tag;
}
console.log("tag", tag, show());

// Cases of narrowed and constant values.
let maybe: number | undefined = 2;
const two: number = 2;
switch (maybe) {
    case two:
        console.log("narrowed", maybe);
}
switch (two) {
    case 1:
        console.log("no");
        break;
    case 2:
        console.log("constant value");
}
