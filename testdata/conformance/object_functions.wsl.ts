// Shapes passed to and returned from functions, captured by closures, and
// properties of function types.

interface Counter {
    name: string;
    count: number;
}

function makeCounter(name: string): Counter {
    return { name, count: 0 };
}

function increment(c: Counter, by: number): Counter {
    c.count += by;
    return c;
}

const c1 = makeCounter("one");
const c2 = increment(c1, 2);
console.log(c1.count, c2.count, c1 === c2);
increment(increment(c1, 1), 1);
console.log(c1.name, c1.count);

// A closure capturing an object sees and makes its changes.
function counterFor(c: Counter): () => number {
    return () => {
        c.count++;
        return c.count;
    };
}
const next = counterFor(c1);
console.log(next(), next(), c1.count);
c1.count = 100;
console.log(next());

// A closure replacing the captured variable's object.
let current: Counter = makeCounter("a");
const swap = (name: string): void => {
    current = makeCounter(name);
};
const before = current;
swap("b");
console.log(before.name, current.name, before === current);

// Arrow functions returning object literals.
const pair = (a: number, b: number): { first: number; second: number } => ({ second: b, first: a });
const p = pair(1, 2);
console.log(p.first, p.second);
const mk = (n: number) => ({ n, twice: n * 2 });
console.log(mk(4).twice, mk(5).n);

// Properties of function types: called as functions.
type Op = { symbol: string; apply: (a: number, b: number) => number; describe?: (x: number) => string };
const ops: Op[] = [
    { symbol: "+", apply: (a, b) => a + b },
    { symbol: "*", apply: (a, b) => a * b, describe: (x) => "product " + x },
];
for (const op of ops) {
    const r = op.apply(6, 7);
    console.log(op.symbol, r, op.describe !== undefined ? op.describe(r) : "-");
    if (op.describe) {
        console.log(op.describe(1));
    }
}
const add = ops[0];
if (add !== undefined) {
    add.apply = (a, b) => a - b;
    console.log(add.apply(10, 3));
}

// Callbacks that take and return shapes.
function mapAll(cs: Counter[], f: (c: Counter) => Counter): Counter[] {
    const out: Counter[] = [];
    for (const c of cs) {
        out.push(f(c));
    }
    return out;
}
const list = [makeCounter("x"), makeCounter("y")];
const copies = mapAll(list, (c) => ({ name: c.name + "'", count: c.count + 1 }));
const same = mapAll(list, (c) => c);
console.log(copies.map((c) => c.name + c.count).join(" "), same[0] === list[0], copies[0] === list[0]);

// Optional shape parameters and shape results that may be undefined.
function find(cs: Counter[], name: string, fallback?: Counter): Counter | undefined {
    for (const c of cs) {
        if (c.name === name) return c;
    }
    return fallback;
}
const fx = find(list, "x");
const fz = find(list, "z");
const fd = find(list, "z", c1);
console.log(fx !== undefined ? fx.name : "none", fz === undefined, fd === c1);
