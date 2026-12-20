// reduce without an initial value throws JavaScript's TypeError on an empty
// array, here uncaught, after the reductions of non-empty arrays.

function total(xs: number[]): number {
    return xs.reduce((sum, x) => sum + x);
}
const batches: number[][] = [[1, 2, 3], [4], []];
for (const b of batches) {
    console.log(b.length, "->", total(b));
}
console.log("not reached");
