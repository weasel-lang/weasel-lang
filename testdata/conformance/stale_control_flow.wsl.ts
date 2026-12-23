// Where a narrowing stops being true (WSL-T-0026): calls in the same
// expression, in '&&', '||' and '?:', in loops, whose later statements reach
// the earlier ones, in try, catch and finally, and in switch.
interface P { n: number }
let k: number | undefined = 1;
let cur: P | undefined = { n: 1 };
let v: string | number = "a";
let nn: number | null | undefined = 1;
const st: { a: { b: P | undefined; k: number | null } } = { a: { b: { n: 1 }, k: 1 } };
const s2 = st;
let kindo: "a" | "b" | "c" = "a";
function chg(): number { k = undefined; cur = undefined; v = 7; nn = null; kindo = "c"; return 1; }
function set(): number { k = 5; cur = { n: 5 }; v = "z"; nn = 5; kindo = "a"; s2.a = { b: { n: 9 }, k: 9 }; return 1; }
function show(t: string, f: () => void): void { try { f(); } catch (e) { if (e instanceof Error) { console.log(t, e.name + ": " + e.message); } } }
show("same", () => { set(); if (k !== undefined) { console.log(k + chg() + k, k); } });
show("same2", () => { set(); if (cur !== undefined && chg() > 0 && cur.n > 0) { console.log("no"); } });
show("same3", () => { set(); if (cur !== undefined) { console.log(cur.n + chg(), chg() > 0 ? cur.n : 0); } });
show("same4", () => { set(); if (typeof v === "string") { console.log(`${v}${chg()}${v}`, v === "z", typeof v); } });
show("same5", () => { set(); if (k !== undefined) { console.log([1, 2].map((x) => { chg(); return x; }).length, k === undefined, k, k * 2); } });
show("or", () => { set(); if (k === undefined || chg() === 0) { return; } console.log(k + 1); });
show("tern", () => { set(); if (k !== undefined) { const r = chg() > 0 ? `${k}` : "x"; console.log(r, k ? 1 : 2, !!k); } });
show("loop1", () => { set(); if (k === undefined) { return; } for (let i = 0; i < 3; i++) { console.log(k * 2, -k, ~k); if (i === 1) { chg(); } } });
show("loop2", () => { set(); if (cur === undefined) { return; } let i = 0; while (i < 3) { console.log(cur.n); if (i === 1) { chg(); } i++; } });
show("loop3", () => { set(); if (cur === undefined) { return; } let i = 0; do { if (i === 1) { chg(); continue; } console.log(cur.n); } while (++i < 4 && cur.n < 9); });
show("loop4", () => { set(); outer: for (const a of [1, 2]) { if (k === undefined) { console.log("undef"); set(); } for (const b of [1, 2]) { if (k !== undefined) { console.log(a, b, k + 1); } if (b === 1) { chg(); continue outer; } } } });
show("loop5", () => { set(); if (k === undefined) { return; } for (; k < 9; chg()) { console.log("body", k); } });
show("try1", () => { set(); if (k === undefined) { return; } try { chg(); throw new Error("x"); } catch { console.log(k + 1); } finally { console.log(`${k}`); } console.log(k + 2); });
show("try2", () => { set(); if (cur === undefined) { return; } try { console.log("t"); } finally { chg(); } console.log(cur.n); });
show("try3", () => { set(); if (cur === undefined) { return; } try { try { chg(); } finally { console.log("f"); } } catch { return; } console.log(cur.n); });
show("sw", () => { set(); if (k === undefined) { return; } switch (chg()) { case 1: console.log(k + 1); case 2: set(); console.log(k + 1); break; default: break; } console.log(k + 1); });
show("sw2", () => { set(); if (kindo === "a") { chg(); switch (kindo) { case "a": console.log("A"); break; default: console.log("other"); } console.log(kindo, kindo + "!", kindo === "a"); } });
show("sw3", () => { set(); if (typeof v === "string") { chg(); switch (typeof v) { case "string": console.log("S"); break; default: console.log("D"); } switch (v) { case "z": console.log("Z"); break; default: console.log("d2", v); } } });
show("path", () => { set(); if (st.a.b !== undefined && st.a.k !== null) { s2.a = { b: undefined, k: null }; console.log(st.a.k + 1, st.a.k, st.a.k === null); console.log(st.a.b.n); } });
show("clos", () => { set(); if (st.a.k !== null) { const f = (): void => { console.log(st.a.k); }; s2.a.k = null; f(); console.log(st.a.k * 2, st.a.k + 1); } });
show("nn", () => { set(); if (nn != null) { chg(); console.log(nn, nn + 1, nn * 2, nn > -1, nn >= 0, nn === null, nn === undefined, nn == null, `${nn}`, typeof nn, "" + nn); nn++; console.log(nn); chg(); nn -= 3; console.log(nn); chg(); nn **= 0; console.log(nn); chg(); nn += 3; console.log(nn); } });
show("cmp", () => { set(); const z: number | undefined = undefined; if (k !== undefined) { chg(); console.log(k === z, k !== z, k < 1, k > 1, k == null, k === 5, 1 < k, k % 2, 2 ** k, k << 1, k >>> 0, k / 1); } });
show("vv", () => { set(); if (typeof v === "string") { chg(); console.log(v < "b", v === "7", v, `${v}`, "p" + v + "q", v === "z"); v += "!"; console.log(v); } });
show("ch", () => { set(); if (cur) { chg(); console.log(cur === undefined, cur); } });
show("asg", () => { set(); if (cur) { const f = (): number => { chg(); return 3; }; cur.n = f(); } });
show("asg2", () => { set(); if (cur) { const c = cur; const f = (): number => { chg(); return 3; }; c.n = f(); console.log(c, cur); } });
show("incdec", () => { set(); if (k !== undefined) { chg(); const a = k++; console.log(a, k); chg(); const b = ++k; console.log(b, k); chg(); k *= 2; console.log(k); chg(); k |= 6; console.log(k); } });
let opt: { q?: P; f?: () => number } = { q: { n: 1 } };
function mv(): void { opt = {}; }
show("opt", () => { if (opt.q) { mv(); console.log(opt.q === undefined, "q" in opt); console.log(opt.q.n); } });
show("opt2", () => { opt = { f: () => 2 }; if (opt.f) { mv(); console.log(opt.f()); } });
let e1: Error | undefined = new TypeError("q");
show("err", () => { if (e1 !== undefined) { const f = (): void => { e1 = undefined; }; f(); console.log(e1 instanceof TypeError, e1 instanceof Error); console.log(e1.message); } });
