// Destructuring assignments (WSL-T-0033): to variables, properties and
// elements, with defaults, nesting and rest elements, as statements, as
// values, and in the clauses of a for loop.
interface Pair {
    first: number;
    second: number;
    note?: string;
}
let first = 0;
let second = 0;
let note = "";
const pair: Pair = { first: 1, second: 2 };
({ first, second, note = "no note" } = pair);
console.log(first, second, note);
({ first: second, second: first } = pair);
console.log(first, second);

// Nested patterns, and an object rest element.
interface Outer {
    inner: Pair;
    list: number[];
    tag: string;
}
const outer: Outer = { inner: { first: 3, second: 4, note: "n" }, list: [5, 6, 7], tag: "t" };
let tail: number[] = [];
({ inner: { first, note = "?" }, list: [second = -1, ...tail] } = outer);
console.log(first, note, second, tail);
let restOfOuter: { list: number[]; tag: string } = { list: [], tag: "" };
let inner: Pair = pair;
({ inner, ...restOfOuter } = outer);
console.log(inner === outer.inner, restOfOuter, restOfOuter.list === outer.list);

// Properties of objects that may gain an optional property (their order
// follows the assignment).
interface Rec {
    id: number;
    label?: string;
    extra?: number;
}
const rec: Rec = { id: 1 };
const labels: string[] = ["x", "y"];
[rec.label = "none"] = labels;
({ id: rec.extra } = { id: 9 });
console.log(rec);
const rec2: Rec = { id: 2 };
({ first: rec2.extra, note: rec2.label = "dflt" } = pair);
console.log(rec2);

// Swaps and rotations.
let a = 1;
let b = 2;
let c = 3;
[a, b, c] = [c, a, b];
console.log(a, b, c);
const nums: number[] = [10, 20, 30];
let i0 = 0;
let i1 = 2;
let t0: number | undefined;
let t1: number | undefined;
[t0, t1] = [nums[i0], nums[i1]];
console.log(t0, t1);

// As a value: the value is the source.
let x = 0;
const src: Pair = { first: 5, second: 6 };
const same = ({ first: x } = src);
console.log(same === src, x);

// In the clauses of a for loop.
let lo = 0;
let hi = 1;
const seq: number[] = [];
for ([lo, hi] = [0, 1]; seq.length < 8; [lo, hi] = [hi, lo + hi]) {
    seq.push(lo);
}
console.log(seq);
