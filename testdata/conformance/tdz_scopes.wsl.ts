// Early accesses in blocks, loops, recursion, initializers and patterns, and through
// functions that are reached indirectly (WSL-T-0027).

function attempt(name: string, f: () => void): void {
    try { f(); console.log(name, "no error"); }
    catch (e) {
        if (e instanceof Error) console.log(name, e.name, e.message, e instanceof TypeError, e instanceof RangeError);
        else console.log(name, "not an error");
    } finally { console.log(name, "finally"); }
}
function side(s: string, v: number): number { console.log("side", s); return v; }
// blocks, loops, recursion, own initializer
function block(k: number): void {
    show();
    const v = k * 10;
    show();
    function show(): void { attempt("show " + k, () => { console.log(v); }); }
    if (k > 0) block(k - 1);
    show();
}
block(2);
const saved: (() => number)[] = [];
for (let i = 0; i < 3; i++) {
    saved.push(() => w);
    attempt("loop " + i, () => { console.log(saved[i]!==undefined); const g = saved[i]; if (g) console.log(g()); });
    if (i === 1) continue;
    let w = i * 100;
    w++;
}
for (const g of saved) attempt("later", () => { console.log(g()); });
function own(): void {
    const x: number = ((): number => { return peek(); })();
    function peek(): number { return x; }
    console.log(x);
}
attempt("own", own);
function apply(f: () => number): number { try { return f(); } catch (e) { return -1; } }
const selfie: number = apply(() => selfie + 1);
console.log(selfie);
let leak: (() => number) | null = null;
try {
    leak = () => q;
    const q = ((): number => { throw new Error("init"); })();
    console.log(q);
} catch (e) { if (e instanceof Error) console.log(e.message); }
if (leak !== null) { const l = leak; attempt("leak", () => { console.log(l()); }); }
// indirect paths
const table = { run(): number { return hidden; }, go: (): number => hidden + 1 };
attempt("table.run", () => { console.log(table.run()); });
attempt("table.go", () => { console.log(table.go()); });
function a1(): number { return a2(); }
function a2(): number { return [3].map((x) => x + hidden)[0] ?? 0; }
attempt("map", () => { console.log(a1()); });
class K {
    static count = 0;
    f = hidden0();
    constructor() { K.count += 1; }
    get g(): number { return hidden; }
    m(): number { return hidden * 2; }
}
function hidden0(): number { return late ? hidden : 5; }
let late = false;
const k = new K();
attempt("getter", () => { console.log(k.g); });
attempt("method", () => { console.log(k.m()); });
const xs = [3, 1, 2];
attempt("sort", () => { xs.sort((p, q) => (p - q) * hidden); });
const hidden = 42;
late = true;
console.log(table.run(), table.go(), a1(), k.g, k.m(), new K().f);
{
    attempt("inner", () => { console.log(inner()); });
    let z = "z";
    function inner(): string { return z; }
    console.log(inner());
}
// recursive arrows
const fact = (n: number): number => (n <= 1 ? 1 : n * fact(n - 1));
console.log(fact(5));
const api = { a(n: number): number { return n === 0 ? 0 : api.b(n - 1); }, b: (n: number): number => (n === 0 ? 1 : api.a(n - 1)) };
console.log(api.a(5));
// patterns
attempt("pat", () => { console.log(pa(), pb()); });
function pa(): number { return pA; }
function pb(): number { return pB; }
const { pA, pB = apply(() => pA + 1), pC = apply(() => pC2), pC2 }: { pA: number; pB?: number; pC?: number; pC2: number } = { pA: 1, pC2: 5 };
console.log(pa(), pb(), pC, pC2);
const pr: [number | undefined, number] = [undefined, 9];
const [r0 = apply((): number => r1), r1] = pr;
console.log(r0, r1);
const [t0, t1]: [number, number] = [apply((): number => t0), apply(() => 3)];
console.log(t0, t1);
const mk = (f: () => number): number[] => [apply(f), 2];
const [u0, u1] = mk((): number => (u1 ?? 0) + 1);
console.log(u0, u1);
