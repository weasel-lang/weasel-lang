// Closures and higher-order functions: map and reduce with callbacks, and a
// closure made per round.
// sizes: small=10000 large=1000000
const N = 1000000;

function map(xs: number[], f: (x: number) => number): number[] {
    const out: number[] = [];
    for (const x of xs) {
        out.push(f(x));
    }
    return out;
}

function reduce(xs: number[], f: (acc: number, x: number) => number, init: number): number {
    let acc = init;
    for (const x of xs) {
        acc = f(acc, x);
    }
    return acc;
}

function makeAdder(k: number): (x: number) => number {
    return (x) => x + k;
}

const xs: number[] = [];
for (let i = 0; i < N; i++) {
    xs.push(i % 1000);
}
let total = 0;
for (let round = 0; round < 10; round++) {
    const ys = map(xs, makeAdder(round));
    total += reduce(ys, (acc, x) => acc + x, 0);
}
console.log(total);
