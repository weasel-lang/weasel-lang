const xs: number[] = [1, 2, 3];
let total = 0;
for (const x of xs) {
    total += x;
}
const first = xs[0];
if (first !== undefined) {
    total += first;
}
console.log(`total: ${total}`);
