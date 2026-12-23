// WSL2010: a variable that a call may have changed since it was tested or
// assigned is not used as the type the checker still gives it (WSL-T-0026).
// @expect WSL2010 @line 45
// @expect WSL2010 @line 46
// @expect WSL2010 @line 47
// @expect WSL2010 @line 48
// @expect WSL2010 @line 49
// @expect WSL2010 @line 50
// @expect WSL2010 @line 51
// @expect WSL2010 @line 52
// @expect WSL2010 @line 53
// @expect WSL2010 @line 54
// @expect WSL2010 @line 55
// @expect WSL2010 @line 56
// @expect WSL2010 @line 57
// @expect WSL2010 @line 58
// @expect WSL2010 @line 66
// @expect WSL2010 @line 67
// @expect WSL2010 @line 71
// @expect WSL2010 @line 72
// @expect WSL2010 @line 73
// @expect WSL2010 @line 76
// @expect WSL2010 @line 81
// @expect WSL2010 @line 83
// @expect WSL2010 @line 84
// @expect WSL2010 @line 86
// @expect WSL2010 @line 87
// @expect WSL2010 @line 90
// @expect WSL2010 @line 91
// @expect WSL2010 @line 92
// @expect WSL2010 @line 93
// @expect WSL2010 @line 94
// @expect WSL2010 @line 96
// @expect WSL2010 @line 100
interface P { n: number }
type U = { kind: "a"; x: number } | { kind: "b"; y: string };
let k: number | undefined = 1;
let cur: P | undefined = { n: 1 };
let u: U = { kind: "a", x: 1 };
let v: string | number = 1;
let xs: number[] | undefined = [1];
function chg(): number { k = undefined; cur = undefined; u = { kind: "b", y: "" }; v = "x"; xs = undefined; return 1; }
function num(n: number): number { return n; }
function pp(p: P): number { return p.n; }
function stale1(): number { k = 1; chg(); return k; }
function stale2(): void { k = 1; chg(); const y: number = k; }
function stale3(): void { k = 1; chg(); num(k); }
function stale4(): void { k = 1; chg(); const a: number[] = [k]; }
function stale5(): void { k = 1; chg(); const a: P = { n: k }; }
function stale6(o: P): void { k = 1; chg(); o.n = k; }
function stale7(a: number[]): void { k = 1; chg(); a.push(k); }
function stale9(): P { cur = { n: 1 }; chg(); return cur; }
function stale10(): void { cur = { n: 1 }; chg(); pp(cur); }
function stale12(): void { if (u.kind === "a") { chg(); console.log(u.x); } }
function stale13(): void { v = 1; chg(); console.log(v + 1); }
function stale15(c: boolean): void { k = 1; chg(); const y: number = c ? k : 2; }
function stale16(): number { k = 1; chg(); return k && 5; }
function stale17(): void { let z: number; k = 1; chg(); z = k; }
function fine18(): number | undefined { k = 1; chg(); return k; }
function fine19(): void { k = 1; chg(); const y: number | undefined = k; }
function fine20(): void { k = 1; const c = k; chg(); const y: number = c; }
function fine21(): void { k = 1; chg(); if (k !== undefined) { const y: number = k; } }
function fine22(): void { k = 1; chg(); k = 2; const y: number = k; }
function fine23(): void { k = 1; console.log("x"); num(k); }
function fine25(): void { k = 1; num(k + chg()); }
function stale26(): void { k = 1; num(chg() + k); num(k); }
function stale27(): void { k = 1; for (let i = 0; i < 3; i++) { num(k); chg(); } }
function fine28(): void { for (let i = 0; i < 3; i++) { if (k !== undefined) { num(k); chg(); } } }
function fine29(): void { k = 1; for (let i = 0; i < 3; i++) { if (k === undefined) { break; } num(k); chg(); } }
function fine30(): void { k = 1; while (k !== undefined) { num(k); chg(); } }
function stale31(): void { k = 1; try { chg(); } catch { return; } num(k); }
function stale32(): void { k = 1; try { num(1); } finally { chg(); } num(k); }
function stale33(): void { if (k !== undefined && chg() > 0) { num(k); } }
function fine34(): void { if (chg() > 0 && k !== undefined) { num(k); } }
function fine35(): void { if (k !== undefined || chg() > 0) { console.log("n"); } else { return; } }
function stale36(): void { if (k === undefined) { return; } num(k); if (chg() > 1) { return; } num(k); }
function fine37(): void { if (cur === undefined) { return; } num(cur.n); pp(cur); }
function fine38(): void { if (k === undefined) { k = 3; } num(k); }
function fine39(): void { k ??= 3; num(k); chg(); k ??= 4; num(k); }
function fine40(): void { k = 1; const f = (): void => { chg(); }; num(k); f(); }
function stale41(): void { k = 1; const f = (): void => { chg(); }; f(); num(k); }
function fine42(): void { k = 1; const f = (): void => { console.log("z"); }; f(); num(k); }
function stale44(): void { k = 1; [1, 2].forEach((x) => { chg(); }); num(k); }
function stale45(cb: () => void): void { k = 1; cb(); num(k); }
function fine46(): void { cur = { n: 1 }; chg(); num(cur.n); pp(cur); }
function stale50(): void { k = 1; chg(); const o = { k }; console.log(o); }
function stale51(): void { cur = { n: 1 }; chg(); console.log({ ...cur }); }
function fine52(): void { cur = { n: 1 }; const q = cur; chg(); console.log({ ...q }); }
function fine53(): void { k = 1; chg(); throw new Error("a" + k); }
function stale55(): void { let z: number | undefined; k = 1; chg(); z = k; num(z); }
function stale56(): void { k = 1; switch (num(1)) { case 1: chg(); break; default: break; } num(k); }
function stale58(): void { xs = [1]; chg(); Array.from(xs); }
function stale63(): void { outer: for (;;) { k = 1; for (;;) { chg(); break outer; } } num(k); }
function stale64(): void { do { if (k === undefined) { return; } num(k); } while (chg() > 3); num(k); }
function fine80(): void { k = 1; Object.keys({ a: 1 }); Array.from([1], (x) => x + 1); [2, 1].sort((a, b) => a - b); new Error("x"); num(k); }
function stale81(): void { k = 1; Array.from([1], (x) => x + chg()); num(k); }
function set(n: number): void { k = n; }
function fine82(): void { k = 1; set(2); num(k); }
function fail(x: never): never { throw new Error("no"); }
function stale83(): void { if (u.kind === "a") { chg(); if (u.kind !== "a") { fail(u); } } }
