// JavaScript's truthiness in every condition position: if, while, do…while,
// for, '!', and the test of '?:'. Falsy: 0, -0, NaN, "", false and
// undefined. Everything else is truthy, including "0", " ", "false", -1 and
// Infinity.

// The positions, for one number; each letter is T (truthy) or F (falsy).
function numberPositions(x: number): string {
    let out = "";
    if (x) {
        out += "T";
    } else {
        out += "F";
    }
    let w = x;
    let seen = "F";
    while (w) {
        seen = "T";
        w = 0;
    }
    out += seen;
    let d = x;
    let runs = 0;
    do {
        runs++;
        if (runs > 1) {
            d = 0;
        }
    } while (d);
    out += runs > 1 ? "T" : "F";
    let f = "F";
    for (let z = x; z; z = 0) {
        f = "T";
    }
    out += f;
    out += !x ? "F" : "T";
    out += x ? "T" : "F";
    return out;
}

function stringPositions(x: string): string {
    let out = "";
    if (x) {
        out += "T";
    } else {
        out += "F";
    }
    let w = x;
    let seen = "F";
    while (w) {
        seen = "T";
        w = "";
    }
    out += seen;
    let d = x;
    let runs = 0;
    do {
        runs++;
        if (runs > 1) {
            d = "";
        }
    } while (d);
    out += runs > 1 ? "T" : "F";
    let f = "F";
    for (let z = x; z; z = "") {
        f = "T";
    }
    out += f;
    out += !x ? "F" : "T";
    out += x ? "T" : "F";
    return out;
}

function booleanPositions(x: boolean): string {
    let out = "";
    if (x) {
        out += "T";
    } else {
        out += "F";
    }
    let w = x;
    let seen = "F";
    while (w) {
        seen = "T";
        w = false;
    }
    out += seen;
    out += !x ? "F" : "T";
    out += x ? "T" : "F";
    return out;
}

function optionalNumberPositions(x: number | undefined): string {
    let out = "";
    if (x) {
        out += "T";
    } else {
        out += "F";
    }
    let w = x;
    let seen = "F";
    while (w) {
        seen = "T";
        w = undefined;
    }
    out += seen;
    let d = x;
    let runs = 0;
    do {
        runs++;
        if (runs > 1) {
            d = undefined;
        }
    } while (d);
    out += runs > 1 ? "T" : "F";
    let f = "F";
    for (let z = x; z; z = undefined) {
        f = "T";
    }
    out += f;
    out += !x ? "F" : "T";
    out += x ? "T" : "F";
    return out;
}

function optionalStringPositions(x: string | undefined): string {
    let out = "";
    if (x) {
        out += "T";
    } else {
        out += "F";
    }
    let w = x;
    let seen = "F";
    while (w) {
        seen = "T";
        w = undefined;
    }
    out += seen;
    out += !x ? "F" : "T";
    out += x ? "T" : "F";
    return out;
}

function optionalBooleanPositions(x: boolean | undefined): string {
    let out = "";
    if (x) {
        out += "T";
    } else {
        out += "F";
    }
    out += !x ? "F" : "T";
    out += x ? "T" : "F";
    return out;
}

const nan = 0 / 0;
const inf = 1 / 0;
const numbers: number[] = [0, -0, nan, 1, -1, inf, -inf, 0.5, 5e-324, -5e-324];
for (const x of numbers) {
    console.log("number", x, numberPositions(x), !x, !!x);
}
const strings: string[] = ["", "0", " ", "false", "a", "\u0000"];
for (const x of strings) {
    console.log("string", JSON_like(x), stringPositions(x), !x, !!x);
}
for (const x of [false, true]) {
    console.log("boolean", x, booleanPositions(x), !x, !!x);
}
const optionalNumbers: (number | undefined)[] = [undefined, 0, -0, nan, 1, -1, inf];
for (const x of optionalNumbers) {
    console.log("number | undefined", x, optionalNumberPositions(x), !x, !!x);
}
const optionalStrings: (string | undefined)[] = [undefined, "", "0", " "];
for (const x of optionalStrings) {
    console.log("string | undefined", x === undefined ? "undefined" : JSON_like(x), optionalStringPositions(x), !x, !!x);
}
const optionalBooleans: (boolean | undefined)[] = [undefined, false, true];
for (const x of optionalBooleans) {
    console.log("boolean | undefined", x, optionalBooleanPositions(x), !x, !!x);
}

function JSON_like(s: string): string {
    return "[" + s + "]";
}

// Literal types and unions of literals.
function literals(n: 0 | 1, s: "" | "on", t: "a" | "b" | undefined): string {
    return (n ? "T" : "F") + (s ? "T" : "F") + (t ? "T" : "F") + (!n ? "F" : "T");
}
console.log(literals(0, "", undefined), literals(1, "on", "a"));

// Numeric literals as conditions, and expressions that are not variables
// (evaluated once).
let evaluations = 0;
function next(x: number): number {
    evaluations++;
    return x;
}
if (0) {
    console.log("not reached");
}
if (1) {
    console.log("one");
}
console.log(next(0) ? "T" : "F", next(nan) ? "T" : "F", next(-1) ? "T" : "F", !next(0), evaluations);
const xs: number[] = [0, 2];
console.log(xs[0] ? "T" : "F", xs[1] ? "T" : "F", xs[2] ? "T" : "F", !xs[5]);
let i = 3;
let total = 0;
while (i) {
    total += i;
    i--;
}
console.log(total, i);
let k = 5;
do {
    k -= 2;
} while (k + 1);
console.log(k);
for (let j = 3; j; j--) {
    console.log("j", j);
}

// && and || in conditions: only the truthiness of the operands counts, so
// the operands may have different types.
let tests = 0;
function test(label: string, x: number): number {
    tests++;
    console.log("test", label);
    return x;
}
function words(s: string): string {
    tests++;
    console.log("words", s);
    return s;
}
if (words("") && test("not run", 1)) {
    console.log("not reached");
}
if (words("w") && test("run", 0)) {
    console.log("not reached");
} else {
    console.log("else");
}
if (test("a", 0) || words("b") || test("c", 2)) {
    console.log("one of them");
}
console.log(!(words("") || test("d", nan)), tests);
const label = words("x") && test("e", 1) ? "yes" : "no";
console.log(label);
let count = 0;
while (count < 3 && words("loop")) {
    count++;
}
console.log(count);
const maybe: number | undefined = count > 5 ? 1 : undefined;
if (!maybe && words("ok")) {
    console.log("absent");
}

// Arrays and functions that may be undefined: truthy when present.
function presence(xs: number[] | undefined, f: ((n: number) => number) | undefined): string {
    let out = xs ? "T" : "F";
    if (f) {
        out += "T" + f(1);
    } else {
        out += "F";
    }
    out += !xs ? "!" : "";
    return out;
}
console.log(presence(undefined, undefined), presence([], (n) => n + 1));
