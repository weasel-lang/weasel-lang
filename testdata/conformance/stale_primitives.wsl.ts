// Primitives that a call has changed since the checker narrowed them
// (WSL-T-0026): operators, comparisons, conditions, typeof, templates, prints
// and compound assignments use the value that is there, not the type.
let k: number | undefined = 1;
function un(): void { k = undefined; }
function set(v: number | undefined): void { k = v; }
function id(n: number): number { return n; }
function ops(): void {
    k = 2; un(); console.log(k + 1, 1 + k, k - 1, k * 2, 2 / k, k % 2, k ** 2, -k, +k, ~k, k | 0, k & 1, k ^ 3, k << 1, 1 >> k, k >>> 0);
    k = 2; un(); console.log(k < 1, k > 1, k <= 1, k >= 1, 1 < k, k < k);
    k = 2; un(); console.log(k === 2, k !== 2, 2 === k, k === undefined, k !== undefined, k == null, k != null, k == 2);
    k = 2; un(); console.log(typeof k, `${k}`, "a" + k, k + "a", k + 1 + "a", "a" + k + 1, String(k), Number(k));
    k = 2; un(); console.log(k ? "t" : "f", !k, !!k);
    k = 2; un(); if (k) { console.log("t"); } else { console.log("f"); }
    k = 2; un(); console.log(k || 7, (k || 7) + 1);
    k = 2; un(); const w = id(9); console.log(w);
    k = 2; un(); while (k) { console.log("never"); break; }
    k = 2; un(); switch (k) { case 2: console.log("two"); break; default: console.log("default"); }

}
let nn: number | null = 1;
function nul(): void { nn = null; }
function nops(): void {
    nn = 2; nul(); console.log(nn + 1, 1 + nn, nn - 1, nn * 2, 2 / nn, nn % 2, nn ** 2, -nn, +nn, ~nn, nn | 0, nn & 1);
    nn = 2; nul(); console.log(nn < 1, nn > 1, nn <= 1, nn >= 0, 1 < nn, nn < nn, nn <= nn);
    nn = 2; nul(); console.log(nn === 2, nn !== 2, 2 === nn, nn === null, nn !== null, nn == null);
    nn = 2; nul(); console.log(typeof nn, `${nn}`, "a" + nn, String(nn), Number(nn), nn ? 1 : 2, !nn, nn || 7);
    nn = 2; nul(); nn += 4; console.log(nn);
    nn = 2; nul(); nn++; console.log(nn);
    nn = 2; nul(); console.log(nn--, nn);
    nn = 2; nul(); console.log(--nn, nn);
    nn = 2; nul(); console.log(nn *= 3, nn);
}
let s: string | undefined = "a";
function us(): void { s = undefined; }
let sn: string | null | undefined = "a";
function usn(v: string | null | undefined): void { sn = v; }
function sops(): void {
    s = "x"; us(); console.log(s + "b", "b" + s, `${s}!`, s === "x", s === undefined, typeof s, !s, s || "e");
    s = "x"; us(); console.log(s < "z", s > "a", "a" < s, s <= s);
    s = "x"; us(); s += "y"; console.log(s);
    s = "x"; us(); try { console.log(s.trim()); } catch (e) { if (e instanceof Error) { console.log(e.name + ": " + e.message); } }
    s = "x"; us(); try { console.log(s.includes(String(id(3)))); } catch (e) { if (e instanceof Error) { console.log(e.name + ": " + e.message); } }
    sn = "x"; usn(null); console.log(sn + "b", `${sn}`, sn === null, sn === undefined, sn == null, typeof sn, sn || "e");
    sn = "x"; usn(undefined); console.log(sn + "b", `${sn}`, sn === null, sn === undefined, sn == null, typeof sn);
    sn = "x"; usn(null); try { console.log(sn.toString()); } catch (e) { if (e instanceof Error) { console.log(e.name + ": " + e.message); } }
    sn = "x"; usn(undefined); try { console.log(sn.split(",")); } catch (e) { if (e instanceof Error) { console.log(e.name + ": " + e.message); } }
    sn = "x"; usn("back"); try { console.log(sn.trim(), sn + 1); } catch (e) { if (e instanceof Error) { console.log(e.name + ": " + e.message); } }
}
let b: boolean | undefined = true;
function ub(): void { b = undefined; }
function bops(): void {
    b = true; ub(); console.log(b ? 1 : 2, !b, b === true, b === undefined, typeof b, `${b}`);
    b = true; ub(); if (b) { console.log("y"); } else { console.log("n"); }
    b = true; ub(); if (b && id(1) > 0) { console.log("y"); } else { console.log("n"); }
    b = true; ub(); if (!b || id(1) > 0) { console.log("y"); } else { console.log("n"); }
    b = false; ub(); console.log(b === false, b || true);
    b = true; ub(); try { console.log(b.toString()); } catch (e) { if (e instanceof Error) { console.log(e.name + ": " + e.message); } }
}
let v: string | number | boolean | null | undefined = "a";
function sv(x: string | number | boolean | null | undefined): void { v = x; }
function mops(): void {
    v = "a"; sv(5); console.log(v, typeof v, `${v}`, v === "a", v + "z", !v, v ? 1 : 2);
    v = 3; sv("7"); console.log(v - 1, v * 2, -v, +v, v < 10, v === 3, `${v}`);
    v = 3; sv(true); console.log(v - 1, v < 10);
    v = 3; sv(null); console.log(v - 1, v < 10);
    v = 3; sv(undefined); console.log(v - 1, v < 10);
    v = "a"; sv(5); try { console.log(v.trim()); } catch (e) { if (e instanceof Error) { console.log(e.name + ": " + e.message); } }
    v = "a"; sv(null); try { console.log(v.trim()); } catch (e) { if (e instanceof Error) { console.log(e.name + ": " + e.message); } }
    v = "a"; sv(undefined); try { console.log(v.trim()); } catch (e) { if (e instanceof Error) { console.log(e.name + ": " + e.message); } }
    v = 3; sv("a"); try { console.log(v.toFixed(1)); } catch (e) { if (e instanceof Error) { console.log(e.name + ": " + e.message); } }
    v = "a"; sv(6); switch (v) { case "a": console.log("a"); break; case "b": console.log("b"); break; default: console.log("other"); }
    v = "a"; sv(6); v += "x"; console.log(v);
    v = 3; sv("9"); v -= 1; console.log(v);
    v = 3; sv("9"); v++; console.log(v);
}
ops(); nops(); sops(); bops(); mops();
set(4); k = 3; set(8); console.log(k + 1);
k = 2; un(); k += 1; console.log(k);
k = 2; un(); console.log(k++, k);
