// Values that cannot flow into a union of object types (WSL-T-0038, under
// WSL-A-0003 rule 5), reported by the lowering: an object of a shape with
// more properties than any member, an array of a member where an array of
// the union is expected (JavaScript shares the array), a value of a union
// of classes where a behavioural interface is expected, and an object whose
// property has a literal type where the same property is wider (a literal
// type is part of a data shape's structure, so that no alias of a wider
// type can change a discriminant).
type R = { kind: "r"; v: number };
type S = { kind: "s"; w: string };
type RS = R | S;
const extra = { kind: "r" as const, v: 1, more: true };
// @expect WSL2002 @line 14
const rs: RS = extra;
const onlyR: R[] = [{ kind: "r", v: 2 }];
// @expect WSL2002 @line 17
const all: RS[] = onlyR;
type Wide = { kind: string; v: number };
const r: R = { kind: "r", v: 3 };
// @expect WSL2002 @line 21
const wide: Wide = r;
interface Speaker {
    speak(): string;
}
class Dog {
    speak(): string { return "woof"; }
}
class Cat {
    speak(): string { return "meow"; }
}
const pets: (Dog | Cat)[] = [new Dog(), new Cat()];
const first: Dog | Cat = pets[0] ?? new Cat();
// @expect WSL2002 @line 34
const speaker: Speaker = first;
console.log(rs, all, wide, speaker);
