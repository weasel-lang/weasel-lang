// Each object keeps its own property order, as in JavaScript: the order
// written in its literal, with an optional property that is first assigned
// later appended, and an assignment to a property it has keeping its place.

interface Opts { a?: number; b?: string; c?: boolean }

// Optional properties added in different orders to objects of one struct.
const o1: Opts = {};
const o2: Opts = { c: true };
const o3: Opts = { b: "three", a: 3 };
o1.b = "first";
o1.a = 1;
o2.a = 2;
o2.b = "two";
o2.c = false;
o3.c = true;
o3.a = 33;
console.log(o1, o2, o3);
console.log([o1, o2, o3]);
console.log("%j", o2);

// The receiver is evaluated once, and the property added where the
// assignment happens.
let calls = 0;
const pool: Opts[] = [{}, { c: false }];
function pick(): Opts {
    calls++;
    const o = pool[calls % 2];
    return o === undefined ? {} : o;
}
pick().b = "x";
pick().a = 1;
pick().a = 2;
pick().b = "y";
console.log(pool, calls);

// Assignments as values, in conditions and in closures.
const v1: Opts = {};
console.log((v1.c = true), v1);
const v2: Opts = {};
if ((v2.b = "cond") === "cond" && v2.c === undefined) v2.a = 1;
console.log(v2);
const v3: Opts = {};
const later = (): number => {
    v3.b = "closure";
    return 5;
};
v3.a = later();
console.log(v3);
const v4: Opts = {};
const which = calls > 100 ? (v4.a = 1) : (v4.c = false) ? 2 : 3;
console.log(v4, which);

// Objects in an array, each given properties in its own order.
const items: Opts[] = [{}, { b: "b" }, { c: true, a: 0 }];
for (const it of items) {
    it.a = 9;
    it.b = "set";
}
console.log(items);
console.log(...items);

// One struct for structurally equal types, whose literals write different
// orders: every object still prints in its own.
interface PointA { x: number; y: number }
type PointB = { y: number; x: number };
const pa: PointA = { x: 1, y: 2 };
const pb: PointB = { y: 3, x: 4 };
const pc = { x: 5, y: 6 };
const all: PointA[] = [pa, pb, pc];
console.log(all);

// Required properties assigned later keep their place.
const pd: PointB = { y: 7, x: 8 };
pd.y = 70;
pd.x = 80;
console.log(pd);

// Literals with side effects, written out of declaration order.
let log = "";
function note(s: string, n: number): number {
    log += s;
    return n;
}
interface Rec { first: number; second: number; third?: number }
const r1: Rec = { second: note("2", 2), third: note("3", 3), first: note("1", 1) };
const r2: Rec = { first: note("a", 1), second: note("b", 2) };
r2.third = note("c", 3);
console.log(r1, r2, log);

// Nested objects with optional properties added later.
interface Outer { name: string; inner?: Opts; list?: Opts[] }
const outer: Outer = { name: "outer" };
outer.list = [o1, o2];
outer.inner = { c: false };
outer.inner.a = 1;
console.log(outer);
