// Properties, fields, tuple and array elements and dictionary entries that a
// call, an alias, a library call or 'delete' has changed since the checker
// narrowed them, and accessors, which are never trusted (WSL-T-0026).
interface P { n: number; m?: number }
interface O {
    v: number | undefined; w: string | null; p: P | undefined; q: P | null; r?: P; xs: number[] | undefined;
    mix: string | number; d?: { e?: { f: number } }; b: boolean | null;
    fn: ((x: number) => number) | undefined; ms: string | null | undefined;
    dict: Record<string, number> | undefined; t: [number, string] | undefined
}
function mk(): O {
    return { v: 1, w: "w", p: { n: 1 }, q: { n: 2 }, r: { n: 3 }, xs: [1, 2], mix: "s", d: { e: { f: 1 } }, b: true, fn: (x) => x, ms: "m", dict: { a: 1 }, t: [1, "x"] };
}
let made = 0;
function wipe(o: O): void {
    made++; o.v = undefined; o.w = null; o.p = undefined; o.q = null; delete1(o); o.xs = undefined;
    o.mix = 5; o.b = null; o.fn = undefined; o.ms = null; o.dict = undefined; o.t = undefined;
}
function delete1(o: O): void { const e: O = o; if (e.d) { e.d = {}; } }
function g(x: number): number { console.log("g", x); return x; }
function show(t: string, f: () => void): void { try { f(); } catch (e) { if (e instanceof Error) { console.log(t, e.name + ": " + e.message); } } }
show("num", () => { const o = mk(); if (o.v !== undefined) { wipe(o); console.log(o.v + 1, o.v < 1, -o.v, `${o.v}`, typeof o.v, o.v === 1, !o.v, o.v, o.v | 0, "a" + o.v); } });
show("str", () => { const o = mk(); if (o.w !== null) { wipe(o); console.log(o.w + "x", o.w < "b", o.w === null, typeof o.w, !o.w, o.w); } });
show("strm", () => { const o = mk(); if (o.w) { wipe(o); console.log(o.w.trim()); } });
show("strm2", () => { const o = mk(); if (o.ms) { wipe(o); console.log(o.ms.includes("a")); } });
show("p", () => { const o = mk(); if (o.p) { wipe(o); console.log(o.p.n); } });
show("q", () => { const o = mk(); if (o.q) { wipe(o); console.log(o.q.n); } });
show("q=", () => { const o = mk(); if (o.q) { wipe(o); o.q.n = g(4); } });
show("q+=", () => { const o = mk(); if (o.q) { wipe(o); o.q.n += g(4); } });
show("pd", () => { const o = mk(); if (o.p) { wipe(o); const { n } = o.p; console.log(n); } });
show("pd2", () => { const o = mk(); if (o.p) { wipe(o); const { p: { n } } = o; console.log(n); } });
show("pd3", () => { const o = mk(); if (o.xs) { wipe(o); const { xs: [n] } = o; console.log(n); } });
show("xs", () => { const o = mk(); if (o.xs) { wipe(o); for (const x of o.xs) { console.log(x); } } });
show("xs2", () => { const o = mk(); if (o.xs) { wipe(o); console.log([...o.xs]); } });
show("xs3", () => { const o = mk(); if (o.xs) { wipe(o); console.log(Math.max(...o.xs)); } });
show("xs4", () => { const o = mk(); if (o.xs) { wipe(o); const [a] = o.xs; console.log(a); } });
show("xs5", () => { const o = mk(); if (o.xs) { wipe(o); console.log(o.xs[g(0)]); } });
show("xs6", () => { const o = mk(); if (o.xs) { wipe(o); o.xs[g(0)] = g(1); } });
show("mix", () => { const o = mk(); if (typeof o.mix === "string") { wipe(o); console.log(o.mix, typeof o.mix, o.mix + "x", o.mix === "s", `${o.mix}`); console.log(o.mix.trim()); } });
show("mix2", () => { const o = mk(); if (typeof o.mix === "string") { wipe(o); console.log(o.mix.includes("" + g(1))); } });
show("fn", () => { const o = mk(); if (o.fn) { wipe(o); console.log(o.fn(g(1))); } });
show("fn2", () => { const o = mk(); if (o.fn) { wipe(o); console.log(o.fn(1)); } });
show("dict", () => { const o = mk(); if (o.dict) { wipe(o); console.log(o.dict["a"]); } });
show("dict2", () => { const o = mk(); if (o.dict) { wipe(o); o.dict["a"] = g(1); } });
show("dict3", () => { const o = mk(); if (o.dict) { wipe(o); for (const k in o.dict) { console.log(k); } console.log({ ...o.dict }); } });
show("t", () => { const o = mk(); if (o.t) { wipe(o); console.log(o.t[0]); } });
show("t2", () => { const o = mk(); if (o.t) { wipe(o); const [a, b] = o.t; console.log(a, b); } });
show("t3", () => { const o = mk(); if (o.t) { wipe(o); const { t: [a, b] } = o; console.log(a, b); } });
show("de", () => { const o = mk(); if (o.d && o.d.e) { wipe(o); console.log(o.d.e.f); } });
show("spread", () => { const o = mk(); if (o.p) { wipe(o); console.log({ ...o.p, n: 8 }); } });
show("opt", () => { const o = mk(); if (o.v !== undefined) { wipe(o); o.v += 1; console.log(o.v); o.v = 4; wipe(o); console.log(o.v++, o.v); o.v = 5; wipe(o); console.log(--o.v); } });
show("optw", () => { const o = mk(); if (o.w !== null) { wipe(o); o.w += "z"; console.log(o.w); } });
show("alias", () => { const o = mk(); const o2 = o; if (o.v !== undefined) { o2.v = undefined; console.log(o.v + 1); } });
show("alias2", () => { const o = mk(); const o2 = o; if (o.p !== undefined) { o2.p = undefined; console.log(o.p.n); } });
show("alias3", () => { const o = { a: mk() }; const oo = o; if (o.a.p) { const h = mk(); h.p = undefined; oo.a = h; console.log(o.a.p.n); } });
class C { v: number | undefined = 1; static s: string | undefined = "s"; p: P | null = { n: 1 }; private k: number[] | undefined = [1];
    clear(): void { this.v = undefined; C.s = undefined; this.p = null; this.k = undefined; }
    a(): void { if (this.v !== undefined) { this.clear(); console.log(this.v + 1, this.v === undefined); } }
    b(): void { this.p = { n: 1 }; if (this.p !== null) { this.clear(); console.log(this.p.n); } }
    c(): void { C.s = "x"; this.clear(); console.log(C.s + "y", C.s === undefined); console.log(C.s.trim()); }
    d(): void { this.k = [1]; this.clear(); const [x] = this.k; console.log(x); }
    e(): void { this.k = [1]; this.clear(); this.k.push(g(1)); }
    f(): void { this.k = [1]; this.clear(); this.k[0] = g(2); }
    h(): void { this.p = { n: 1 }; this.clear(); const { n } = this.p; console.log(n); }
}
show("C.a", () => { new C().a(); }); show("C.b", () => { new C().b(); }); show("C.c", () => { new C().c(); }); show("C.d", () => { new C().d(); });
show("C.e", () => { new C().e(); }); show("C.f", () => { new C().f(); }); show("C.h", () => { new C().h(); });
class G {
    #n = 0;
    get g(): number | undefined { this.#n++; return this.#n % 2 === 1 ? this.#n : undefined; } get p(): P | undefined { this.#n++; return this.#n % 2 === 1 ? { n: 1 } : undefined; }
}
show("G", () => { const x = new G(); if (x.g !== undefined) { console.log(x.g + 1); } });
show("Gp", () => { const x = new G(); if (x.p !== undefined) { console.log(x.p.n); } });
interface I { get(): number; val: number | undefined }
class J implements I { c = 0; get(): number { return 1; } get val(): number | undefined { this.c++; return this.c > 1 ? undefined : 1; } set val(v: number | undefined) { } }
show("I", () => { const x: I = new J(); if (x.val !== undefined) { console.log(x.val + 1); } });
// elements
show("el", () => { const a: (number | undefined)[] = [1]; if (a[0] !== undefined) { a.pop(); console.log(a[0] + 1, a[0] === undefined, a[0]); } });
show("el2", () => { const a = [1, 2]; const i = 1; if (a[i] !== undefined) { a.pop(); console.log(a[i] + 1); } });
show("el3", () => { const a: P[] = [{ n: 1 }]; if (a[0]) { a.shift(); console.log(a[0].n); } });
show("el4", () => { const a: P[] = [{ n: 1 }]; if (a[0]) { a.shift(); a[0].n = g(1); } });
show("el5", () => { const a: P[] = [{ n: 1 }]; if (a[0]) { a.shift(); const { n } = a[0]; console.log(n); } });
show("el6", () => { const a: P[] = [{ n: 1 }]; const b = a; if (a[0]) { b.splice(0, 1); console.log(a[0]); } });
show("el7", () => { const a: (() => number)[] = [() => 1]; if (a[0]) { a.pop(); console.log(a[0]()); } });
show("el8", () => { const a: number[][] = [[1]]; if (a[0]) { a.pop(); console.log(a[0][0]); } });
show("el9", () => { const a: number[][] = [[1]]; if (a[0]) { a.pop(); console.log([...a[0]]); } });
show("dk", () => { const d: Record<string, number> = { a: 1 }; const e = d; if (d["a"] !== undefined) { delete e["a"]; console.log(d["a"] + 1, d.a === undefined, d.a); } });
show("dk2", () => { const d: Record<string, P> = { a: { n: 1 } }; const e = d; if (d.a) { delete e["a"]; console.log(d.a.n); } });
show("dk3", () => { const d: Record<string, P> = { a: { n: 1 } }; const e = d; const k = "a"; if (d[k]) { delete e["a"]; console.log(d[k].n); } });
show("tu", () => { const t: [number | undefined, P | null] = [1, { n: 1 }]; const u = t; if (t[0] !== undefined && t[1] !== null) { u[0] = undefined; u[1] = null; console.log(t[0] + 1); console.log(t[1].n); } });
