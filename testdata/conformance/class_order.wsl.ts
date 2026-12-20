// The order in which new C(…) runs, as JavaScript (useDefineForClassFields)
// defines it: the arguments, then the field initializers in declaration
// order, then the parameters' default values, then the parameter
// properties (assigned at the top of the constructor's body, as tsc emits
// them), then the body. A printed object lists the parameter properties
// first, then the other fields in declaration order.

let step = 0;
function trace(what: string, value: number): number {
    step++;
    console.log(step + ": " + what);
    return value;
}

class Ordered {
    first = trace("field first", 1);
    second: number = trace("field second", this.first + 1);
    third: string;
    fourth: number | undefined;
    constructor(
        public a: number,
        public b: number = trace("default b", 20),
        readonly c = trace("default c", a + b),
    ) {
        trace("body, a=" + this.a + " b=" + this.b + " c=" + this.c + " second=" + this.second, 0);
        this.third = "t" + (this.a + this.b + this.c);
        trace("third assigned", 0);
        console.log("in the body:", this);
        this.show("from the constructor");
    }
    show(where: string): void {
        console.log(where + ":", this.first, this.second, this.third, this.fourth, this.a, this.b, this.c);
    }
}

console.log("first object");
const o1 = new Ordered(trace("argument a", 1));
console.log(o1);
console.log("second object");
const o2 = new Ordered(trace("argument a", 5), undefined, trace("argument c", 7));
o2.fourth = 4;
console.log(o2);
o2.show("later");

// Field initializers that read earlier fields, and side effects in each.
class Chain {
    log: string[] = [];
    x = trace("x", 1);
    y = this.x + trace("y", 10);
    z = this.y * trace("z", 2);
    w = this.log.push("w" + this.z);
}
console.log(new Chain());

// Fields assigned in the constructor in another order than declared keep
// their declared order.
class Swapped {
    p: string;
    q: string;
    r: number;
    constructor(seed: number) {
        this.r = seed;
        this.q = "q" + seed;
        this.p = "p" + seed;
    }
}
console.log(new Swapped(3));

// A constructor that returns early, and fields assigned in a loop after the
// object is complete.
class Early {
    items: number[] = [];
    total = 0;
    constructor(n: number) {
        if (n < 0) {
            return;
        }
        for (let i = 1; i <= n; i++) {
            this.items.push(i);
            this.total += i;
        }
    }
}
console.log(new Early(-1), new Early(4));

// Arrow-function fields are created in order, with the object they belong
// to; calling one later sees the whole object.
class Greeter {
    greeting = trace("greeting", 0) === 0 ? "hello" : "hi";
    greet = (who: string): string => this.greeting + ", " + who + " (" + this.name + ")";
    constructor(public name: string) {}
}
const g = new Greeter("g1");
console.log(g.greet("ada"));
g.greeting = "bye";
console.log(g.greet("bob"));
