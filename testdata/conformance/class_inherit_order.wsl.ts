// Construction order with inheritance (WSL-T-0035), with a side effect at
// every step: the subclass's parameter defaults, the statements before
// super(…), super's arguments (spread included), the base's field
// initializers, parameter defaults, parameter properties and body, then
// the subclass's field initializers and parameter properties (right after
// super(…) returns, as tsc's esnext output places them) and the rest of
// its body; implicit constructors, which pass their arguments on (rest,
// optional and destructured parameters); a return after super(…).

let n = 0;
function log(s: string): number {
    n++;
    console.log(n, s);
    return n;
}
class A {
    a = log("A.a");
    constructor(x: number = log("A.x default")) {
        log("A body " + x);
    }
}
class B extends A {
    b = log("B.b");
    bb: number;
    constructor(public p: number, q: number = log("B.q default")) {
        log("B pre " + q);
        super(log("super arg"));
        this.bb = log("B.bb");
        log("B post " + this.p + " " + this.a);
    }
}
class C extends B {
    c = log("C.c");
}
class D extends C {
    d = log("D.d");
    constructor(readonly z: number) {
        super(log("D super arg"));
        log("D body " + this.z);
    }
}
console.log(new B(7));
console.log(new C(8));
console.log(new C(8, 9));
console.log(new D(10));
const ds: A[] = [new D(1), new B(2), new A()];
console.log(ds);

function f(s: string): number {
    return log(s);
}
class Base {
    first = f("Base.first");
    items: number[];
    constructor(public tag: string, ...items: number[]) {
        f("Base body " + tag + " " + items.join("+"));
        this.items = items;
    }
}
class Mid extends Base {
    mid = f("Mid.mid");
}
class Opt {
    o = f("Opt.o");
    constructor(public a: number = f("Opt.a default"), { b, c }: { b: number; c: number } = { b: f("b"), c: f("c") }) {
        f("Opt body " + a + " " + b + " " + c);
    }
}
class OptSub extends Opt {}
class Deep extends Mid {
    deep = f("Deep.deep");
    constructor(public z: number = f("Deep.z default"), w?: number) {
        f("Deep pre " + (w ?? -1));
        const args = [f("arg1"), f("arg2")];
        super("deep", ...args, f("arg3"));
        f("Deep post " + this.z + " " + this.items.length);
        if (w === undefined) {
            return;
        }
        f("Deep end");
    }
}
console.log(new Mid("m", 1, 2));
console.log(new Mid("m2"));
console.log(new OptSub());
console.log(new OptSub(5, { b: 6, c: 7 }));
console.log(new Deep());
console.log(new Deep(9, 10));

// A subclass's field initializers see the base's fields, set by then, and
// a method that no subclass overrides may run in a base's constructor.
class Size {
    w = log("Size.w");
    area = 0;
    constructor(public h: number) {
        this.area = this.compute();
    }
    compute(): number {
        return this.w * this.h;
    }
}
class Box extends Size {
    double = this.area * 2;
    label = "box of " + this.w;
}
console.log(new Box(3));
