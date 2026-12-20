// Data shapes: interfaces, type aliases and object type literals with only
// properties, object literals, property reads and writes, and identity.

interface Point {
    x: number;
    y: number;
}
type Vec = { readonly x: number; y: number };

// One struct per structure: an interface, a type alias and an inline type
// with the same properties are one shape, and values move between them.
const p: Point = { x: 1, y: 2 };
const v: Vec = p;
const q: { y: number; x: number } = v;
console.log(p.x, p.y, v.x, v.y, q.x, q.y);
console.log(p === v, v === q, q === p);

// Shorthand properties, and literals without a declared type.
const x = 10;
const y = 20;
const s = { x, y };
const named: Point = s;
console.log(s.x, s.y, named === s);
const label = "origin";
const tagged = { label, at: { x: 0, y: 0 } };
console.log(tagged.label, tagged.at.x, tagged.at.y);

// Writes, compound assignments, ++ and --.
p.x = 5;
p.y += 3;
p.x *= 2;
p.y -= 1;
p.x /= 4;
p.y **= 2;
p.x %= 2;
p.y |= 1;
console.log(p.x, p.y, v.x, q.y);
p.x++;
++p.y;
p.x--;
--p.y;
console.log(p.x, p.y);
const old = p.x++;
const neu = ++p.y;
console.log(old, neu, p.x, p.y);
console.log((p.x = 7), (p.y += 1), p.x, p.y);

// Strings and booleans in properties.
interface User {
    name: string;
    admin: boolean;
    readonly id: number;
}
const u: User = { id: 1, name: "ada", admin: false };
u.name += " lovelace";
u.admin = !u.admin;
console.log(u.id, u.name, u.admin);
if (u.admin && u.name !== "") {
    console.log("admin", u.name);
}

// Aliasing: two variables, one object.
const a: Point = { x: 1, y: 1 };
const b = a;
b.x = 100;
console.log(a.x, b.x, a === b);
let c: Point = { x: 1, y: 1 };
console.log(a === c, a !== c);
c = a;
console.log(a === c, a !== c);

// Equal properties do not make equal objects.
const d1: Point = { x: 3, y: 4 };
const d2: Point = { x: 3, y: 4 };
console.log(d1 === d2, d1 !== d2, d1.x === d2.x && d1.y === d2.y);

// A property named like a Go keyword or a library member.
const odd = { type: "t", func: 1, length: 2, map: true, _: 3, x_: 4 };
odd.length++;
console.log(odd.type, odd.func, odd.length, odd.map, odd._, odd.x_);

// A literal read directly, and a property of a const object.
console.log({ x: 1, y: 2 }.y);
const box = { n: 0 };
for (let i = 0; i < 5; i++) {
    box.n += i;
}
console.log(box.n);
