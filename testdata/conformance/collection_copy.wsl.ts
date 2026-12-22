// new Map and new Set from any iterable.
const m = new Map([["a", 1], ["b", 2]]);
const s = new Set([3, 1, 2]);
const xs = ["x", "y", "x"];
console.log(new Map(m), new Map(m.entries()), new Map(xs.entries()), new Map(s.entries()));
console.log(new Set(s), new Set(s.values()), new Set(s.keys()), new Set(m.keys()), new Set(m.values()), new Set(xs.values()), new Set(xs.keys()), new Set("hello"));
console.log(new Set(m), new Set(m.entries()).size, new Set(xs.entries()));
const copy = new Map(m);
copy.set("c", 3).delete("a");
const scopy = new Set(s);
scopy.add(9).delete(3);
console.log(m, copy, copy === m, s, scopy);
const pairSet = new Set<[string, number]>([["p", 1], ["q", 2]]);
const inner = new Map<string, readonly [number, boolean]>([["i", [1, true]]]);
console.log(new Map(pairSet), new Map(inner.values()), new Map(pairSet.values()));
console.log(new Map(Array.from(m, ([k, v]): [number, string] => [v, k])), new Map(xs.map((x, i) => [x, i] as const)));
interface Item { id: string; n: number }
const items: Item[] = [{ id: "i1", n: 1 }, { id: "i2", n: 2 }];
const byId = new Map(items.map((x): [string, Item] => [x.id, x]));
console.log(byId, new Map(byId).get("i1") === items[0], new Set(byId.values()));
// Wider types: only the entries are converted.
const wm: Map<string | number, number | undefined> = new Map(m);
const ws: Set<string | number> = new Set(s);
const wk = new Set<string | number>(m.keys());
const we = new Map<string, number | null>(m.entries());
const wp = new Map<string | number, number | string>(pairSet);
wm.set(5, undefined); ws.add("s"); wk.add(1); we.set("n", null);
console.log(wm, ws, wk, we, wp);
const lit: "a" | "b" = "a";
const narrow = new Set([lit]);
const widened: Set<string> = new Set<string>(narrow);
widened.add("other");
console.log(narrow, widened);
// Merging, with later entries winning but keeping the first position.
const b = new Map([["b", 20], ["z", 26]]);
const one: [string, number] = ["one", 1];
console.log(new Map([...m, ...b]), new Map([...m, ["a", 0], one, ...b.entries(), ...pairSet]), new Map([one, one]));
console.log(new Map([...m, ["n", m.set("late", 1).size], ...m]));
function effect(): [string, number] { m.delete("late"); return ["e", m.size]; }
console.log(new Map([...m, effect(), ...m]), new Map([one, effect(), ["k", one[1]++], ["l", one[1]]]));
console.log(new Map(new Map(new Map<string, number>())), new Set(new Set<string>()), new Set(""));
const nan = new Set([NaN, 0, -0]);
console.log(new Set(nan), new Set([...nan, -0, NaN]), new Set([-0, 1].values()));
const del = new Set<number>();
for (let i = 0; i < 100; i++) del.add(i);
for (let i = 0; i < 90; i++) del.delete(i);
const again = new Set(del);
for (let i = 0; i < 5; i++) again.add(i);
console.log(again.size, ...again);
console.log([...new Map([...m].map(([k, v]) => [v, k] as const))]);
