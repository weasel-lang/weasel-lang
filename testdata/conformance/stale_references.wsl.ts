// References that a call has made undefined or null since the checker narrowed
// them (WSL-T-0026): property reads and writes, calls, spread, iteration and
// destructuring throw the TypeError that Node.js throws, with its message.
interface P { n: number; m?: number; q?: P }
let cur: P | undefined = { n: 1 };
let nul: P | null = { n: 1 };
let ny: P | null | undefined = { n: 1 };
function reset(): void { cur = undefined; nul = null; ny = undefined; }
function resetNull(): void { ny = null; }
function show(t: string, f: () => void): void { try { f(); } catch (e) { if (e instanceof Error) { console.log(t, e.name + ": " + e.message); } } }
function g(x: number): number { console.log("g", x); return x; }
function mk(): P { return { n: 1, m: 2 }; }
show("read", () => { cur = mk(); reset(); console.log(cur.n); });
show("read2", () => { nul = mk(); reset(); console.log(nul.n); });
show("read3", () => { ny = mk(); reset(); console.log(ny.n); });
show("read4", () => { ny = mk(); resetNull(); console.log(ny.n); });
show("read5", () => { ny = mk(); resetNull(); console.log(ny.q === undefined, ny.n); });
show("set", () => { cur = mk(); reset(); cur.n = g(5); });
show("set2", () => { nul = mk(); reset(); nul.n = g(5); });
show("set3", () => { ny = mk(); resetNull(); ny.n = g(5); });
show("setv", () => { cur = mk(); reset(); console.log(cur.n = g(5)); });
show("add", () => { cur = mk(); reset(); cur.n += g(5); });
show("inc", () => { cur = mk(); reset(); cur.n++; });
show("inc2", () => { nul = mk(); reset(); console.log(++nul.n); });
show("d1", () => { cur = mk(); reset(); const { n } = cur; console.log(n); });
show("d2", () => { cur = mk(); reset(); const { m = 1, n } = cur; console.log(n, m); });
show("d3", () => { cur = mk(); reset(); const { ...r } = cur; console.log(r); });
show("d4", () => { nul = mk(); reset(); const { n: z } = nul; console.log(z); });
show("d5", () => { nul = mk(); reset(); let z = 0; ({ n: z } = nul); console.log(z); });
show("d6", () => { ny = mk(); resetNull(); const { } = ny; console.log("no"); });
show("sp", () => { cur = mk(); reset(); const o2 = { ...cur, n: 5 }; console.log(o2); });
show("cmp", () => { cur = mk(); reset(); const other = cur === nul; console.log(cur === undefined, cur == null, typeof cur, other); });
show("log", () => { cur = mk(); reset(); console.log(cur); });
show("lognull", () => { nul = mk(); reset(); console.log(nul, [1], nul === null); });
show("logny", () => { ny = mk(); resetNull(); console.log(ny); reset(); });
show("chain", () => { cur = mk(); reset(); cur?.n; console.log("chain ok"); });
show("pass", () => { cur = mk(); reset(); const w: P | undefined = cur; console.log(w); });
class A { x = 1; m(y: number): number { return this.x + y; } get d(): number { return this.x * 2; } set d(v: number) { this.x = v; } }
class B extends A { z = 5; }
let a: A | undefined = new A();
let ab: A | B | null = new B();
function ra(): void { a = undefined; ab = null; }
function swap(): void { ab = new A(); }
show("m", () => { a = new A(); ra(); console.log(a.m(g(1))); });
show("acc", () => { a = new A(); ra(); console.log(a.d); });
show("accs", () => { a = new A(); ra(); a.d = g(2); });
show("accc", () => { a = new A(); ra(); a.d += g(2); });
show("acci", () => { a = new A(); ra(); a.d++; });
show("inst", () => { a = new A(); ra(); console.log(a instanceof A); });
show("ab", () => { ab = new B(); ra(); console.log(ab.x); });
show("ab2", () => { ab = new B(); swap(); console.log(ab instanceof B, ab.x); });
let fn: ((x: number) => number) | undefined = (x) => x;
let fnn: (() => void) | null = () => { };
function rf(): void { fn = undefined; fnn = null; }
show("call", () => { fn = (x) => x; rf(); console.log(fn(g(3))); });
show("call2", () => { fnn = () => { }; rf(); fnn(); });
show("call3", () => { fn = (x) => x + 1; console.log(fn(g(3))); });
let xs: number[] | undefined = [1, 2];
let xn: number[] | null = [1];
function rx(): void { xs = undefined; xn = null; }
function ix(): number { console.log("ix"); return 0; }
show("x0", () => { xs = [1]; rx(); console.log(xs[0]); });
show("x1", () => { xs = [1]; rx(); console.log(xs[ix()]); });
show("x2", () => { xs = [1]; rx(); xs[ix()] = g(4); });
show("x3", () => { xn = [1]; rx(); xn[0] = g(4); });
show("x4", () => { xs = [1]; rx(); const i = ix(); console.log(xs[i]); });
show("x5", () => { xs = [1]; rx(); console.log(xs.length); });
show("x6", () => { xs = [1]; rx(); xs.push(g(1)); });
show("x7", () => { xs = [1]; rx(); for (const x of xs) { console.log(x); } });
show("x8", () => { xn = [1]; rx(); for (const x of xn) { console.log(x); } });
show("x9", () => { xs = [1]; rx(); console.log([...xs]); });
show("x10", () => { xs = [1]; rx(); console.log([0, ...xs, 1]); });
show("x11", () => { xs = [1]; rx(); console.log(Math.max(...xs)); });
show("x12", () => { xs = [1]; rx(); console.log(Math.max(...xs, 1)); });
show("x13", () => { xn = [1]; rx(); console.log(Math.max(1, ...xn)); });
show("x14", () => { xn = [1]; rx(); console.log(...xn); });
show("x15", () => { xs = [1]; rx(); const [p] = xs; console.log(p); });
show("x16", () => { xn = [1]; rx(); const [p] = xn; console.log(p); });
show("x17", () => { xs = [1]; rx(); let p: number | undefined; [p] = xs; console.log(p); });
show("x18", () => { xn = [1]; rx(); let p: number | undefined; [p] = xn; console.log(p); });
show("x19", () => { xs = [1]; rx(); console.log(xs.map((x) => x + 1)); });
let dd: Record<string, number> | undefined = {};
let dn: Record<string, number> | null = {};
function rd(): void { dd = undefined; dn = null; }
function ks(): string { console.log("ks"); return "k"; }
show("dd1", () => { dd = { a: 1 }; rd(); console.log(dd["a"]); });
show("dd2", () => { dd = { a: 1 }; rd(); console.log(dd[ks()]); });
show("dd3", () => { dd = { a: 1 }; rd(); dd[ks()] = g(1); });
show("dd4", () => { dn = { a: 1 }; rd(); dn["b"] = g(1); });
show("dd5", () => { dn = { a: 1 }; rd(); for (const k in dn) { console.log(k); } console.log("done"); });
show("dd6", () => { dd = { a: 1 }; rd(); const r: Record<string, number> = { z: 1, ...dd }; console.log(r); });
show("dd7", () => { dd = { a: 1 }; rd(); console.log("a" in dd); });
show("dd8", () => { dd = { a: 1 }; rd(); console.log(ks() in dd); });
show("dd9", () => { dn = { a: 1 }; rd(); console.log(ks() in dn); });
show("dd10", () => { dd = { a: 1 }; rd(); delete dd["a"]; });
show("dd11", () => { dd = { a: 1 }; rd(); delete dd[ks()]; });
show("dd12", () => { dd = { a: 1 }; rd(); dd.zz ??= g(1); });
show("dd13", () => { dd = { a: 1 }; rd(); dd[ks()] ??= g(1); });
let mp: Map<string, number> | undefined = new Map();
function rm(): void { mp = undefined; }
show("mp", () => { mp = new Map(); rm(); console.log(mp.get(ks())); });
show("mp2", () => { mp = new Map(); rm(); console.log(mp.size); });
show("mp3", () => { mp = new Map(); rm(); for (const [k, v] of mp) { console.log(k, v); } });
show("mp4", () => { mp = new Map(); rm(); console.log([...mp.keys()]); });
let tt: [number, string] | undefined = [1, "a"];
function rt(): void { tt = undefined; }
show("tt", () => { tt = [1, "a"]; rt(); console.log(tt[1]); });
show("tt2", () => { tt = [1, "a"]; rt(); const [q, r] = tt; console.log(q, r); });
show("tt3", () => { tt = [1, "a"]; rt(); tt[0] = g(1); });
let er: Error | undefined = new Error("m");
function re(): void { er = undefined; }
show("er", () => { er = new Error("m"); re(); console.log(er.message); });
show("er2", () => { er = new Error("m"); re(); console.log(`${er}`, er instanceof Error); });
