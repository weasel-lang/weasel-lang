// Properties and elements that a call may have changed since the checker
// narrowed them, but has not: where they flow into the narrower type they are
// checked when the program runs, and go on (WSL-T-0026).
interface P { n: number }
interface Q extends P { k: string }
type U = { kind: "a"; x: number } | { kind: "b"; y: string } | { kind: "c"; x: number };
class A { x = 1; who(): string { return "A"; } }
class B extends A { z = 2; who(): string { return "B"; } }
class D { y = 3; who(): string { return "D"; } }
class E1 extends Error { code = 7; }
interface Shape { area(): number }
class Sq implements Shape { s = 2; area(): number { return this.s * this.s; } }
interface O {
    v: number | undefined; w: string | null; p: P | undefined; q: P | null; pn: P | null | undefined; u: U;
    mix: string | number; mixn: string | number | null; a: A | undefined; ab: A; abn: A | null | undefined;
    ad: A | D | undefined; e: Error | undefined; e1: Error; sh: Shape | undefined; xs: number[] | undefined;
    f: ((n: number) => number) | null; t: [number, number | undefined]; m: Map<string, number> | undefined;
    nn: number | null | undefined
}
function mk(): O {
    return { v: 1, w: "w", p: { n: 1 }, q: { n: 2 }, pn: { n: 3 }, u: { kind: "a", x: 5 }, mix: "s", mixn: "t", a: new A(), ab: new B(), abn: new B(), ad: new D(), e: new Error("e"), e1: new E1("e1"), sh: new Sq(), xs: [1, 2], f: (x) => x * 2, t: [1, 2], m: new Map([["a", 1]]), nn: 5 };
}
let calls = 0;
function touch(o: O): void {
    calls++;
    if (calls < 0) { const z = mk(); o.v = z.v; o.w = z.w; o.p = z.p; o.q = z.q; o.pn = z.pn; o.u = z.u; o.mix = z.mix; o.mixn = z.mixn; o.a = z.a; o.ab = z.ab; o.abn = z.abn; o.ad = z.ad; o.e = z.e; o.e1 = z.e1; o.sh = z.sh; o.xs = z.xs; o.f = z.f; o.t = z.t; o.m = z.m; o.nn = z.nn; }
}
function num(x: number): number { return x; }
function pn(p: P): number { return p.n; }
const o = mk();
if (o.v !== undefined && o.nn != null) { touch(o); const y: number = o.v; console.log(y, num(o.nn), [o.v], { v: o.v, z: o.nn }); }
if (o.w !== null) { touch(o); const y: string = o.w; console.log(y); }
if (o.p && o.q && o.pn) { touch(o); console.log(pn(o.p), pn(o.q), pn(o.pn)); const a: P[] = [o.p, o.q, o.pn]; console.log(a); const { n } = o.p; console.log(n, { ...o.p }, { ...o.q, n: 4 }); }
if (o.pn !== null) { touch(o); const y: P | undefined = o.pn; console.log(y); }
if (o.pn !== undefined) { touch(o); const y: P | null = o.pn; console.log(y); }
if (o.nn !== null) { touch(o); const y: number | undefined = o.nn; console.log(y); }
if (o.nn !== undefined) { touch(o); const y: number | null = o.nn; console.log(y); }
if (o.u.kind === "a") { touch(o); console.log(o.u.x, o.u.kind); const { x } = o.u; console.log(x); const uu: { kind: "a"; x: number } = o.u; console.log(uu); }
if (o.u.kind !== "b") { touch(o); console.log(o.u.x, o.u.kind); const uu: U = o.u; console.log(uu); }
if (typeof o.mix === "string") { touch(o); const y: string = o.mix; console.log(y, o.mix.trim()); const z: string | number = o.mix; console.log(z); }
if (o.mixn !== null) { touch(o); const y: string | number = o.mixn; console.log(y); }
if (typeof o.mixn === "string") { touch(o); const y: string | null = o.mixn; console.log(y, o.mixn + 1 + "a"); }
if (o.a) { touch(o); const y: A = o.a; console.log(y, o.a.who()); }
if (o.ab instanceof B) { touch(o); const y: B = o.ab; console.log(y.z, o.ab.z, o.ab.who()); o.ab.z = 9; console.log(o.ab.z); }
if (o.abn instanceof B) { touch(o); const y: B = o.abn; console.log(y.z, o.abn.z); const w: B | null = o.abn; console.log(w); const ww: B | null | undefined = o.abn; console.log(ww); }
if (o.ad instanceof D) { touch(o); const y: D = o.ad; console.log(y.y, o.ad.who()); }
if (o.ad) { touch(o); console.log(o.ad.who()); const y: A | D = o.ad; console.log(y.who()); }
if (o.e) { touch(o); const y: Error = o.e; console.log(y.message, `${o.e}`, o.e instanceof TypeError); }
if (o.e1 instanceof E1) { touch(o); const y: E1 = o.e1; console.log(y.code, o.e1.code, o.e1.message); }
if (o.sh) { touch(o); const y: Shape = o.sh; console.log(y.area(), o.sh.area()); }
if (o.sh instanceof Sq) { touch(o); const y: Sq = o.sh; console.log(y.s, o.sh.s); }
if (o.xs) { touch(o); const y: number[] = o.xs; console.log(y, o.xs.length, new Set(o.xs), Array.from(o.xs), o.xs.map((x) => x + 1)); o.xs[0] = 5; o.xs[1] = o.xs.length; console.log(o.xs); }
if (o.f) { touch(o); const y: (n: number) => number = o.f; console.log(y(2), o.f(3), o.f(calls)); }
if (o.t[1] !== undefined) { touch(o); const y: number = o.t[1]; console.log(y, o.t[1] + 1); const [, b] = o.t; console.log(b); }
if (o.m) { touch(o); const y: Map<string, number> = o.m; console.log(y, o.m.get("a"), o.m.size, new Map(o.m)); for (const [k, v] of o.m) { console.log(k, v); } }
o.v = 3; touch(o); const back: number = o.v; o.v = back; console.log(o.v); const k2 = (o.nn = o.v); console.log(k2);
if (o.v !== undefined) { touch(o); const a = o.v > 2 && o.v; const b = o.v ? o.v : 7; const c = o.v || 8; console.log(a, b, c); }
if (o.xs) { const { xs } = o; console.log(xs); touch(o); const { xs: ys, v = 3 } = o; const zs: number[] = ys; console.log(zs, v); }
const es: (P | null)[] = [{ n: 1 }, null]; if (es[0]) { es.reverse(); es.reverse(); const y: P = es[0]; console.log(y, es[0].n); }
const ds: Record<string, P | null> = {
    a: { n: 1 } }; const kk = "a"; if (ds[kk]) { delete ds["zz"]; const y: P = ds[kk];
    console.log(y, ds[kk].n); ds[kk].n = 6; ds[kk].n += 1; ds[kk].n++; console.log(ds);
}
for (const it of [o, mk()]) { if (it.p) { touch(it); console.log(it.p.n); } }
