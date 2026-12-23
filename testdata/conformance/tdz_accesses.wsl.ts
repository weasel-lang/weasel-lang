// Every kind of access to a let or const from a function that runs before the
// declaration (WSL-T-0027): a ReferenceError that can be caught, in JavaScript's order.

function attempt(name: string, f: () => void): void {
    try { f(); console.log(name, "no error"); }
    catch (e) {
        if (e instanceof Error) console.log(name, e.name, e.message, e instanceof TypeError, e instanceof RangeError);
        else console.log(name, "not an error");
    } finally { console.log(name, "finally"); }
}
function side(s: string, v: number): number { console.log("side", s); return v; }
// top level, every kind of access
function read(): number { return n; }
function write(): void { n = side("rhs", 3); }
function add(): void { n += side("add", 3); }
function inc(): void { n++; }
function incv(): number { return side("l", 1) + n++ + side("r", 1); }
function pre(): number { return --n; }
function short(): void { const o = { n }; console.log(o); }
function typ(): string { return typeof n; }
function tpl(): string { return `<${side("t", 1)} ${n} ${side("u", 1)}>`; }
function dst(): void { [n] = [side("dst", 4)]; }
function dst2(): void { ({ a: n } = { a: side("dst2", 4) }); }
function dstd(): void { const none: number[] = []; const [a = n] = none; console.log(a); }
function stmt(): void { n; }
function voidish(): void { n > 1 ? side("a", 1) : side("b", 1); }
function order(): number { return side("before", 1) * n + side("after", 2); }
function args(): void { console.log(side("arg0", 0), n, side("arg2", 2)); }
function idx(): void { const xs = [1, 2, 3, 4, 5]; xs[n] = side("idx", 1); console.log(xs); }
function callee(): number { return f(side("callee arg", 1)); }
function nul(): void { m ??= side("nul", 1); }
function chain(): number | undefined { return o?.v; }
function prop(): void { o.v = side("prop", 2); }
function eqn(): boolean { return n === n; }
function andor(): boolean { return b && side("and", 1) > 0; }
function notb(): boolean { return !b; }
function ifb(): void { if (b) side("if", 1); }
function neg(): number { return -n; }
function arr(): number[] { return [side("x", 1), n, ...xs2]; }
function forof(): void { for (const x of xs2) console.log(x); }
function sw(): void { switch (n) { case 1: console.log("one"); break; default: console.log("other"); } }
function str(): void { s += "x" + side("s", 1); }
function meth(): string { return s.trim(); }
function tern(): void { n = b ? 1 : side("tern", 2); }
function ret(): () => number { return () => n; }
function thr(): void { throw new Error(s); }
function nested(): void { attempt("nested", () => { n = 1; }); n; }
function spreadobj(): void { console.log({ ...o, w: 1 }); }
function delta(): number { let t = 1; t += n; return t; }
function all(tag: string): void {
    console.log("==", tag);
    attempt("read", () => { console.log(read()); });
    attempt("write", write); attempt("add", add); attempt("inc", inc);
    attempt("incv", () => { console.log(incv()); }); attempt("pre", () => { console.log(pre()); });
    attempt("short", short); attempt("typ", () => { console.log(typ()); }); attempt("tpl", () => { console.log(tpl()); });
    attempt("dst", dst); attempt("dst2", dst2); attempt("dstd", dstd); attempt("stmt", stmt); attempt("voidish", voidish);
    attempt("order", () => { console.log(order()); }); attempt("args", args); attempt("idx", idx);
    attempt("callee", () => { console.log(callee()); }); attempt("nul", nul); attempt("chain", () => { console.log(chain()); });
    attempt("prop", prop); attempt("eqn", () => { console.log(eqn()); }); attempt("andor", () => { console.log(andor()); });
    attempt("notb", () => { console.log(notb()); }); attempt("ifb", ifb); attempt("neg", () => { console.log(neg()); });
    attempt("arr", () => { console.log(arr()); }); attempt("forof", forof); attempt("sw", sw); attempt("str", str);
    attempt("meth", () => { console.log(meth()); }); attempt("tern", tern); attempt("ret", () => { console.log(ret()()); });
    attempt("thr", thr); attempt("nested", nested); attempt("spreadobj", spreadobj); attempt("delta", () => { console.log(delta()); });
}
all("early");
let n = 1;
all("after n");
let m: number | null = null;
const f = (x: number): number => x * 2;
const o = { v: 1 };
let b = true;
const xs2 = [7, 8];
let s = "s";
all("after all");
