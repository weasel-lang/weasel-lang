// WSL2002 (WSL-A-0003 rule 5): a data shape is a Go struct of its own
// properties, so a value of one shape cannot be used where a shape with
// other properties is expected, although TypeScript allows it; neither can
// a value that is not an object. Shapes with the same properties are one
// struct, whatever their names, and move freely, except recursive shapes.
// Spread and rest elements follow the same rule.
// @expect WSL2002 @line 27
// @expect WSL2002 @line 31
// @expect WSL2002 @line 33
// @expect WSL2002 @line 35
// @expect WSL2002 @line 37
// @expect WSL2002 @line 40
// @expect WSL2002 @line 41
// @expect WSL2002 @line 59
// @expect WSL2002 @line 63
interface Named {
    name: string;
}
interface User {
    name: string;
    age: number;
}
type Person = { readonly age: number; name: string };
const u: User = { name: "ada", age: 36 };
// Excess properties, which tsc accepts through a variable.
const literal = { name: "bob", age: 7, admin: true };
const admin: User = literal;
function greet(n: Named): string {
    return n.name;
}
console.log(greet(u));
let n: Named = { name: "x" };
n = u;
const users: User[] = [u];
const named: Named[] = users;
function asNamed(x: User): Named {
    return x;
}
const cond = n.name === "x";
const either: Named = cond ? n : u;
const sized: { length: number } = "abc";
const person: Person = u;
const back: { name: string; age: number } = person;
console.log(admin.name, named.length, asNamed(u).name, either.name, sized.length, back === u);

// Recursive shapes are structs of their own, even with the same properties.
// @expect WSL2002 @line 52
// @expect WSL2002 @line 53
interface Chain1 { v: number; next: Chain1 | null }
interface Chain2 { v: number; next: Chain2 | null }
const ch1: Chain1 = { v: 1, next: null };
const ch2: Chain2 = ch1;
const chs: Chain2[] = [ch1];
const ch3: Chain1 = { v: 2, next: ch1 };
console.log(ch2, chs, ch3);

// Spreading an object with more properties than the expected type has, and
// an object rest element whose type lacks some of the remaining ones.
const spreadWide: Named = { ...u };
let rest: { name: string } = { name: "" };
let age = 0;
const triple = { name: "c", age: 3, admin: false };
({ age, ...rest } = triple);
