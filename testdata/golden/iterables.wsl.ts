// Iterables: keys(), values() and entries(), spread, Array.from and copies
// of maps and sets are Go iterators, consumed where they stand. An entry that
// a pattern takes apart allocates no tuple.
const xs = ["a", "b"];
const m = new Map([["x", 1], ["y", 2]]);
const s = new Set([3, 1, 2]);
for (const [i, x] of xs.entries()) {
    console.log(i, x);
}
for (const [k, v] of m.entries()) {
    console.log(k, v);
}
for (const entry of xs.entries()) {
    console.log(entry);
}
for (const k of m.keys()) {
    console.log(k);
}
const all = [...m, ...m.entries()];
const mixed: (string | number)[] = [...s, ...m.keys(), ..."hi"];
console.log(all, mixed, Math.max(...s), ...xs.keys());
console.log(Array.from(s), Array.from(s, (x, i) => x * i), Array.from(m, ([k, v]) => k + v));
console.log(Array.from({ length: xs.length }, (_, i) => i * 2));
const copy = new Map(m);
const wide = new Map<string, number | null>(m);
const merged = new Map([...m, ["z", 3], ...copy.entries()]);
console.log(copy, wide, merged, new Map(xs.entries()), new Set(s), new Set("abc"));
