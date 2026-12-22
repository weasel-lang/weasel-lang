// for…in over dictionaries (WSL-T-0048): the order of the keys, changes to
// the dictionary during the loop, closures, and every exit.
const show = (name: string, d: Record<string, number>, body: (k: string, i: number) => void): void => {
  const seen: string[] = [];
  let i = 0;
  for (const k in d) { seen.push(k); body(k, i++); }
  console.log(name, seen.join(" "), d);
};
const make = (): Record<string, number> => ({ a: 1, b: 2, c: 3, 5: 5, 7: 7 });
let d = make();
show("added", d, (k) => { d[k + "x"] = 1; });
d = make();
show("added indices", d, (_k, i) => { d[i] = 1; d[6] = 1; d[100 + i] = 1; });
d = make();
show("deleted next", d, (k) => { if (k === "a") delete d.b; });
d = make();
show("deleted and set again", d, (k) => { if (k === "a") { delete d.b; d.b = 9; } });
d = make();
show("deleted itself", d, (k) => { delete d[k]; d[k] = 1; });
d = make();
show("variable replaced", d, () => { d = { zz: 1 }; });
d = { a: 1, toString: 1, ["__proto__"]: 4, constructor: 2 };
show("inherited names", d, () => { for (const k of ["toString", "__proto__"]) delete d[k]; });

d = make();
const fs: (() => string)[] = [];
outer: for (let k in d) {
  if (k === "7") continue;
  const orig = k;
  fs.push(() => k + orig);
  k += "!";
  for (const j in d) {
    if (j === "b") continue outer;
    if (k === "c!") break outer;
  }
}
console.log(fs.map((f) => f()));
const find = (o: Record<string, number>, v: number): string | undefined => {
  for (const k in o) if (o[k] === v) return k;
  return undefined;
};
console.log(find(make(), 2), find(make(), 77), find({}, 1));
const withFinally = (): string => {
  for (const k in d) {
    try { if (k === "a") return k; } finally { console.log("finally", k); }
  }
  return "none";
};
console.log(withFinally());
try {
  for (const k in d) { if (k === "b") throw new Error(k); }
} catch (e) {
  if (e instanceof Error) console.log(e.message);
}
for (const k in d) { const v = d[k]; if (v !== undefined && v > 2) delete d[k]; }
console.log(d);

// A dictionary that may be undefined or null: such a loop does nothing.
const pick = (n: number): Record<string, number> | null | undefined => (n === 0 ? { a: 1 } : n === 1 ? null : undefined);
const nested: Record<string, Record<string, number> | null> = { a: { x: 1 }, b: null };
for (const [i, name] of ["a", "b", "c"].entries()) {
  for (const k in pick(i)) console.log(i, k);
  for (const k in nested[name]) console.log(name, k);
}
