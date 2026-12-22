// Dictionaries (WSL-T-0048): compound assignment, ++, ??= and the order in
// which the dictionary, the key and the value are evaluated.
const n: Record<string, number> = { a: 1.25, b: 2 };
if (n.a !== undefined && n["b"] !== undefined) {
  n.a += n.a;
  n.a -= 0.5;
  ++n.a;
  n.a--;
  console.log(n.a, n.a++, ++n.a, (n.a += 2), (n.a = 7), n);
  n["b"] **= 3;
  n["b"] <<= 1;
  console.log(n, -n.a, `${n.a}|${n["b"]}`, n.a > n["b"]);
}
const s: Record<string, string> = { a: "x" };
if (s.a !== undefined) { s.a += "y"; s.a += 1; }
console.log(s);

const both: Record<string, number | null | undefined> = { a: undefined, b: null, c: 1 };
both.a ??= 4;
both.b ??= 5;
both.c ??= 6;
both.dd ??= undefined;
console.log(both);
const nested: Record<string, Record<string, number>> = {};
nested.a ??= {};
nested["b"] ??= { q: 1 };
(nested["c"] ??= {})["z"] = 1;
console.log(nested);

const log: string[] = [];
const D = (name: string, v: Record<string, number>): Record<string, number> => { log.push(name); return v; };
const K = (k: string): string => { log.push("k" + k); return k; };
const V = (v: number): number => { log.push("v" + String(v)); return v; };
const o: Record<string, number> = { a: 1 };
D("o", o)[K("a")] = V(2);
const r = (D("o", o)[K("a")] = V(3));
D("o", o)[K("zz")] ??= V(4);
D("o", o)[K("zz")] ??= V(5);
const r2 = (D("o", o)[K("yy")] ??= V(6));
console.log(K("a") in D("o", o), delete D("o", o)[K("zz")], D("o", o)[K("yy")], r, r2);
console.log(log, o);

// A value that changes the variable that holds the dictionary, or the key.
let q: Record<string, number> = { a: 1 };
const before = q;
const replace = (): number => { q = { b: 2 }; return 9; };
q["a"] = replace();
console.log(before, q);
let key = "a";
const rekey = (): number => { key = "b"; return 1; };
q = {};
q[key] = rekey();
q[key] ??= rekey();
console.log(q, key);
key = "a";
const other = (): Record<string, number> => { key = "c"; return q; };
console.log(key in other(), key);
const drop = (k: string): number => { delete q[k]; return 0; };
console.log(q["a"], drop("a"), q["a"], q);

// Destructuring targets.
const e: Record<string, number> = {};
[e.p, e["q"]] = [1, 2];
({ x: e.x, y: e[K("yy")] } = { x: 3, y: 4 });
console.log(e);
