// A discriminated union of data shapes (a sealed Go interface with a marker
// method and a getter for the discriminant, declared on each member's
// struct), narrowed by a switch on the discriminant and by 'in' (type
// assertions, rt.Narrow), with an exhaustiveness check; and a union of
// classes narrowed with instanceof, calling a method every member has.
interface Circle {
    kind: "circle";
    r: number;
}
interface Rect {
    kind: "rect";
    w: number;
    h: number;
}
type Shape = Circle | Rect;

function area(s: Shape): number {
    switch (s.kind) {
        case "circle":
            return Math.PI * s.r * s.r;
        case "rect":
            return s.w * s.h;
        default: {
            const unreachable: never = s;
            return unreachable;
        }
    }
}

function width(s: Shape): number {
    return "w" in s ? s.w : 2 * s.r;
}

class Dog {
    constructor(public name: string) {}
    speak(): string {
        return this.name + " barks";
    }
}
class Cat {
    constructor(public name: string) {}
    speak(): string {
        return this.name + " meows";
    }
}
type Pet = Dog | Cat;

function greet(p: Pet): string {
    if (p instanceof Dog) {
        return "good dog, " + p.name;
    }
    return p.speak();
}

const shapes: Shape[] = [{ kind: "circle", r: 1 }, { kind: "rect", w: 2, h: 3 }];
for (const s of shapes) {
    console.log(s.kind, area(s), width(s));
}
console.log(shapes);
const pets: Pet[] = [new Dog("rex"), new Cat("tom")];
for (const p of pets) {
    console.log(greet(p), p.speak());
}
