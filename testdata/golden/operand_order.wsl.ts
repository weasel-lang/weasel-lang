// Operands read before a library call (WSL-T-0052): kept in an identity call
// (rt.Num, rt.Val) before one that runs a callback, which may assign them,
// and read in place before one that runs no code of the program.
interface Totals { sum: number; label: string }

const xs = [1, 2, 3];
const fs: (() => void)[] = [];
const m = new Map<string, number>([["a", 1]]);
const totals: Totals = { sum: 0, label: "t" };
let n = 0;
const add = (v: number): number => {
    n += v;
    totals.sum += v;
    return n;
};

// push, get, set, unshift, indexOf, slice, pop, join, Math.max and String.
console.log(n + xs.push(n), totals.sum + xs.push(4, 5));
console.log(n + (m.get("a") ?? 0), totals.sum + m.set("b", 2).size, [n, xs.unshift(0)]);
console.log(n + xs.indexOf(2), totals.sum - xs.slice(1).length, n + (xs.pop() ?? 0));
console.log(totals.label + xs.join("-"), n + Math.max(1, ...xs), totals.label + String(xs.length));
console.log(n + fs.push(() => { n = 0; }));
totals.sum += xs.push(6);

// map, filter, sort, reduce and Array.from with a callback.
console.log(n + xs.map(add).length, totals.sum + xs.filter((v) => add(v) > 3).length);
console.log([n, xs.sort((a, b) => add(0) + a - b).length], totals.label + Array.from(m, ([, v]) => add(v)).join());
totals.sum += xs.reduce((a, v) => a + add(v), 0);

// Conversions (WSL-T-0054): a variable converted to a mixed union (any(n)) or
// a union of object types (Shape(c)) is kept; the result of a call is not.
type Shape = { kind: "circle"; r: number } | { kind: "square"; side: number };
let c: { kind: "circle"; r: number } = { kind: "circle", r: 1 };
const grow = (): Shape => { c = { kind: "circle", r: c.r + 1 }; return c; };
const mixed: (number | string)[] = [n, n * 2, add(1), n | 0, String(n), 1, add(2), n];
const shapes: Shape[] = [c, grow(), c];
console.log(mixed, shapes.length);
