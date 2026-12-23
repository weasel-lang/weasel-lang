// The default value of a parameter property is reached through the object, not
// only through the parameter's name (WSL-T-0027).

function attempt(label: string, f: () => void): void {
    try { f(); } catch (e) { console.log(label, e instanceof Error ? e.name + ": " + e.message : "?"); }
}
interface Handlers { get: () => number; all: (() => number)[] }
class A { constructor(public cb: () => number = () => x) {} }
class B extends A { run(): number { return this.cb(); } }
class C {
    constructor(private readonly h: Handlers = { get: () => x + 1, all: [() => x + 2] }) {}
    get first(): number { return this.h.get(); }
    second(): number { const f = this.h.all[0]; return f ? f() : -1; }
}
class D { constructor(readonly set: (n: number) => void = (n) => { x = n; }) {} }
class E { constructor(readonly fact: (n: number) => number = (n) => (n <= 1 ? 1 : n * fact(n - 1))) {} }
class F { constructor(readonly read: () => void = () => { console.log("late", late); }) {} }
function all(): void {
    attempt("cb", () => { console.log(new A().cb()); });
    attempt("given", () => { console.log(new A(() => 7).cb()); });
    attempt("inherited", () => { console.log(new B().run()); });
    attempt("getter", () => { console.log(new C().first); });
    attempt("array", () => { console.log(new C().second()); });
    attempt("set", () => { new D().set(3); });
    attempt("fact", () => { console.log(new E().fact(5)); });
    attempt("read", () => { new F().read(); });
}
all();
let x = 1;
let late: number;
new F().read();
late = 2;
all();
console.log(x);
