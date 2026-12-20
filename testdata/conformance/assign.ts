// let and const, assignment, compound assignment, ++ and --.
let a = 1;
a = 2;
a += 3;
a -= 1;
a *= 4;
a /= 2;
a %= 5;
a **= 3;
console.log(a);

let b = 10, c = 20;
const d = b + c;
let e: number;
e = 5;
let unused = 0;
unused = 1;
console.log(b, c, d, e);

let i = 0;
i++;
++i;
i--;
--i;
i++;
console.log(i);

// ++ and -- as values: postfix yields the old value, prefix the new one.
console.log(i++, i, ++i, i, i--, i, --i, i);

// Assignments as values.
let x = 0;
let y = 0;
x = y = 7;
console.log(x, y);
let z = 1;
console.log((z += 2), z, (z *= 3), z, (z = 0), z, (z -= 1), (z /= 4), (z %= 1), (z **= 2));

// An assignment in a loop condition.
let n = 3;
let steps = 0;
while ((n -= 1) > 0) {
    steps++;
}
console.log(n, steps);

// JavaScript evaluates operands left to right: a variable is read before a
// call to its right changes it.
let total = 1;
function bumpTotal(): number {
    total = 100;
    return 1;
}
console.log(total + bumpTotal(), total);
let k = 5;
console.log(k + (k = 10), k, k + k++, k, k++ + k, k);
let acc = 1;
function grow(): number {
    acc = 50;
    return 1;
}
acc += grow();
console.log(acc);

// Strings.
let s = "a";
s += "b";
s += 1;
s += true;
s = s + "!";
console.log(s);

// A variable of type T | undefined.
let maybe: number | undefined;
console.log(maybe);
maybe = 4;
maybe += 1;
maybe++;
console.log(maybe);
maybe = undefined;
console.log(maybe);
let label: string | undefined = "x";
label += "y";
console.log(label);
