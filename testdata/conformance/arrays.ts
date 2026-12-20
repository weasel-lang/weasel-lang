// Arrays are shared references with JavaScript's length, push and indexing.
const xs = [1, 2, 3];
console.log(xs.length, xs[0], xs[2], xs[3], xs[-1], xs[0.5], xs[0 / 0]);
const n = xs.push(4, 5);
console.log(n, xs.length, xs.push(), xs.push(6));

// Index writes within the array, or exactly at its end (an append).
xs[0] = 10;
xs[xs.length] = 7;
xs[1.0] = 20;
console.log(xs.length, xs[0], xs[1], xs[6]);

// Arrays are passed by reference.
function add(arr: number[], v: number): void {
    arr.push(v);
}
const ys = xs;
add(ys, 8);
console.log(xs.length, ys.length, xs === ys, xs[7]);

// Array<T>, readonly T[], an empty literal typed by its context.
const names: Array<string> = ["a", "b"];
const ro: readonly number[] = xs;
const empty: string[] = [];
empty.push("first");
console.log(names.length, names[1], ro.length, ro[0], empty.length, empty[0]);

// Index reads are T | undefined until narrowed.
const v0 = xs[0];
if (v0 !== undefined) {
    console.log(v0 * 2);
}
let total = 0;
for (let i = 0; i < xs.length; i++) {
    const v = xs[i];
    if (v !== undefined) {
        total += v;
    }
}
console.log(total);

// Element compound assignment after the element is known to be a number.
const counts = [0, 0];
counts[0] = 5;
counts[0] += 2;
counts[1] = 1;
counts[1]++;
console.log(counts[0], counts[1]);

// Nested arrays and arrays of other element types.
const grid: number[][] = [[1, 2], [3]];
const row = grid[1];
if (row !== undefined) {
    row.push(4);
    console.log(row.length, row[1]);
}
const g0 = grid[0];
if (g0 !== undefined) {
    const v = g0[1];
    if (v !== undefined) {
        console.log(v * 10);
    }
}
console.log(grid[5] === undefined, grid.length);
const flags = [true, false];
console.log(flags[0], flags[1], flags[2]);
const opt: (number | undefined)[] = [1, undefined, 3];
console.log(opt.length, opt[0], opt[1], opt[5]);
opt[1] = 2;
opt.push(undefined);
console.log(opt[1], opt[3], opt.length);
const fns: ((x: number) => number)[] = [(x) => x + 1, (x) => x * 2];
const f1 = fns[1];
if (f1 !== undefined) {
    console.log(f1(21));
}

// An index computed with side effects is evaluated once, in order.
let at = 0;
const seq = [10, 20, 30];
const picked = seq[at++];
seq[at] = 99;
console.log(picked, at, seq[0], seq[1], seq[2]);
