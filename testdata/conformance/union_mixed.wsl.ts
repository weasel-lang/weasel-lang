// Mixed unions of primitives (WSL-T-0039): string | number and the like,
// with null and undefined too, are a Go any narrowed by typeof. Functions
// taking and returning them; narrowing in if, early returns, &&, || and ?:,
// by === undefined and null, and by truthiness; equality across members
// (NaN and -0 included); template literals, + with a string, String and
// Number; ??, ||, &&; switch on a mixed value; assignments that convert in
// and out of the union.

function show(x: string | number): string {
    if (typeof x === "string") {
        return "string " + x.trim();
    }
    return "number " + x.toFixed(1);
}
console.log(show(" a "), show(1.25), show(-0));

type Val = string | number | boolean;
function fmt(v: Val): string {
    if (typeof v === "number") return v.toFixed(2);
    if (typeof v !== "string") return v ? "T" : "F";
    return v;
}
function size(v: string | number): number {
    return typeof v === "string" && v !== "" ? 1 : typeof v === "number" ? v * 2 : 0;
}
function first(v: string | number | undefined, d: string | number = "default"): string | number {
    return v ?? d;
}
function opt(v?: string | number): string {
    if (v === undefined) return "none";
    return typeof v + ":" + v;
}
function pick(b: boolean) {
    return b ? 1 : "one";
}
console.log(fmt(1), fmt("x"), fmt(true), size("a"), size(""), size(4), first(undefined), first(0), first(undefined, 5));
console.log(opt(), opt(3), opt("s"), pick(true), pick(false), typeof pick(true));

function early(v: string | number | boolean | null): string {
    if (v === null) return "null";
    if (typeof v === "boolean") return v ? "t" : "f";
    if (typeof v === "string") return v;
    return (v * 2).toString();
}
console.log(early(null), early(true), early("s"), early(21));

// Every falsy and some truthy values, with typeof, strings, truthiness and
// comparisons with null and undefined.
const values: (string | number | boolean | undefined | null)[] = [1, "a", true, undefined, null, -0, 0 / 0, "", false, 0, "0", 1e21, -1.5];
for (const v of values) {
    console.log(typeof v, v, `${v}`, "v=" + v, String(v), Number(v), v ? "truthy" : "falsy", !v, v === undefined, v === null, v == null, v != null);
}

// Equality across members: different types are never equal, NaN is not
// equal to itself, -0 equals 0.
function sn(i: number): string | number {
    return i === 0 ? 1 : "1";
}
function nb(i: number): number | boolean {
    return i === 0 ? 1 : true;
}
const a = sn(0);
const b = sn(1);
const c = nb(0);
const n: number = 1;
console.log(a === b, a === c, a === n, a === 1, a !== "1", b === "1", c === true, nb(1) === true);
let x: string | number | null | undefined = 0 / 0;
console.log(x === x, x !== x);
x = -0;
console.log(x === 0, x === -0, x, `${x}`);
x = null;
console.log(x === null, x === undefined, x == null);
x = undefined;
console.log(x === null, x === undefined, x == null);

// Values that may be null or undefined meet mixed unions.
function src(i: number): string | number | null | undefined {
    switch (i) {
        case 0:
            return 1;
        case 1:
            return "s";
        case 2:
            return null;
        case 3:
            return undefined;
    }
    return 0 / 0;
}
function optS(s: string | undefined): string {
    return s === undefined ? "U" : "S" + s;
}
function nulS(s: string | null): string {
    return s === null ? "N" : "S" + s;
}
function bothS(s: string | null | undefined): string {
    return s === null ? "N" : s === undefined ? "U" : "S" + s;
}
for (let i = 0; i < 5; i++) {
    const v = src(i);
    const o: number | undefined = i === 0 ? 1 : undefined;
    const ns: string | null = i === 1 ? "s" : null;
    const nn: boolean | null | undefined = i === 2 ? null : i === 3 ? undefined : true;
    console.log(i, v === o, v === ns, v === nn, o === v, ns !== v);
    if (typeof v !== "number") {
        console.log(bothS(v));
        if (v !== null) console.log(optS(v));
        if (v !== undefined) console.log(nulS(v));
    } else {
        console.log(v + 1);
    }
    let w: string | number | boolean | null | undefined = o;
    w = ns;
    console.log(w);
    w = nn;
    console.log(w, typeof w, w === v, w ?? "nullish");
}

// switch on a mixed value: each case converts to the union.
function kind(v: string | number | boolean | null): string {
    switch (v) {
        case 1:
        case "one":
            return "one";
        case true:
            return "yes";
        case null:
            return "null";
        case 0:
            return "zero";
        default:
            return "other:" + v;
    }
}
console.log(kind(1), kind("one"), kind(true), kind(null), kind(-0), kind(false), kind(0 / 0), kind("1"));

// Assignments, compound assignments and logical operators.
let y: string | number = 1;
y++;
y += 2;
console.log(y, typeof y);
y = "s";
y += 1;
console.log(y);
let z: string | number | undefined;
z ??= 4;
let w2: string | number = 5;
w2 = w2 || "zero";
let e: string | number = "";
e = e || 7;
console.log(z, w2, e, w2 && "and", e && "and2");
let acc = "";
const parts: (string | number | boolean | null | undefined)[] = ["a", 1, null, undefined, false, -0, 1e21, 0.1];
for (const p of parts) acc += p;
console.log(acc, `${parts[1]}|${parts[2]}|${parts[3]}|${parts[9]}`);

// Literal types are members too.
const lit: "a" | 1 | true = 1 as const;
const lits: ("a" | 1 | true)[] = ["a", 1, true, 1];
console.log(lit, typeof lit, lits, lits.indexOf(1), lits.includes(true), lits.lastIndexOf(1));

// && and || whose operands have different types give mixed unions; the
// left operand, when it decides, is the value itself (NaN, -0, "" and
// undefined included).
function num(i: number): number {
    return [0, -0, 0 / 0, 5][i % 4] ?? 1;
}
function str(i: number): string {
    return ["", "a"][i % 2] ?? "z";
}
function optNum(i: number): number | undefined {
    return i % 3 === 0 ? undefined : num(i);
}
function nullStr(i: number): string | null {
    return i % 3 === 0 ? null : str(i);
}
for (let i = 0; i < 8; i++) {
    const n = num(i);
    const s = str(i);
    const flag = i % 2 === 0;
    const o = optNum(i);
    const ns = nullStr(i);
    const r1 = n && s;
    const r2 = s || n;
    const r3 = flag && n;
    const r4 = o && s;
    const r5 = ns || n;
    const r6 = n || s || flag;
    console.log(i, r1, r2, r3, r4, r5, r6, typeof r1, typeof r4);
    let m: string | number | boolean | null | undefined = r4;
    m = m || r5;
    m = m && ns;
    console.log(m, m ?? "nullish", m === ns);
}
