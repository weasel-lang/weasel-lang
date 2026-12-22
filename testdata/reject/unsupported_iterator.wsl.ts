// Iterators (WSL-T-0047): keys(), values() and entries() are supported only
// as operands that consume them at once (WSL-I-0006 decision C). Storing,
// returning, passing, printing and comparing one, its own methods, array
// patterns over maps and sets, and the forms of Array.from left out.
// @expect WSL2001 @line 60
// @expect WSL2001 @line 64
// @expect WSL2001 @line 64
// @expect WSL2001 @line 65
// @expect WSL2001 @line 66
// @expect WSL2001 @line 67
// @expect WSL2001 @line 69
// @expect WSL2001 @line 70
// @expect WSL2001 @line 71
// @expect WSL2001 @line 72
// @expect WSL2001 @line 73
// @expect WSL2001 @line 73
// @expect WSL2001 @line 74
// @expect WSL2001 @line 74
// @expect WSL2001 @line 75
// @expect WSL2001 @line 75
// @expect WSL2001 @line 76
// @expect WSL2001 @line 77
// @expect WSL2001 @line 78
// @expect WSL2001 @line 79
// @expect WSL2001 @line 80
// @expect WSL2001 @line 81
// @expect WSL2001 @line 83
// @expect WSL2001 @line 84
// @expect WSL2001 @line 85
// @expect WSL2003 @line 86
// @expect WSL2003 @line 87
// @expect WSL2003 @line 88
// @expect WSL2003 @line 89
// @expect WSL2003 @line 89
// @expect WSL2003 @line 90
// @expect WSL2003 @line 91
// @expect WSL2003 @line 92
// @expect WSL2003 @line 93
// @expect WSL2003 @line 94
// @expect WSL2003 @line 95
// @expect WSL2003 @line 96
// @expect WSL2003 @line 98
// @expect WSL2003 @line 100
// @expect WSL2003 @line 101
// @expect WSL2003 @line 103
// @expect WSL2003 @line 104
// @expect WSL2003 @line 105
// @expect WSL2001 @line 106
// @expect WSL2001 @line 107
// @expect WSL2001 @line 108
// @expect WSL2001 @line 109
// @expect WSL2001 @line 110
// @expect WSL2001 @line 111
// @expect WSL2001 @line 112
const m = new Map<string, number>([["a", 1]]);
const s = new Set([1, 2]);
const xs = [1, 2, 3];
const c = xs.length > 2;
let om: Map<string, number> | undefined = c ? m : undefined;
const it = m.keys();
it.next();
for (const k of it) console.log(k);
console.log([...it], it, Array.from(it), new Set(it));
function f(): MapIterator<string> { return m.keys(); }
function g() { return s.values(); }
function h(i: Iterable<number>): void { for (const x of i) console.log(x); }
h(xs.values());
h(s);
m.keys().next();
m.keys().map((k) => k);
for (const x of xs.values().filter((x) => x > 1)) console.log(x);
console.log([...xs.entries().take(2)]);
console.log(m.keys(), xs.entries());
console.log(m.keys() === m.keys());
for (const k of c ? m.keys() : m.keys()) console.log(k);
console.log([...(om?.keys() ?? [])]);
console.log(Array.from(om?.values() ?? []));
m[Symbol.iterator]();
for (const x of xs[Symbol.iterator]()) console.log(x);
const [first] = s;
const [e1] = m;
let a0 = 0;
[a0 = 1] = s;
const [f1] = s.values();
function pp([q]: Set<number>): void { console.log(q); }
const keys = xs.keys;
const kk = m.entries;
const from = Array.from;
console.log(Array.of(1), Array.isArray(xs));
Array.from(xs, (x) => x, 1);
Array.from({ length: 2 });
Array.from({ length: 2, 0: 1 }, () => 1);
Array.from({ length: 2 }, (x: number) => x);
Array.from({ length: 2 }, (x, i) => { console.log(x); return i; });
Array.from({ length: 2 }, (_, i = 3) => i);
Array.from({ length: 2 }, (...r) => r.length);
function sq(x: number): number { return x * x; }
Array.from({ length: 2 }, sq);
const al = { length: 2 };
Array.from(al, () => 1);
Array.from([1, 2] as const);
const tup: [number, string] = [1, "a"];
Array.from(tup);
for (const e of tup.entries()) console.log(e);
Array?.from(xs);
const t = { ...m.keys() };
const obj = { it: s.values() };
const arr = [m.keys()];
const n = [...m.keys()].length + m.keys().toArray().length;
const u = om && om.keys();
const w = typeof m.keys();
throw m.keys();
