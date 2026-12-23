// Early accesses from methods, getters, callbacks and stored functions, and reads of
// variables without an initializer of each kind of type (WSL-T-0027).

function attempt(name: string, f: () => void): void {
    try { f(); console.log(name, "no error"); }
    catch (e) {
        if (e instanceof Error) console.log(name, e.name, e.message, e instanceof TypeError, e instanceof RangeError);
        else console.log(name, "not an error");
    } finally { console.log(name, "finally"); }
}
function side(s: string, v: number): number { console.log("side", s); return v; }
interface Shape { area(): number; readonly size: number; }
class Sq implements Shape { s = 2; area(): number { return scale * this.s; } get size(): number { return scale; } }
class Base { run(): number { return this.step(); } step(): number { return 1; } }
class Der extends Base { override step(): number { return scale + 100; } cb = (): number => scale + 1; }
class Lazy { static def = (): number => scale + 7; static mk(): Der { return new Der(); } }
const shapes: Shape[] = [new Sq(), { area: () => scale + 3, size: 9 }, { area(): number { return scale + 4; }, size: 8 }];
for (const s of shapes) attempt("area", () => { console.log(s.area()); });
for (const s of shapes) attempt("size", () => { console.log(s.size); });
const base: Base = Lazy.mk();
attempt("virtual", () => { console.log(base.run()); });
attempt("field cb", () => { console.log(new Der().cb()); });
attempt("static fn", () => { console.log(Lazy.def()); });
const reg = new Map<string, () => number>();
reg.set("a", () => scale + 1);
reg.set("b", named);
function named(): number { return scale + 2; }
for (const [k, f] of reg) attempt(k, () => { console.log(f()); });
const o1 = { f: (): number => scale + 8 };
const o2 = [o1];
const o3 = { inner: o2 };
attempt("alias", () => { const e = o3.inner[0]; if (e) console.log(e.f()); });
const pick = Math.random() < 2 ? (): number => scale + 9 : named;
attempt("pick", () => { console.log(pick()); });
function dflt(a = scale): number { return a; }
attempt("default", () => { console.log(dflt()); });
attempt("default given", () => { console.log(dflt(3)); });
function hof(f: () => number): () => number { return () => f() + 1; }
const h = hof(hof(() => scale));
attempt("hof", () => { console.log(h()); });
let slot: () => number = () => 0;
function install(): void { slot = () => scale + 11; }
install();
attempt("slot", () => { console.log(slot()); });
attempt("sortcb", () => { console.log([3, 1, 2].filter((x) => x > scale)); });
attempt("from", () => { console.log(Array.from({ length: 2 }, (_, i) => i + scale)); });
attempt("replace", () => { const x = [1]; x.forEach(() => { scale = 5; }); });
attempt("obj get", () => { const { size } = { size: scale }; console.log(size); });
label: { attempt("lbl", () => { console.log(scale); }); if (shapes.length > 0) break label; }
do { attempt("do", () => { scale++; }); } while (false);
let scale = 10;
for (const s of shapes) console.log(s.area(), s.size);
console.log(base.run(), new Der().cb(), Lazy.def(), h(), slot(), pick(), dflt());
for (const [k, f] of reg) console.log(k, f());
// narrowed references
function narrowed(): void { if (cur !== undefined) console.log(cur + 1); else console.log("undef"); }
attempt("narrowed", narrowed);
let cur: number | undefined = 4;
narrowed(); cur = undefined; narrowed();
function un(): void { console.log(late); }
attempt("un", un);
let late: number | undefined;
un(); late = 2; un();
let late2: number;
attempt("late2", () => { console.log(later3); });
let later3: string;
later3 = "ok"; late2 = 3;
console.log(later3, late2);
type U = { kind: "a"; a: number } | { kind: "b"; b: string };
function desc(): string { switch (un1.kind) { case "a": return "a" + un1.a; case "b": return "b" + un1.b; } }
attempt("union", () => { console.log(desc()); });
let un1: U;
attempt("union unset", () => { console.log(desc()); });
let un2: U | null;
function d2(): string { if (un2 === null) return "null"; if (un2.kind === "a") return "A" + un2.a; return "B" + un2.b; }
attempt("un2 unset", () => { console.log(d2()); });
un1 = { kind: "a", a: 1 }; un2 = null;
console.log(desc(), d2()); un2 = { kind: "b", b: "q" }; un1 = un2; console.log(desc(), d2());
let der: Base; let dern: Der | null;
attempt("der", () => { console.log(der.run()); });
attempt("dern", () => { console.log(dern?.run(), dern === null, dern === undefined, dern ? 1 : 2, dern instanceof Der); });
der = new Der(); dern = null;
attempt("der", () => { console.log(der.run(), der instanceof Der, dern?.run()); });
dern = new Der(); attempt("dern", () => { console.log(dern?.run(), dern?.cb()); });
let tup: [number, string]; let sh: Shape; let st: Set<number>; let rec: Record<string, number>;
attempt("tup", () => { console.log(tup); console.log(tup[1]); });
attempt("tupd", () => { const [a1, b1] = tup; console.log(a1, b1); });
attempt("sh", () => { console.log(sh.area()); });
attempt("st", () => { console.log(st.size, st); });
attempt("rec", () => { console.log(rec["a"]); });
attempt("rec=", () => { rec["a"] = side("rec", 1); });
attempt("opt", () => { console.log(tup?.[0], sh?.size); });
tup = [1, "x"]; sh = new Sq(); st = new Set([1]); rec = { a: 1 };
attempt("all", () => { console.log(tup, tup[1], sh.area(), st, rec); });
