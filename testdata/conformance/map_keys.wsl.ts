// The keys of maps and the values of sets (WSL-T-0046): SameValueZero, so
// that every NaN is one key and -0 is 0, also in a mixed union; objects,
// arrays, tuples, maps and instances of classes by identity.
const numbers = new Map<number, string>([[NaN, "nan"], [-0, "zero"]]);
numbers.set(0 / 0, "nan again").set(0, "zero again").set(1e21, "big").set(1 / 0, "infinite");
console.log(numbers, numbers.get(NaN), numbers.get(-0), numbers.has(0), numbers.delete(NaN), numbers.has(NaN));
for (const [k] of numbers) {
    console.log(k, 1 / k);
}

const mixed = new Map<string | number | boolean, string>([[1, "number"], ["1", "string"], [true, "boolean"], ["true", "text"]]);
mixed.set(NaN, "nan").set("NaN", "text").set(-0, "zero").set(false, "false").set("", "empty");
mixed.set(0 / 0, "nan again").set(0, "zero again");
console.log(mixed);
console.log(mixed.get(1), mixed.get("1"), mixed.get(true), mixed.get("true"), mixed.get(NaN), mixed.get(0), mixed.get(-0), mixed.get("0"));
console.log(mixed.delete(NaN), mixed.delete(NaN), mixed.has("NaN"), mixed.size);
for (const [k, v] of mixed) {
    if (typeof k === "string") {
        console.log(k + "!", v);
    } else if (typeof k === "number") {
        console.log(1 / k, v);
    } else {
        console.log(k ? "yes" : "no", v);
    }
}

type Size = "s" | "m" | "l";
const prices = new Map<Size, 1 | 2 | 3>([["s", 1], ["m", 2]]);
const size: Size = "l";
prices.set(size, 3);
console.log(prices, prices.get("l"), new Map([[true, 1], [false, 0]]).get(false));

interface Point { x: number; label?: string }
const p: Point = { x: 1 };
const q: Point = { x: 1 };
const points = new Map<Point, string>([[p, "p"], [q, "q"]]);
console.log(points.get(p), points.get(q), points.get({ x: 1 }), points.size);
p.label = "changed";
console.log(points.has(p), points);

const array = [1, 2];
const tuple: [string, number] = ["a", 1];
const inner = new Map([["k", 1]]);
console.log(new Set([array, array, [1, 2]]), new Set<[string, number]>([tuple, tuple, ["a", 1]]), new Map([[inner, "map"]]).get(inner), new Map([[array, tuple]]));

// One object is one key, whichever of its types it is seen through.
interface Named { readonly name: string; hello(): string }
class Animal {
    legs = 4;
    kind(): string { return "animal"; }
}
class Dog extends Animal implements Named {
    name = "rex";
    override kind(): string { return "dog"; }
    hello(): string { return "woof"; }
}
class Cat { lives = 9; }
const dog = new Dog();
const animal: Animal = dog;
const named: Named = dog;
const animals = new Map<Animal, number>([[dog, 1]]);
animals.set(animal, 2).set(new Animal(), 3);
console.log(animals.size, animals.get(dog), animals);
for (const [a] of animals) {
    console.log(a.kind(), a instanceof Dog, a === dog);
}
const nameds = new Set<Named>([dog, named, { name: "lit", hello() { return "hi"; } }]);
nameds.forEach((x) => { console.log(x.name, x.hello()); });
const pets = new Set<Dog | Cat>([dog, new Cat(), dog]);
console.log(pets, pets.has(dog), pets.has(new Cat()));
type Shape = { kind: "circle"; r: number } | { kind: "square"; w: number };
const circle: Shape = { kind: "circle", r: 1 };
const shapes = new Set<Shape>([circle, { kind: "square", w: 2 }, circle]);
for (const shape of shapes) {
    console.log(shape.kind === "circle" ? shape.r : shape.w, shape === circle);
}

// Objects without fields have an identity too.
class Token { static made = 0; }
class SubToken extends Token { }
const tokens: Token[] = [];
for (let i = 0; i < 4; i++) {
    tokens.push(i % 2 === 0 ? new Token() : new SubToken());
}
console.log(new Set(tokens), tokens[0] === tokens[2], tokens[1] === tokens[3], tokens.indexOf(new Token()));
