// for…of over arrays.
const xs = [1, 2, 3];
for (const x of xs) console.log("x", x);
for (let x of xs) {
    x *= 10;
    console.log("let", x);
}
console.log(xs[0]);

// The loop reads the length at every step: elements pushed during the loop
// are visited.
const grow = [1];
for (const g of grow) {
    if (grow.length < 5) grow.push(g * 2);
    console.log("g", g);
}
console.log(grow.length);

for (const w of ["a", "b"]) console.log(w);
const none: number[] = [];
for (const e of none) console.log("never", e);

// A loop variable that is not used.
let count = 0;
for (const _ of xs) count++;
console.log(count);

// Nested loops, break and continue.
for (const row of [[1, 2], [3]]) {
    for (const v of row) console.log("v", v);
}
for (const x of xs) {
    if (x === 2) continue;
    if (x === 3) break;
    console.log("loop", x);
}

// The array expression is evaluated once.
let evaluated = 0;
function source(): number[] {
    evaluated++;
    return [7, 8];
}
for (const s of source()) console.log("s", s);
console.log(evaluated);

// Elements of type T | undefined, and arrays of arrays.
const opts: (string | undefined)[] = ["a", undefined];
for (const o of opts) console.log(o, o === undefined);
let sum = 0;
for (const row of [[1, 2], [3, 4]]) {
    for (const v of row) {
        sum += v;
    }
}
console.log(sum);
