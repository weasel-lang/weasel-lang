// An array of a subclass's objects where an array of its base's is
// expected (WSL-T-0035): JavaScript shares the array, which in Go holds
// the objects as the subclass, so it cannot also be an array of the base.

class Animal {
    name = "a";
}
class Dog extends Animal {
    barks = true;
}

const dogs: Dog[] = [new Dog()];
// @expect WSL2002 @line 14
const animals: Animal[] = dogs;
function count(xs: Animal[]): number {
    return xs.length;
}
// @expect WSL2002 @line 19
console.log(count(dogs), animals.length);
