// Dictionaries (WSL-T-0048) as values: every place one can be held in, the
// types of values it can hold, and reads narrowed to them.
interface P { x: number; o?: { p: string } }
interface Config {
  name: string;
  opts?: Record<string, string | number | boolean>;
  tags: { [tag: string]: string[] };
}
interface Tree { name: string; kids: Record<string, Tree> }
interface Frozen { readonly [key: string]: number }
type Shape = { kind: "a"; x: number } | { kind: "b"; y: string };

class C {
  v = 1;
  get double(): number { return this.v * 2; }
  inc(): number { this.v++; return this.v; }
}
class Registry {
  static all: Record<string, Registry> = {};
  items: Record<string, number> = {};
  add(k: string): this {
    this.items[k] = (this.items[k] ?? 0) + 1;
    Registry.all[k] ??= this;
    return this;
  }
  get n(): number { let n = 0; for (const _ in this.items) n++; return n; }
  drop(k: string): boolean { return delete this.items[k]; }
}

const cfg: Config = { name: "n", tags: { a: ["x"], b: [] }, opts: { v: true, n: 3, s: "q" } };
console.log(cfg, cfg.opts?.n, cfg.opts?.["zz"]);
cfg.tags.c = ["new"];
cfg.tags["a"]?.push("y");
delete cfg.tags.b;
console.log(cfg);

const reg = new Registry().add("a").add("a").add("b");
console.log(reg, reg.n, reg.drop("a"), reg.n, Registry.all);

const root: Tree = { name: "r", kids: {} };
root.kids["me"] = root;
root.kids["x"] = { name: "x", kids: { y: { name: "y", kids: { z: { name: "z", kids: {} } } } } };
console.log(root, root.kids, [root.kids], new Map([["k", root.kids]]));

const d: Record<string, number> = { a: 1 };
const frozen: Frozen = { z: 1, 1: 2 };
console.log(frozen, frozen.z, frozen[1]);
const inMap: Map<string, Record<string, number>> = new Map([["a", { x: 1 }]]);
const inMap2 = new Map<string, Record<string, number>>([["a", { x: 1 }], ["b", {}]]);
const inArray: Record<string, number>[] = [{ a: 1 }, {}, { b: 2 }];
const inTuple: [Record<string, number>, number] = [{ a: 1 }, 2];
const returned = (): Record<string, number> => ({});
const withDefault = (o: Record<string, number> = { dflt: 1 }): Record<string, number> => o;
const conditional: Record<string, number> = d.a === 1 ? {} : { q: 1 };
const absent: Record<string, number> | undefined = d.a === 1 ? undefined : d;
const orElse: Record<string, number> = absent ?? {};
const none: Record<string, number> | null | undefined = cfg.name === "n" ? null : undefined;
console.log(inMap, inMap2, inArray, inTuple, returned(), withDefault(), withDefault({}), conditional, orElse, none, none === null);
let other = d;
const isSame = (): boolean => other === d;
console.log(isSame());
other = {};
console.log(isSame(), other !== d, new Set([d, other, d]).size);
console.log(["a", "b"].map((k) => d[k]), ["a", "b"].filter((k) => k in d));

// Values that may be null or undefined.
const un: Record<string, number | undefined> = { a: undefined };
un.b = undefined;
console.log(un, "a" in un, "b" in un, "c" in un, un.a === undefined);
const nul: Record<string, string | null> = { a: null, b: "x" };
console.log(nul, nul.a, nul.zz, nul.a === null, nul.zz === null, nul.zz === undefined, [nul]);
const both: Record<string, number | null | undefined> = { a: undefined, b: null, c: 1 };
console.log(both, "a" in both, both.a, both.b, both.zz);
const dictOrNull: Record<string, Record<string, number> | null> = { a: null, b: { c: 1 } };
console.log(dictOrNull, dictOrNull.b?.c, dictOrNull.a?.c);

// Values of the other types, narrowed.
const k: string = "a";
const strs: Record<string, string> = { a: "héllo", b: "x,y" };
if (strs.a) {
  console.log(strs.a.trim(), strs.a + "!", strs.a === "héllo", strs.a.split("l"), [...strs.a]);
}
const arrs: Record<string, number[]> = { a: [3, 1, 2] };
if (arrs.a) {
  arrs.a.push(9);
  arrs.a[0] = 5;
  const [first, ...rest] = arrs.a;
  console.log(arrs.a.length, arrs.a.map((v) => v * 2), first, rest);
}
const mixed: Record<string, string | number> = { a: "q", b: 2 };
if (typeof mixed.b === "number") console.log(mixed.b + 1);
if (typeof mixed.a === "string") console.log(mixed.a.trim(), typeof mixed.zz);
const maps: Record<string, Map<string, number>> = { a: new Map([["z", 1]]) };
console.log(maps.a?.get("z"), maps.a?.size, maps);
const tuples: Record<string, [number, string]> = { a: [1, "one"] };
if (tuples.a) { tuples.a[0]++; const [q, r] = tuples.a; console.log(q, r, tuples); }
const ps: Record<string, P> = { a: { x: 1, o: { p: "deep" } }, b: { x: 2 } };
if (ps.a) { ps.a.x += 3; console.log(ps.a.x, ps.a.o?.p, { ...ps.a }); }
console.log(ps[k]?.o?.p, ps["zz"]?.o?.p, ps.zz?.x ?? -1);
const cs: Record<string, C> = { a: new C() };
if (cs.a) console.log(cs.a.v, cs.a.double, cs.a.inc(), cs.a, cs.a instanceof C);
const shapes: Record<string, Shape> = { a: { kind: "a", x: 1 }, b: { kind: "b", y: "yy" } };
for (const name in shapes) {
  const s = shapes[name];
  if (s?.kind === "a") console.log(name, s.x);
  if (s?.kind === "b") console.log(name, s.y);
}
const fns: Record<string, (x: number) => number> = { inc: (x) => x + 1, dbl(x) { return x * 2; } };
for (const name in fns) { const g = fns[name]; if (g) console.log(name, g(4)); }
console.log(fns.inc?.(1), fns.nope?.(1), typeof fns, typeof fns.inc, typeof fns.nope);

// Printing: depth, long dictionaries, format specifiers.
const deep: Record<string, Record<string, Record<string, Record<string, number>>>> = { a: { b: { c: { d: 1 } }, e: {} } };
console.log(deep, [deep]);
const wide: Record<string, string> = {};
for (let i = 0; i < 130; i++) wide["key" + String(i)] = "v".repeat(i % 9);
console.log(wide);
console.log("%o|%O|%j|%s|%d|%i", d, d, un, d, d, d);
console.error(deep, "%s", d);
