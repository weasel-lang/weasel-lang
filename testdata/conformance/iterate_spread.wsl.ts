// Spread of maps, sets, their iterators, array iterators and strings.
const m = new Map([["a", 1], ["b", 2]]);
const s = new Set([3, 1, 2]);
const xs = [10, 20];
console.log([...m], [...m.keys()], [...m.values()], [...m.entries()]);
console.log([...s], [...s.keys()], [...s.values()], [...s.entries()]);
console.log([...xs.keys()], [...xs.values()], [...xs.entries()]);
console.log([..."abc"], [..."héllo"], [..."a😀e\u0301"].join("|"), [...""]);
console.log(0, ...s, "-", ...m, "-", ...m.keys(), "-", ..."xyz", ...xs.entries());
console.log(...new Map<string, number | null>([["n", null]]), ...new Set<string>(), ...new Set([true]));
console.log(Math.max(...s), Math.min(...m.values()), Math.max(0, ...s, 7, ...xs.keys()), Math.max(...new Set<number>()));
function rest(first: string, ...ns: number[]): string { return first + ns.join("/"); }
console.log(rest("s", ...s), rest("m", ...m.values(), 5, ...s), rest("k", ...xs.keys()));
function pairs(...ps: [string, number][]): number { return ps.length; }
console.log(pairs(...m, ["c", 3], ...m.entries()));
const out: number[] = [];
console.log(out.push(...s, 9, ...s), out.unshift(...m.values()), out, out.splice(1, 2, ...xs.keys(), ...s), out);

// Fresh tuples and arrays.
const e1 = [...m];
const e2 = [...m];
console.log(e1[0] === e2[0]);
for (const e of e1) e[1] += 100;
console.log(e1, m);
// Converted values.
const wide: (string | number)[] = [...s, ...m.keys()];
const opt: (number | undefined)[] = [...s, undefined, ...m.values()];
const optPairs: [string, number | undefined][] = [...m, ["z", undefined]];
const mixedPairs: [string | number, string | number][] = [...m.entries()];
console.log(wide, opt, optPairs, mixedPairs);

// Idioms.
console.log([...m.entries()].map(([k, v]) => k + v), [...new Set([1, 2, 2, 1])]);
console.log([...m].sort(([, a], [, b]) => b - a), new Map([...m].sort(([, a], [, b]) => b - a)));
console.log(new Set([...s, ...new Set([7, 1])]), new Map([...m, ["c", 3], ...new Map([["a", 9]])]));
console.log([...s].filter((x) => x > 1).length, [...m.keys()].join());

// A spread is consumed before what follows it is evaluated.
console.log([...m.keys(), m.set("c", 3).size, ...m.keys(), m.delete("a"), ...m.values()]);
function add(): [string, number] { m.set("d", 4).delete("b"); return ["add", m.size]; }
console.log([...m, add(), ...m]);
console.log(...s, s.add(50).size, ...s, s.delete(3), ...s.values());
console.log([...xs.values(), xs.push(30), ...xs.keys()]);
console.log(Math.max(...s, s.add(1000).size, ...s), rest("r", ...s, s.add(1001).size, ...s));
console.log(xs.push(...xs, ...xs.keys()), xs);
let str = "ab";
function change(): string { str = "cd"; return "|"; }
console.log([...str, change(), ...str]);
let cur = new Set([1]);
function swap(): number { cur = new Set([2, 3]); return 0; }
console.log([...cur, swap(), ...cur], cur);
const holder = { m: new Map([[1, 1]]) };
function other(): [number, number] { holder.m = new Map([[2, 2]]); return [0, 0]; }
console.log([...holder.m, other(), ...holder.m]);
