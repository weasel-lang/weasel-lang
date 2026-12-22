// Operands that convert to the type of their slot, a mixed union, a union of
// object types or an interface, keep the value they had when JavaScript
// evaluates them, whatever a later operand assigns (WSL-T-0054). The Go
// conversion, any(acc), is not a call, so Go need not evaluate it in order.
type Mixed = number | string;

let acc = 0;
let str = "s";
function n(): number { acc += 1; return acc; }
function s(): string { str += "x"; return str; }
const r: Mixed[] = [acc, n()];
console.log(r);

// Array literals: writes by a function, an assignment, ++ and a callback.
const direct: Mixed[] = [acc, acc = 5, acc, acc++, acc, --acc, acc, acc += 2, acc, str, str = "t", str];
console.log(direct);
const callback: Mixed[] = [acc, [1, 2].map((v) => { acc = v * 10; return v; }).length, acc, [2, 1].sort((a, b) => { acc = 0; return a - b; }).length, acc];
console.log(callback);
const exprs: Mixed[] = [acc + 1, -acc, acc * 2, str + "!", `${str}?`, acc % 2, acc | 0, n(), s(), acc + 1, str];
console.log(exprs);
const constant = 7;
const constants: Mixed[] = [constant, constant + 1, -0, 1.5, "a", n()];
console.log(constants, typeof constants[0]);

// Function arguments, with rest and default parameters, and method arguments.
const show = (a: Mixed, b: Mixed, c: Mixed = acc): void => { console.log(a, b, c); };
const rest = (first: Mixed, ...more: Mixed[]): void => { console.log(first, more); };
show(acc, n());
show(acc, n(), acc);
show(str, s(), str);
show(acc, [1].filter(() => { acc = 50; return true; }).length, acc);
rest(acc, n(), acc, acc = 1, acc);
r.push(acc, n(), str, s(), acc);
console.log(r);

// Object properties, tuple elements and nested literals.
const obj: { a: Mixed; b: Mixed; c: Mixed } = { a: acc, b: n(), c: acc };
console.log(obj);
const tuple: [Mixed, Mixed, Mixed] = [str, s(), str];
console.log(tuple);
const nested: { list: Mixed[]; pair: [Mixed, Mixed]; v: Mixed }[] = [{ list: [acc, n()], pair: [acc, n()], v: acc }, { list: [acc], pair: [n(), acc], v: str }];
console.log(nested);

// Maps, sets and dictionaries.
const map = new Map<Mixed, Mixed>([[acc, n()], [str, s()], [n(), acc]]);
map.set(acc, n()).set(str, acc = 100);
console.log(map);
console.log(new Set<Mixed>([acc, n(), acc, str, s()]));
const dict: Record<string, Mixed> = { a: acc, b: n(), [str]: s(), c: str };
dict[str] = s();
console.log(dict);

// Constructor arguments.
class Pair {
    a: Mixed;
    b: Mixed;
    constructor(a: Mixed, b: Mixed) { this.a = a; this.b = b; }
}
console.log(new Pair(acc, n()), new Pair(str, s()), new Pair(acc, acc = 0));

// Properties, tuple elements, and fields and static fields of a class.
const box = { v: 1, w: "w" };
const pair: [number, string] = [1, "p"];
class Counter {
    static total = 1;
    count = 1;
    #hidden = 1;
    next(): string { this.count++; this.#hidden++; Counter.total++; return "next"; }
    all(): Mixed[] { return [this.count, this.#hidden, Counter.total, this.next(), this.count, this.#hidden, Counter.total]; }
}
const change = (): number => { box.v += 1; box.w += "!"; pair[0] += 1; pair[1] += "!"; return 0; };
const reads: Mixed[] = [box.v, box.w, pair[0], pair[1], change(), box.v, box.w, pair[0], pair[1]];
console.log(reads);
show(box.v, box.v = 10, box.v++);
show(pair[0], pair[0]++, pair[0]);
show(box.w, ["a"].map((v) => { box.w = v; return v; }).length, box.w);
console.log(new Counter().all());

// Narrowed, optional and conditional operands, and values that are already
// of a mixed union.
type Wide = Mixed | boolean | null | undefined;
let maybe: number | undefined;
let nullable: string | null = null;
let flag = true;
let mixed: Mixed = 0;
const reset = (): void => { maybe = 1; nullable = "set"; flag = true; mixed = acc < 0 ? 2 : "mixed"; };
const clear = (): string => { maybe = undefined; nullable = null; flag = false; mixed = "cleared"; return "|"; };
const operands = (): void => {
    reset();
    const whole: Wide[] = [maybe, nullable, flag, !flag, mixed, clear(), flag];
    console.log(whole);
    reset();
    if (maybe !== undefined && nullable !== null && typeof mixed === "string") {
        const narrowed: Wide[] = [maybe, nullable, mixed, clear()];
        console.log(narrowed);
    }
    reset();
    const chosen: Wide[] = [maybe ?? "none", nullable ?? 0, flag ? acc : str, flag && acc, mixed || 0, clear(), maybe ?? "none"];
    console.log(chosen);
};
operands();
let same = 5;
const five = (): Mixed => { same = 6; return 5; };
console.log(same === five(), same);

// Objects converted to a union of object types, and to an interface.
type Shape = { kind: "circle"; r: number } | { kind: "square"; side: number };
let circle: { kind: "circle"; r: number } = { kind: "circle", r: 1 };
const grow = (): Shape => { circle = { kind: "circle", r: circle.r + 1 }; return circle; };
const shapes: Shape[] = [circle, grow(), circle];
console.log(shapes);
const both = (a: Shape, b: Shape): void => { console.log(a, b); };
both(circle, grow());
interface Named { label(): string }
class Dog implements Named {
    name: string;
    constructor(name: string) { this.name = name; }
    label(): string { return this.name; }
}
class Rock { weight = 1; }
let dog = new Dog("one");
const swap = (): Dog => { dog = new Dog("two"); return dog; };
const named: Named[] = [dog, swap(), dog];
console.log(named.map((x) => x.label()));
dog = new Dog("one");
const things: (Dog | Rock)[] = [dog, swap(), new Rock()];
console.log(things);

// The message and name of an error.
let error: Error = new Error("first");
const fail = (): number => { error = new RangeError("second"); return 0; };
const texts: Mixed[] = [error.message, error.name, fail(), error.message, error.name];
console.log(texts);

// Functions named as Go's types are.
function any(x: number): number { return x + 1; }
function float64(x: number): string { return `f${x}`; }
const calls: Mixed[] = [any(acc), float64(acc), acc, n(), any(acc), float64(acc)];
console.log(calls);
