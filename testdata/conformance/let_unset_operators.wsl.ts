// Operators and statements on a let without an initializer, of each kind of type,
// before and after it is assigned (WSL-T-0027).

function attempt(name: string, f: () => void): void {
    try { f(); console.log(name, "no error"); }
    catch (e) {
        if (e instanceof Error) console.log(name, e.name, e.message, e instanceof TypeError, e instanceof RangeError);
        else console.log(name, "not an error");
    } finally { console.log(name, "finally"); }
}
function side(s: string, v: number): number { console.log("side", s); return v; }
let y: number; let done: boolean; let s: string; let lit: "a" | "b"; let nl: (number | undefined)[] | null; let nm: Map<string, number | null> | null;
let fx: ((n: number) => string) | null; let err: Error; let mix: string | number | null;
function sw(): void { switch (y) { case 1: console.log("1"); break; case 2: console.log("2"); break; default: console.log("d"); } }
function ex(): string { switch (lit) { case "a": return "A"; case "b": return "B"; default: { const never: never = lit; return "never"; } } }
function all(): void {
    attempt("or", () => { console.log(y || 3, done || true, s || "e"); });
    attempt("cond", () => { let n = 0; while (!done) { n++; if (n > 2) break; } console.log(n, done ? 1 : 2, done === true, done === false); });
    attempt("sw", sw);
    attempt("print", () => { console.log(nl, nm, mix, [1].map((v) => `${v}${y}`)); });
    attempt("fx", () => { console.log(fx === null ? "null" : fx === undefined ? "undef" : fx(1)); });
    attempt("fx2", () => { console.log(fx?.(2)); });
    attempt("err", () => { console.log(err.message); });
    attempt("errthrow", () => { console.log(err instanceof Error); });
    attempt("cmp", () => { console.log(y < 1, y === 0, s === "", y !== y, s < "b", mix === null, mix === undefined, typeof mix); });
    attempt("arith", () => { console.log(y - 1, y ** 2, y | 0, ~y, -y, +y, y % 2, Math.max(1, 2) + y); });
    attempt("concat", () => { console.log("a" + y, `${s}${s}`); });
    attempt("asg", () => { let t = 1; t += y; t *= 2; console.log(t); });
}
all();
attempt("post", () => { console.log(y++, y, ++y); });
y = 1; attempt("nullasg", () => { y += 7; console.log(y); });
done = true; s = "z"; lit = "b"; nl = [1, undefined]; nm = new Map([["a", null]]); fx = (n) => "f" + n; err = new Error("boom"); mix = null;
all(); console.log(ex());
nl = null; nm = null; fx = null; mix = 3; all();
let z: number;
attempt("z ??=", () => { z = 7; console.log(z); });
z = 2;
for (let i: number, n = 0; n < 2; n++) { const g = (): void => { console.log("i", i); }; g(); i = n; g(); }
class H { static early = (): number => w * 2; read(): string { return typeof w; } }
let w: number;
console.log(new H().read(), H.early());
w = 4; console.log(new H().read(), H.early());
function reset(): void { let v: { n: number }; const init = (): void => { v = { n: 1 }; }; const get = (): number => v.n; attempt("v", () => { console.log(get()); }); init(); console.log(get()); }
reset(); reset();
let done2: boolean; let tries = 0;
const poll = (): void => { tries++; if (tries > 3) done2 = true; if (!done2) poll(); };
poll(); console.log(tries); done2 = false;
{ let st: number; class_(); function class_(): void { st = 1; console.log(st); st++; console.log(st); } }
try { let tq: number; const rd = (): number => tq + 1; if (tries > 100) { tq = 1; } else { throw new Error("t"); } console.log(rd()); } catch (e) { if (e instanceof Error) console.log(e.message); }
