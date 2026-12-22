// The functions of Object (WSL-T-0049): loops over Object.entries build no
// tuples, and a shape whose keys are listed has a table and JSHas.
interface User { id: number; mail?: string }
const u: User = { id: 1 };
u.mail = "m";
const ks = Object.keys(u);
const d: Record<string, number> = { a: 1 };
for (const [k, v] of Object.entries(d)) {
  ks.push(k + v);
}
const es = Object.entries(d);
const vs = Object.values(d);
const m = new Map(Object.entries(d));
const back = Object.fromEntries(m);
const byLen = Object.fromEntries([[1, "a"], [ks.length, "b"]]);
const doubled = Object.fromEntries(es.map(([k, v]) => [k, v * 2]));
console.log(ks, vs, back, byLen, Object.keys(doubled));
