// Arrow functions and closures.
function makeCounter(): () => number {
    let count = 0;
    return () => {
        count++;
        return count;
    };
}
const c1 = makeCounter();
const c2 = makeCounter();
console.log(c1(), c1(), c2(), c1());

// Closures capture variables by reference.
let shared = 1;
const read = () => shared;
shared = 2;
console.log(read());
const setShared = (v: number) => {
    shared = v;
};
setShared(5);
console.log(shared, read());

// Each iteration of a for loop has its own let binding; the increment
// applies to the next iteration's copy.
const fs: (() => number)[] = [];
for (let i = 0; i < 3; i++) {
    fs.push(() => i);
}
for (const f of fs) console.log("for", f());
const gs: (() => number)[] = [];
for (let i = 0; i < 6; i++) {
    gs.push(() => i);
    i++;
}
for (const g of gs) console.log("modified", g());
const hs: (() => string)[] = [];
for (const s of ["a", "b"]) hs.push(() => s);
for (const h of hs) console.log("of", h());
const ks: (() => number)[] = [];
let j = 0;
while (j < 3) {
    const captured = j * 10;
    ks.push(() => captured);
    j++;
}
for (const k of ks) console.log("body", k());

// A closure that assigns a variable captured by several closures.
const incs: (() => void)[] = [];
let total = 0;
for (let i = 1; i <= 3; i++) incs.push(() => {
    total += i;
});
for (const inc of incs) inc();
console.log(total);

// Recursion through a const arrow function, which refers to itself.
const fact = (n: number): number => {
    if (n <= 1) return 1;
    return n * fact(n - 1);
};
console.log(fact(10));

// Immediately invoked, returned and passed closures.
console.log(((a: number, b: number) => a * b)(6, 7));
function adder(n: number): (x: number) => number {
    return (x) => x + n;
}
const add5 = adder(5);
console.log(add5(1), adder(10)(1));
function twice(f: (x: number) => number): (x: number) => number {
    return (x) => f(f(x));
}
console.log(twice(add5)(0), twice(twice((x) => x * 2))(1));
const each = (xs: number[], f: (x: number) => void) => {
    for (const x of xs) f(x);
};
each([1, 2], (x) => console.log("each", x));

// An arrow function declared before a variable it uses.
const later = () => afterwards + 1;
let afterwards = 41;
console.log(later());

// Shadowing inside closures.
const v = "outer";
const shadowing = (v: string) => {
    const inner = () => v;
    return inner();
};
console.log(shadowing("param"), v);

// An arrow function where a function type with more parameters, or without
// a result, is expected.
function forEachIndexed(xs: string[], f: (x: string, i: number) => void): void {
    let i = 0;
    for (const x of xs) f(x, i++);
}
let joined = "";
forEachIndexed(["a", "b"], (x) => joined += x);
forEachIndexed(["c", "d"], (x, i) => {
    joined += x + i;
});
console.log(joined);
