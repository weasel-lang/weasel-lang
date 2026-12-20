// WSL2002 (WSL-A-0003 rule 5): a data shape is a Go struct of its own
// properties, so a value of one shape cannot be used where a shape with
// other properties is expected, although TypeScript allows it; neither can
// a value that is not an object. Shapes with the same properties are one
// struct, whatever their names, and move freely (the lines before the
// last block), except recursive shapes (the last block).
// @expect WSL2002 @line 25
// @expect WSL2002 @line 29
// @expect WSL2002 @line 31
// @expect WSL2002 @line 33
// @expect WSL2002 @line 35
// @expect WSL2002 @line 38
// @expect WSL2002 @line 39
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
// @expect WSL2002 @line 50
// @expect WSL2002 @line 51
interface Chain1 { v: number; next: Chain1 | null }
interface Chain2 { v: number; next: Chain2 | null }
const ch1: Chain1 = { v: 1, next: null };
const ch2: Chain2 = ch1;
const chs: Chain2[] = [ch1];
const ch3: Chain1 = { v: 2, next: ch1 };
console.log(ch2, chs, ch3);
