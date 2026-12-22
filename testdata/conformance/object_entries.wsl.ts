// Object.keys, Object.values and Object.entries of dictionaries: new arrays
// in JavaScript's key order, of what the dictionary holds at the call.
const d: Record<string, number> = { b: 1, "2": 2, a: 3, "1": 4, "x-y": 5, "01": 6 };
console.log(Object.keys(d), Object.values(d));
console.log(Object.entries(d));

// Keys deleted and set again: an integer-like key keeps its place, another
// goes last.
delete d["b"];
d["b"] = 9;
delete d["2"];
d[2] = 7;
console.log(Object.keys(d).join(), Object.values(d).join());

// The entries are a snapshot, in a loop and as a value.
for (const [k, v] of Object.entries(d)) {
  console.log(k, v);
  if (k === "1") {
    d["new"] = 1;
    delete d["a"];
    d["b"] = 100;
  }
}
const before = Object.entries(d);
delete d["new"];
for (const e of before) {
  e[1] += 1;
}
console.log(before, d);
for (const [, v] of Object.entries(d)) console.log(v);
for (let [k, v] of Object.entries(d)) {
  k += "!";
  v++;
  console.log(k, v);
}
const later: (() => string)[] = [];
for (const [k, v] of Object.entries(d)) later.push(() => k + v);
console.log(later.map((f) => f()));
for (const k of Object.keys(d)) delete d[k];
console.log(d, Object.keys(d).length === 0, Object.entries(d));

// The common idioms.
const counts: Record<string, number> = {};
for (const w of "the cat the dog a cat the end".split(" ")) counts[w] = (counts[w] ?? 0) + 1;
console.log(Object.entries(counts).sort(([, a], [, b]) => b - a).slice(0, 3));
console.log(Object.entries(counts).map(([k, v]) => `${k}=${v}`).join("&"));
console.log(Object.keys(counts).sort(), Object.values(counts).reduce((a, b) => a + b, 0));
console.log(Object.keys(counts).map((k) => counts[k]), Math.max(...Object.values(counts)));
console.log(Object.entries(counts).find(([, v]) => v === 2), Object.values(counts).includes(9));
const m = new Map(Object.entries(counts));
console.log(m, new Map(Object.entries(Object.fromEntries(m))));
console.log(new Set(Object.values(counts)), new Set(Object.keys(counts)));
console.log(Array.from(Object.entries(counts), ([k, v], i) => k + v + i));
console.log(...Object.entries(counts), ...Object.keys(counts));
const more: [string, number][] = [...Object.entries(counts), ["q", 1]];
console.log(more, [...Object.keys(counts), ...Object.values(counts)]);

// Values of other types, and arrays of the type the context expects.
const u: Record<string, number | null | undefined | string> = { a: undefined, 7: null, c: "s", d: 1 };
console.log(Object.keys(u), Object.values(u), Object.entries(u));
const n: Record<string, number | null> = { a: null, b: 1 };
console.log(Object.values(n), Object.entries(n));
const lit: Record<string, "x" | "y"> = { p: "x", q: "y" };
for (const [k, v] of Object.entries(lit)) {
  const c: "x" | "y" = v;
  console.log(k, c);
}
const wide: (number | string)[] = Object.values(counts);
const wideEntries: [string, number | string][] = Object.entries(counts);
wide.push("w");
wideEntries.push(["w", "w"]);
console.log(wide, wideEntries, Object.entries<number | null>(counts)[0]);
for (const [k, v] of Object.entries<number | string>(counts)) console.log(k, typeof v);

// References: the arrays are new, what they hold is shared.
const refs: Record<string, number[]> = { a: [1] };
const first = Object.entries(refs)[0];
if (first) {
  first[1].push(2);
  first[0] = "z";
}
Object.values(refs).pop();
console.log(refs, first, Object.values(refs)[0] === refs["a"]);
const nested: Record<string, Record<string, number>> = { x: { b: 1, 3: 2 }, y: {} };
for (const [k, inner] of Object.entries(nested)) {
  for (const [k2, v] of Object.entries(inner)) console.log(k, k2, v);
}

// The order of evaluation.
const add = (k: string): number => {
  nested[k] = {};
  return Object.keys(nested).length;
};
console.log(Object.keys(nested), add("0"), Object.keys(nested), add("z"), Object.entries(nested).length);
let current: Record<string, number> = { a: 1 };
const swap = (): number => {
  current = { s: 2, t: 3 };
  return 0;
};
console.log(Object.values(current), swap(), Object.values(current));
{
  const Object = { keys: (x: number): number => x + 1 };
  console.log(Object.keys(2));
}
