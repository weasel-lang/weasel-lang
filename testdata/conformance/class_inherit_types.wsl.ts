// Objects of a hierarchy where their type changes (WSL-T-0035): a
// subclass where the base is expected (array elements, function results,
// contextual arrow functions, data shapes' properties, conditional
// expressions, optional parameters, values that may be null or undefined),
// and back after narrowing.

class A { v = 1; who(): string { return "A"; } }
class B extends A { override who(): string { return "B"; } }
const bs: B[] = [new B()];
const f: (b: B) => string = (a: A) => a.who();
console.log(f(new B()));
const g: () => A = () => new B();
console.log(g().who());
const h = (): A => new B();
console.log(h().who());
const pairs: { a: A }[] = [{ a: new B() }];
console.log(pairs[0]?.a.who());
const sorted = [new B(), new A()].map((x) => x.who());
console.log(sorted, bs.length);
const mixed = [new B(), new A()];
console.log(mixed.map((x) => x.who()), mixed);
const cond = Math.random() < 2 ? new B() : new A();
console.log(cond.who(), cond);

function maybeA(i: number): A | undefined {
    return i === 0 ? undefined : i === 1 ? new A() : new B();
}
function maybeB(i: number): B | null | undefined {
    return i === 0 ? null : i === 1 ? undefined : new B();
}
function describe(x?: A): string {
    return x === undefined ? "none" : x.who();
}
for (let i = 0; i < 3; i++) {
    const x = maybeA(i);
    const y = maybeB(i);
    let z: A | null | undefined = y;
    console.log(describe(x), describe(y ?? undefined), x instanceof B, y instanceof B, z === y, z instanceof B);
    if (x instanceof B) {
        console.log("a B", x.who());
    }
    if (z instanceof B) {
        console.log("z is a B", z.who());
    }
    z = x;
    console.log(z === x, z === y);
}
const nodes: (A | null)[] = [new B(), null, new A()];
console.log(nodes, nodes.map((x) => x?.who()));
