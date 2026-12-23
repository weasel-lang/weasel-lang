// Early accesses as operands and targets of each kind of expression: what is
// evaluated before the ReferenceError (WSL-T-0027).

function attempt(name: string, f: () => void): void {
    try { f(); console.log(name, "no error"); }
    catch (e) {
        if (e instanceof Error) console.log(name, e.name, e.message, e instanceof TypeError, e instanceof RangeError);
        else console.log(name, "not an error");
    } finally { console.log(name, "finally"); }
}
function side(s: string, v: number): number { console.log("side", s); return v; }
let ufn: (a: number) => number; let umix: string | number;
class Acc { x = 1; get size(): number { console.log("get"); return this.x; } set size(v: number) { console.log("set"); this.x = v; } static k = 3; m(a: number): number { return a; } }
attempt("ufn(x)", () => { console.log(ufn(x)); });
attempt("ufn(C.k)", () => { console.log(ufn(D.k)); });
attempt("ufn(1)", () => { console.log(ufn(side("u", 1))); });
const acc0: Acc | undefined = Math.random() < 2 ? new Acc() : undefined;
attempt("chain arg", () => { console.log(acc0?.m(x)); });
attempt("chain recv", () => { console.log(acc.m(side("no", 1))); });
attempt("elem", () => { xs[side("i", 0)] = side("v", 1); });
attempt("elem c", () => { const q = xs; q[side("i", 0)] = x; });
attempt("elem r", () => { console.log(xs[side("i", 0)]); });
attempt("acc=", () => { acc.size = side("v", 1); });
attempt("acc+=", () => { acc.size += side("v", 1); });
attempt("acc++", () => { acc.size++; });
attempt("o+=", () => { o.v += side("v", 1); });
attempt("o++", () => { console.log(o.v++); });
attempt("o2", () => { o.v = x; });
attempt("dict", () => { d["a"] = side("v", 1); });
attempt("dict del", () => { delete d[key(side("k", 1))]; });
attempt("dict in", () => { console.log("a" in d); });
attempt("dict get", () => { console.log(d["q"]); });
attempt("forin", () => { for (const k in d) console.log(k); });
attempt("inst", () => { console.log(acc instanceof D); });
attempt("inst2", () => { if (acc0) console.log(acc0 instanceof D); });
attempt("len", () => { console.log(Array.from({ length: len }, (_, i) => i)); });
attempt("dest", () => { const { v } = o; console.log(v); });
attempt("dest arr", () => { const [a, ...r] = xs; console.log(a, r); });
attempt("dest asg", () => { let a = 0; [a, x] = [side("p", 1), side("q", 2)]; console.log(a); });
attempt("dest prop", () => { [o.v, acc.x] = [side("p", 1), side("q", 2)]; });
attempt("swtag", () => { switch (x) { case 1: let q = 1; console.log(q); case 2: q = 2; } });
attempt("case", () => { switch (side("t", 1)) { case x: console.log("x"); } });
attempt("concat", () => { console.log("a" + x + side("z", 1)); });
attempt("cmp", () => { console.log(side("a", 1) < x, x > side("b", 1)); });
attempt("bits", () => { console.log(side("a", 1) | x, ~x); });
attempt("pow", () => { console.log(side("a", 2) ** x % side("b", 2)); });
attempt("math", () => { console.log(Math.max(side("a", 1), x, side("b", 2))); });
attempt("while", () => { while (side("w", 1) > x) break; });
attempt("for", () => { for (let i = x; i < 3; i++) console.log(i); });
attempt("throw", () => { throw new Error("m" + x); });
function tr(): number { try { return x; } finally { side("fin", 1); } }
attempt("tr", () => { console.log(tr()); });
attempt("push", () => { const l: number[] = []; l.push(side("a", 1), x); console.log(l); });
attempt("tuple", () => { const t: [number, number] = [side("a", 1), x]; console.log(t); });
attempt("newmap", () => { console.log(new Map([["a", x]])); });
attempt("chainasg", () => { let a = 0; a = x = side("r", 1); console.log(a); });
attempt("objlit", () => { console.log({ a: side("a", 1), x, b: side("b", 1) }); });
attempt("setter arg", () => { const c = new Acc(); c.size = x; });
attempt("isNaN", () => { console.log(Number.isNaN(x), String(x), x.toFixed(1)); });
attempt("cond", () => { console.log(side("c", 1) > 0 && x > 0 || side("d", 1) > 0); });
attempt("nn", () => { console.log(maybe ?? side("m", 1)); });
attempt("nneq", () => { console.log(maybe === undefined, maybe !== null); });
attempt("orx", () => { console.log(maybe || side("m", 1), x && 1); });
function key(n: number): string { return "k" + n; }
let x = 1;
const xs = [1, 2]; const acc = new Acc(); const o = { v: 1 }; const d: Record<string, number> = { a: 1 }; const len = 2;
let maybe: number | undefined = 3;
class D extends Acc { static override k = 5; }
ufn = (a) => a; umix = "x";
attempt("ufn(x)", () => { console.log(ufn(x), D.k, len, maybe, o, d, xs, umix); });
