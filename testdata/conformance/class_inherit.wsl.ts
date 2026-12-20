// Single inheritance (WSL-T-0035): inherited fields, methods, accessors and
// statics; overriding with virtual dispatch through a value typed as the
// base and through 'this' in a base method, at three levels; overridden
// accessors; super.m() and super.x (read, assigned, compound); protected
// and private members; a base method returning 'this' called on a subclass;
// instanceof and === across the hierarchy.

class Animal {
    static count = 0;
    static kind = "animal";
    #secret = 1;
    protected legs: number;
    constructor(public name: string, legs = 4) {
        this.legs = legs;
        Animal.count++;
    }
    speak(): string {
        return this.name + " makes " + this.sound();
    }
    sound(): string {
        return "...";
    }
    get description(): string {
        return this.name + "/" + this.legs;
    }
    set description(v: string) {
        this.name = v;
    }
    get loud(): string {
        return this.sound().repeat(2);
    }
    peek(): number {
        return this.#secret;
    }
    self(): this {
        return this;
    }
    static create(name: string): Animal {
        return new Animal(name);
    }
}

class Dog extends Animal {
    #secret = "dog";
    tricks: string[] = [];
    constructor(name: string) {
        super(name);
    }
    override sound(): string {
        return "woof";
    }
    override get description(): string {
        return "dog " + super.description;
    }
    override set description(v: string) {
        super.description = v + "!";
    }
    learn(t: string): this {
        this.tricks.push(t);
        return this;
    }
    dogSecret(): string {
        return this.#secret + this.peek();
    }
}

class Puppy extends Dog {
    override sound(): string {
        return "yip (" + super.sound() + ")";
    }
    get age(): number {
        return this.legs;
    }
}

const a: Animal = new Puppy("rex");
console.log(a.speak(), a.loud, a.description);
a.description = "max";
console.log(a.name, a.description);
const p = new Puppy("bo").learn("sit").learn("roll");
console.log(p.tricks, p.age, p.dogSecret(), p.peek());

const animals: Animal[] = [new Animal("cat"), new Dog("fido"), p];
for (const x of animals) {
    console.log(x.speak(), x instanceof Dog, x instanceof Puppy, x instanceof Animal, x.self() === x);
    if (x instanceof Dog) {
        console.log("dog with", x.tricks.length, "tricks:", x.dogSecret());
    }
}

// Statics: a subclass reads its base's (the same variable) unless it
// declares its own.
console.log(Animal.count, Dog.count, Puppy.kind, Dog.create("z").speak());
Animal.count += 10;
console.log(Puppy.count);

// Identity across the hierarchy.
function pick(i: number): Animal | undefined {
    return i > 0 ? animals[i] : undefined;
}
let maybe = pick(0);
console.log(maybe instanceof Dog);
maybe = pick(2);
console.log(maybe instanceof Dog, maybe === p, p === maybe);
const d: Dog = p;
console.log(d === a, d === p, animals[1] === animals[2]);

// Overridden accessors in compound assignments, statics redeclared, and
// overridden arrow-function fields, which the subclass's initializer
// assigns after super(…).
let trace = "";
function t(s: string): number {
    trace += s + ";";
    return 0;
}
class Counter {
    static label = "counter";
    protected n = 0;
    get count(): number {
        t("get " + this.name());
        return this.n;
    }
    set count(v: number) {
        t("set " + v);
        this.n = v;
    }
    name(): string {
        return "Counter";
    }
    step(by = 1): number {
        this.count += by;
        return this.count;
    }
    fn = (): string => "base fn " + this.name();
    later(): () => string {
        return () => "later " + this.name();
    }
}
class Doubler extends Counter {
    static override label = "doubler";
    override get count(): number {
        t("dget");
        return super.count * 2;
    }
    override set count(v: number) {
        t("dset");
        super.count = v;
    }
    override name(): string {
        return "Doubler";
    }
    override step(by = 5): number {
        return super.step(by) + 1000;
    }
    override fn = (): string => "derived fn " + this.name();
    arrowSuper(): number {
        const f = () => super.step(2);
        return f();
    }
    bump(): number {
        super.count += 1;
        super.count++;
        return this.n;
    }
}
const c: Counter = new Doubler();
console.log(c.step(), c.count, trace);
trace = "";
c.count += 3;
c.count++;
console.log(c.count, trace);
console.log(c.fn(), new Counter().fn(), c.later()(), Counter.label, Doubler.label);
const m: Counter | undefined = Math.random() < 2 ? c : undefined;
console.log(m?.name(), m?.count, m?.step(1));
const db = new Doubler();
trace = "";
console.log(db.arrowSuper(), db.bump(), db.count, trace);
