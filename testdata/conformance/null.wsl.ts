// null: T | null, T | null | undefined, narrowing, ?? and truthiness.

// Printing null and undefined, alone and in optional values.
const pair: (number | null | undefined)[] = [null, undefined];
console.log(null, undefined, pair);
let found: string | null = null;
console.log(found, found === null, found === undefined);
found = "here";
console.log(found, found === null);

// Functions returning null.
function indexOf(xs: number[], target: number): number | null {
    for (let i = 0; i < xs.length; i++) {
        if (xs[i] === target) return i;
    }
    return null;
}
const values = [3, 1, 4, 1, 5];
const at4 = indexOf(values, 4);
const at9 = indexOf(values, 9);
console.log(at4, at9);
if (at4 !== null) console.log("4 is at", at4 + 0);
if (at9 === null) console.log("9 is missing", at9);

function parse(s: string): boolean | null {
    if (s === "yes") return true;
    if (s === "no") return false;
    return null;
}
console.log(parse("yes"), parse("no"), parse("maybe"));

// null and undefined in the same T | null | undefined variable.
function lookup(key: number): string | null | undefined {
    if (key === 0) return undefined;
    if (key === 1) return null;
    return "value " + key;
}
for (let k = 0; k < 3; k++) {
    const v = lookup(k);
    console.log(k, v, v === null, v === undefined, v == null, v != null, v !== null, v !== undefined);
    if (v === undefined) {
        console.log("  undefined:", v);
    } else if (v === null) {
        console.log("  null:", v);
    } else {
        console.log("  string:", v + "!");
    }
    if (v == null) {
        console.log("  nullish:", v);
    } else {
        console.log("  present:", v);
    }
    if (v !== undefined) {
        // narrowed to string | null
        const w: string | null = v;
        console.log("  not undefined:", w);
    }
    if (v !== null) {
        // narrowed to string | undefined
        const w: string | undefined = v;
        console.log("  not null:", w);
    }
}
let both: number | null | undefined;
console.log(both, both === undefined);
both = null;
console.log(both, both === null);
both = 0;
console.log(both, both === 0);
both = undefined;
console.log(both);

// Strict equality keeps null and undefined apart; == null matches both.
console.log(null === null, undefined === undefined, null == undefined, undefined == null);
function same(a: number | null, b: number | undefined): boolean {
    return a === b;
}
console.log(same(null, undefined), same(1, 1), same(null, 1), same(2, undefined));
function eqNullish(a: number | null | undefined, b: number | null | undefined): boolean {
    return a === b;
}
console.log(eqNullish(null, null), eqNullish(undefined, undefined), eqNullish(null, undefined), eqNullish(0, -0), eqNullish(0 / 0, 0 / 0));
function eqMixed(a: number | null, b: number | null | undefined, c: number): string {
    return `${a === b} ${b === c} ${a === c} ${a !== b}`;
}
console.log(eqMixed(null, null, 0), eqMixed(null, undefined, 1), eqMixed(5, 5, 5), eqMixed(5, 6, 6));
const plain = 7;
console.log(plain == null, plain != null, plain === null);

// Reference representations: arrays and functions that may be null.
function firstRow(rows: number[][]): number[] | null {
    if (rows.length === 0) return null;
    return rows[0] ?? null;
}
const row = firstRow([[1, 2], [3]]);
const noRow = firstRow([]);
console.log(row, noRow, row === null, noRow === null, noRow === undefined);
if (row !== null) console.log(row.length);
let callback: ((n: number) => number) | null = null;
console.log(callback === null);
callback = (n) => n * 2;
if (callback !== null) console.log(callback(21));
function maybeList(k: number): string[] | null | undefined {
    if (k === 0) return undefined;
    if (k === 1) return null;
    return ["a", "b"];
}
for (let k = 0; k < 3; k++) {
    const list = maybeList(k);
    console.log(list, list === null, list === undefined, list == null);
    if (list != null) console.log(list.length);
    if (list !== undefined) {
        const l2: string[] | null = list;
        console.log(" ", l2);
    }
}
function sameList(a: number[] | null, b: number[] | undefined): boolean {
    return a === b;
}
const shared = [1];
console.log(sameList(null, undefined), sameList(shared, shared), sameList(shared, [1]));

// Arrays with null elements.
const holes: (number | null)[] = [1, null, 3];
console.log(holes, holes.length, holes[1], holes[1] === null, holes[5], holes[5] === undefined);
holes.push(null);
holes[0] = null;
console.log(holes);
let total = 0;
for (const h of holes) {
    if (h !== null) total += h;
}
console.log("total", total);
const h1 = holes[2];
if (h1 !== undefined && h1 !== null) console.log("h1", h1 + 1);
if (h1 != null) console.log("h1 again", h1 * 2);
const names: (string | null)[] = ["a", null];
console.log(names, names[0] ?? "-", names[1] ?? "-", names[2] ?? "-");
const nested: (number[] | null)[] = [[1], null];
console.log(nested, nested[1] === null, nested[2] === undefined, nested[1] ?? [0]);
const mixed: (boolean | null | undefined)[] = [true, null, undefined, false];
console.log(mixed, mixed[1], mixed[2], mixed[9]);
const grid: (number | null)[][] = [[1, null], [], [null]];
console.log(grid);

// ?? treats null like undefined; chains.
function orDefault(x: number | null, d: number): number {
    return x ?? d;
}
console.log(orDefault(null, 5), orDefault(0, 5), orDefault(-0, 5));
function chain(a: string | null, b: string | undefined, c: string | null | undefined): string {
    return a ?? b ?? c ?? "none";
}
console.log(chain(null, undefined, null), chain(null, "b", "c"), chain("a", "b", "c"), chain(null, undefined, "c"), chain(null, undefined, undefined));
function firstPresent(a: number | null, b: number | null): number | null {
    return a ?? b;
}
console.log(firstPresent(null, null), firstPresent(null, 2), firstPresent(1, 2));
let counter: number | null = null;
counter ??= 10;
console.log(counter);
counter ??= 20;
console.log(counter);
let label: string | null | undefined = undefined;
label ??= "set";
console.log(label);
let bump = 0;
function next(): number {
    bump++;
    return bump;
}
function lazy(x: number | null): number {
    return x ?? next();
}
console.log(lazy(1), lazy(null), lazy(2), lazy(null), bump);
const nn: number | null = null;
nn ?? next();
console.log("?? as a statement runs for null", bump);

// Truthiness of null.
function truth(x: number | null): string {
    return x ? "truthy" : "falsy";
}
console.log(truth(null), truth(0), truth(1), truth(0 / 0));
function truthS(x: string | null | undefined): string {
    if (x) return "yes";
    return !x ? "no" : "?";
}
console.log(truthS(null), truthS(undefined), truthS(""), truthS("x"));
function truthList(xs: number[] | null): boolean {
    return !xs;
}
console.log(truthList(null), truthList([]));
function truthNullishList(xs: number[] | null | undefined): string {
    return xs ? "list" : "none";
}
console.log(truthNullishList(null), truthNullishList(undefined), truthNullishList([]));

// && and || return the operand itself: null where JavaScript does.
function orElse(x: number | null): number {
    return x || 42;
}
console.log(orElse(null), orElse(0), orElse(7));
function andThen(x: number | null): number | null {
    return x && x + 1;
}
console.log(andThen(null), andThen(0), andThen(5));
function lengthOf(xs: number[] | null): number | null {
    return xs && xs.length;
}
console.log(lengthOf(null), lengthOf([1, 2]));
function nameOr(s: string | null): string | null {
    const r = s || null;
    return r;
}
console.log(nameOr(""), nameOr("n"), nameOr(null));
function both2(a: string | null, b: string | undefined): string | null | undefined {
    return a && b;
}
console.log(both2(null, "b"), both2("a", undefined), both2("a", "b"), both2("", "b"));

// Conditionals and assignments with null.
function pick(flag: boolean): number | null {
    return flag ? 1 : null;
}
console.log(pick(true), pick(false));
let slot: number | null = pick(false);
slot = slot === null ? 0 : slot + 1;
console.log(slot);
const choice: string | null | undefined = slot > 0 ? "pos" : slot < 0 ? null : undefined;
console.log(choice);

// A function that may return null or undefined returns undefined at its end.
function endsUndefined(b: boolean): number | null | undefined {
    if (b) return 1;
}
function endsUndefinedList(b: boolean): number[] | null | undefined {
    if (b) return null;
}
console.log(endsUndefined(true), endsUndefined(false), endsUndefinedList(true), endsUndefinedList(false));

// && and || on arrays that may be null or undefined.
function lenOf(xs: number[] | null | undefined): number | null | undefined {
    return xs && xs.length;
}
console.log(lenOf(null), lenOf(undefined), lenOf([1, 2]));
function orEmpty(xs: string[] | null | undefined): string[] {
    return xs || [];
}
console.log(orEmpty(null), orEmpty(undefined), orEmpty(["z"]));

// Reading elements that may be null, and narrowing the read.
function firstOf(xs: (number | null)[]): string {
    const h = xs[0];
    return h === undefined ? "none" : h === null ? "null" : "num " + h;
}
console.log(firstOf([]), firstOf([null]), firstOf([3]));
const lists: (number[] | null)[] = [[1], null];
for (const l of lists) console.log(l, l === null ? 0 : l.length);
const l0 = lists[0];
if (l0 != null) console.log("first list", l0.length);
