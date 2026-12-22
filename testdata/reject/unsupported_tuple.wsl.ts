// Tuples (WSL-T-0045) are Go structs, not arrays: what uses one as an array
// is reported, and so are the tuple types without a fixed length.
// @expect WSL2001 @line 31
// @expect WSL2001 @line 32
// @expect WSL2001 @line 33
// @expect WSL2001 @line 34
// @expect WSL2001 @line 37
// @expect WSL2001 @line 40
// @expect WSL2001 @line 41
// @expect WSL2001 @line 42
// @expect WSL2001 @line 44
// @expect WSL2003 @line 48
// @expect WSL2003 @line 49
// @expect WSL2003 @line 50
// @expect WSL2003 @line 51
// @expect WSL2003 @line 52
// @expect WSL2002 @line 53
// @expect WSL2002 @line 54
// @expect WSL2003 @line 56
// @expect WSL2001 @line 59
// @expect WSL2001 @line 60
// @expect WSL2001 @line 61
// @expect WSL2001 @line 64
// @expect WSL2002 @line 67
// @expect WSL2002 @line 68
type Pair = [string, number];
const t: Pair = ["a", 1];
const i = 1;

// Tuple types with optional or rest elements, and the empty tuple.
let optional: [number, string?];
let labelled: [a: number, b?: string];
let rest: [number, ...string[]];
let empty: [] = [];

// A rest parameter of a tuple type.
function args(...xs: [string, number]): void {}

// An index that is not a number literal.
const byName = t[i];
const byExpr = t[1 - 1];
const byString = t["0"];
for (let k = 0; k < t.length; k++) {
    console.log(t[k]);
}

// Array methods, loops and spreads.
const mapped = t.map((x) => x);
t.forEach((x) => {});
t.push(2);
const joined = t.join();
const read = t.slice;
for (const x of t) {}
const copied = [...t];
const ts: Pair[] = [t];
const concat = ts.concat(ts, t);

// A union of different tuple types, and of a tuple and another type.
let either: [number] | [string, number];
let other: Pair | number[];
let mixed: Pair | string;

// An element without a representation.
let element: [WeakMap<object, number>, number];

// A tuple is always truthy, and has no arithmetic or text.
if (t) {}
console.log(`${t}`);
