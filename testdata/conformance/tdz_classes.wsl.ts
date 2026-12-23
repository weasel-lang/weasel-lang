// Uses of a class before its declaration, and of a switch's variables from another
// clause (WSL-T-0027).

function attempt(name: string, f: () => void): void {
    try { f(); console.log(name, "no error"); }
    catch (e) {
        if (e instanceof Error) console.log(name, e.name, e.message, e instanceof TypeError, e instanceof RangeError);
        else console.log(name, "not an error");
    } finally { console.log(name, "finally"); }
}
function side(s: string, v: number): number { console.log("side", s); return v; }
// classes
function make(): A { return new A(side("arg", 1)); }
function stat(): number { return side("l", 1) + A.count + side("r", 2); }
function setStat(): void { A.count = side("v", 2); }
function incStat(): void { A.count++; }
function addStat(): void { A.count += side("v", 2); }
function call(): number { return A.make(side("arg", 1)).v; }
function isB(x: A | null): boolean { return x instanceof B; }
function sub(): number { return new B().v; }
function dstS(): void { [A.count] = [side("ds", 5)]; }
function all(): void {
    attempt("make", () => { console.log(make().v); });
    attempt("stat", () => { console.log(stat()); });
    attempt("setStat", setStat); attempt("incStat", incStat); attempt("addStat", addStat);
    attempt("call", () => { console.log(call()); });
    attempt("isA", () => { try { throw new Error("q"); } catch (e) { console.log(e instanceof E1); } });
    attempt("isB", () => { console.log(isB(null)); });
    attempt("sub", () => { console.log(sub()); });
    attempt("dstS", dstS);
}
all();
class A {
    v: number;
    static count = 10;
    static first = probe();
    static self = make0(3);
    constructor(v: number) { this.v = v; A.count++; }
    static make(v: number): A { return new A(v); }
}
function make0(v: number): number { try { return new A(v).v; } catch (e) { if (e instanceof Error) console.log(e.message); return -2; } }
function probe(): number { try { return A.count; } catch (e) { if (e instanceof Error) console.log("in static:", e.message); return -1; } }
console.log(A.first, A.self);
all();
class B extends A { constructor() { super(7); } }
class E1 extends Error {}
all();
// switch
function sw(k: number): void {
    switch (k) {
        case 1:
            const early = (): number => y;
            attempt("sw early", () => { console.log(early()); });
            let y = 1;
            console.log("one", y, early());
        case 2:
            attempt("sw read", () => { console.log(y); });
            attempt("sw write", () => { y = side("sw", 2); console.log(y); });
        default:
            attempt("sw default", () => { y++; console.log(y); });
    }
}
sw(1); sw(2); sw(3);
function sw2(k: number): void {
    let g: () => string = () => "none";
    for (let i = 0; i < 2; i++) switch (k + i) {
        case 0: g = () => z; attempt("g0", () => { console.log(g()); }); break;
        case 1: attempt("g1", () => { console.log(g()); }); const z = "z" + i; g = () => z; break;
        case 2: attempt("g2", () => { console.log(g(), z); });
    }
    attempt("after", () => { console.log(g()); });
}
sw2(0); sw2(1);
