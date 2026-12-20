// Static fields and methods: package-level variables and functions. A
// static field's initializer runs where the class declaration is
// evaluated, in program order with the other top-level statements.

function note(what: string, v: number): number {
    console.log("init " + what);
    return v;
}

console.log("before the classes");
let made = note("made", 0);

class Registry {
    static first = note("first", 1);
    static count = 0;
    static names: string[] = [];
    static second = Registry.first + note("second", 10);
    static last?: string;
    static readonly limit: number = 3;
    static create(name: string): Registry {
        Registry.count++;
        Registry.names.push(name);
        Registry.last = name;
        made++;
        return new Registry(name, Registry.count);
    }
    static full(): boolean {
        return Registry.count >= Registry.limit;
    }
    constructor(public name: string, public id: number) {}
    describe(): string {
        return this.name + "#" + this.id + " of " + Registry.count;
    }
}

console.log("between the classes", Registry.first, Registry.second, Registry.count, Registry.last);

class Scale {
    static factor = note("factor", Registry.second * 2);
    static apply = (x: number): number => x * Scale.factor;
    static twice(x: number): number {
        return Scale.apply(Scale.apply(x));
    }
}

console.log("after the classes");
const r1 = Registry.create("a");
const r2 = Registry.create("b");
console.log(r1.describe(), r2.describe(), Registry.full(), made);
Registry.create("c");
console.log(Registry.full(), Registry.names, Registry.last, Registry.limit);

// Static fields as targets of compound assignments and ++, with the reads
// in JavaScript's order.
function bump(): number {
    Registry.count += 100;
    return 1;
}
Registry.count += bump();
console.log(Registry.count);
console.log(Registry.count + bump(), Registry.count);
Registry.count = 0;
const old = Registry.count++;
const now = ++Registry.count;
console.log(old, now, Registry.count--, Registry.count);

console.log(Scale.factor, Scale.apply(2), Scale.twice(3));
Scale.factor = 0.5;
console.log(Scale.twice(8));
Scale.apply = (x: number): number => x - Scale.factor;
console.log(Scale.twice(8));

// A static method that a function declared earlier calls once the class
// exists.
function report(): string {
    return Registry.names.join(",") + " " + Counter.total;
}
class Counter {
    static total = 0;
    static add(n: number): number {
        Counter.total += n;
        return Counter.total;
    }
}
Counter.add(2);
Counter.add(5);
console.log(report());
