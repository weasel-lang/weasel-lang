// What stays unsupported about behavioural interfaces (WSL-T-0037), as the
// validator reports it: optional, generic and toString methods, generic
// interfaces, accessors in interfaces, extending a class, reading or
// assigning a method (decision D), a property as a destructuring target,
// 'this' in an object literal's method, spreading into a behavioural
// literal, instanceof of a class whose objects are not values of the
// interface, and printing a value that may hold an object that cannot be
// printed.

interface Repo {
    readonly size: number;
    note: string;
    find(id: number): string;
    // @expect WSL2002 @line 15
    load?(): void;
    // @expect WSL2002 @line 17
    map<T>(f: (s: string) => T): T;
    // @expect WSL2002 @line 19
    toString(): string;
}
// @expect WSL2002 @line 22
interface Gen<T> { get(): T }
interface Sized {
    // @expect WSL2002 @line 25
    get size(): number;
    area(): number;
}
class Base {
    x = 1;
    m(): number { return 1; }
}
// @expect WSL2002 @line 33
interface FromClass extends Base { y: number }

interface Shape {
    label: string;
    area(): number;
}
class Square {
    label = "sq";
    area(): number { return 4; }
}
const s: Shape = new Square();
// @expect WSL2002 @line 45
const area = s.area;
// @expect WSL2002 @line 47
s.area = () => 2;
// @expect WSL2002 @line 49
({ label: s.label } = { label: "x" });
// @expect WSL2002 @line 51
const lit = { n: 1, get() { return this.n; } };
const extra = { label: "x" };
// @expect WSL2002 @line 54
const spread: Shape = { ...extra, area: () => 1 };
// @expect WSL2002 @line 56
if (s instanceof Base) {
    console.log("base");
}

interface Task {
    run(): string;
}
class Failure extends Error {
    run(): string { return this.message; }
}
const anon = (): string => "anon";
const t: Task = Math.random() < 2 ? new Failure("f") : { run: anon };
// @expect WSL2003 @line 69
console.log(t);
