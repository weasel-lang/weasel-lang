// Unions of classes (WSL-T-0038): unrelated classes, classes of one
// hierarchy (abstract base, overridden methods and accessors, subclasses of
// members) and classes mixed with data shapes, narrowed with instanceof;
// fields, accessors and methods that every member has, read and called
// through the union with virtual dispatch; identity with objects of the
// members and of their base classes; printing; and a union of subclasses
// of Error, which is an error.

class Dog {
    name: string;
    constructor(name: string) { this.name = name; }
    speak(): string { return this.name + " barks"; }
    fetch(n: number): number { return n * 2; }
}
class Cat {
    name: string;
    lives = 9;
    constructor(name: string) { this.name = name; }
    speak(): string { return this.name + " meows"; }
}
type Pet = Dog | Cat;
function about(p: Pet): string {
    if (p instanceof Dog) return p.speak() + " and fetches " + p.fetch(3);
    return p.speak() + " with " + p.lives + " lives";
}
const pets: Pet[] = [new Dog("rex"), new Cat("tom")];
for (const p of pets) console.log(about(p), p.name, p.speak());
console.log(pets);
const d = new Dog("fido");
const p2: Pet = d;
console.log(p2 === d, pets.includes(d), pets[0] === pets[0], pets[1] instanceof Cat);

// hierarchy
abstract class Animal {
    constructor(public label: string) {}
    abstract sound(): string;
    describe(): string { return this.label + " says " + this.sound(); }
}
class Cow extends Animal { sound(): string { return "moo"; } }
class Calf extends Cow { sound(): string { return "mew"; } }
class Duck extends Animal { sound(): string { return "quack"; } describe(): string { return "duck! " + super.describe(); } }
class Robot { label = "r2"; sound(): string { return "beep"; } describe(): string { return "robot " + this.label; } }
type Thing = Cow | Duck | Robot;
const things: Thing[] = [new Cow("bessie"), new Calf("small"), new Duck("donald"), new Robot()];
for (const t of things) {
    console.log(t.describe(), t.sound(), t.label);
    if (t instanceof Animal) console.log("animal", t.label);
    if (t instanceof Calf) console.log("calf", t.describe());
    else if (t instanceof Cow) console.log("cow", t.label);
    else if (t instanceof Robot) console.log("robot");
    else console.log("duck", t.sound());
}
console.log(things);
const calf = new Calf("c2");
const th: Thing = calf;
console.log(th === calf, things.indexOf(calf), th instanceof Cow, th instanceof Calf);
const an: Animal = calf;
console.log(an === th);

abstract class Beast {
    #secret = 1;
    legs: number;
    constructor(legs: number) { this.legs = legs; }
    get kind(): string { return "animal"; }
    abstract noise(): string;
    walk(steps: number, ...extra: number[]): number { return steps * this.legs + extra.length; }
}
class Hound extends Beast {
    constructor() { super(4); }
    get kind(): string { return "dog"; }
    noise(): string { return "woof"; }
}
class Bird extends Beast {
    constructor(public canFly: boolean) { super(2); }
    noise(): string { return "tweet"; }
    walk(steps: number, ...extra: number[]): number { return steps + extra.length * 10; }
}
class Fish { kind = "fish"; fins = 2; noise(): string { return "blub"; } walk(steps: number, ...extra: number[]): number { return 0 * steps + extra.length; } }
type Creature = Hound | Bird | Fish;
const cs: Creature[] = [new Hound(), new Bird(true), new Fish(), new Bird(false)];
for (const c of cs) {
    console.log(c.kind, c.noise(), c.walk(3), c.walk(2, 1, 1));
    if (c instanceof Beast) console.log("legs", c.legs, c.kind);
    else console.log("fins", c.fins);
}
console.log(cs);
function feed(a: Beast): string { return a.kind + " fed"; }
const pair2: Hound | Bird = cs[0] instanceof Hound ? cs[0] : new Bird(true);
console.log(feed(pair2), pair2 === cs[0]);
let maybe: Creature | null = cs.length > 9 ? new Fish() : null;
console.log(maybe?.noise(), maybe === null);
maybe = cs[2] ?? null;
console.log(maybe?.noise(), maybe?.kind, maybe);

interface Pt { x: number; y: number }
class Vec { constructor(public x: number, public y: number) {} len(): number { return Math.sqrt(this.x * this.x + this.y * this.y); } }
type PV = Pt | Vec;
const pvs: PV[] = [{ x: 3, y: 4 }, new Vec(6, 8)];
for (const p of pvs) console.log(p.x + p.y, p instanceof Vec ? p.len() : -1, p);

class NotFound extends Error { code = 404; constructor(what: string) { super(what + " not found"); this.name = "NotFound"; } }
class Conflict extends Error { code = 409; }
function fail(n: number): NotFound | Conflict {
    return n > 0 ? new NotFound("x" + n) : new Conflict("clash");
}
for (const n of [1, 0]) {
    try {
        throw fail(n);
    } catch (e) {
        if (e instanceof NotFound) console.log("nf", e.message, e.code);
        else if (e instanceof Conflict) console.log("cf", e.message, e.code);
    }
    const f = fail(n);
    console.log(f instanceof NotFound, f.message, f.name);
}
