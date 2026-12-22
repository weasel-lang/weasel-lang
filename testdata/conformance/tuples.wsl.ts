// Tuples (WSL-T-0045): a Go struct per structure, used by pointer. Literals,
// reads and writes by literal index, length, identity, and every place a
// tuple can be held in.
type Entry = [string, number];
type Span = readonly [from: number, to: number];

const e: Entry = ["a", 1];
console.log(e[0], e[1], e.length);

// An alias, an inline type and a labelled type are one type.
const inline: [string, number] = e;
const labelled: [key: string, value: number] = inline;
const ro: readonly [string, number] = labelled;
console.log(inline === e, labelled === e, ro === e, e === swap([1, "a"]));

// Writes are seen through every alias.
labelled[1] = 5;
e[0] = "b";
inline[1] += 2;
inline[1] *= 3;
inline[1]++;
--inline[1];
inline[1] **= 2;
e[0] += "c" + e[1];
console.log(e, ro[0], ro[1], (e[1] = 7), e[1]++, ++e[1], e);

// Arguments and return values.
function swap(t: [number, string]): Entry {
    return [t[1], t[0]];
}
const range = (from: number, to: number): Span => [from, to];
console.log(swap([1, "x"]), range(1, 2), range(3, 4)[1], range(5, 6).length);
function width([a, b]: Span = [0, 10], scale: number = 1): number {
    return (b - a) * scale;
}
console.log(width(), width([2, 3]), width(range(1, 5), 2), width(undefined, 3));
function opt(t?: Entry): string {
    return t === undefined ? "none" : t[0];
}
console.log(opt(), opt(["given", 0]));

// Arrays of tuples and the array methods.
const pairs: [string, number][] = [["x", 3], ["y", 1], ["z", 2]];
pairs.push(["w", 0], e);
pairs.sort((a, b) => a[1] - b[1]);
console.log(pairs);
console.log(pairs.map((p) => p[0]).join(""), pairs.map(([k, v]) => k + v));
console.log(pairs.filter(([, v]) => v > 1), pairs.indexOf(e), pairs.includes(["x", 3]));
console.log(pairs.find((p) => p[0] === "y"), pairs.find((p) => p[0] === "?"));
console.log(pairs.reduce((sum, [, v]) => sum + v, 0));
const totals = pairs.reduce((acc: [number, number], [, v]): [number, number] => [acc[0] + v, acc[1] + 1], [0, 0]);
console.log(totals, totals.length);
const zipped = [1, 2, 3].map((n): [number, string] => [n, "#" + n]);
console.log(zipped, zipped[0], zipped[9], zipped.slice(1), zipped.concat([[4, "#4"]]));
console.log(pairs.join(";"), zipped.sort().length);
const first = pairs[0];
if (first !== undefined) {
    first[1] = 99;
}
console.log(pairs[0], pairs.at(-1) === pairs[pairs.length - 1]);

// Elements of every kind.
interface Point {
    x: number;
    y: number;
}
class Counter {
    n: number = 0;
    last: [string, number] = ["none", -1];
    hit(who: string): [string, number] {
        this.n++;
        this.last = [who, this.n];
        return this.last;
    }
}
const mixed: [Point, number[], [boolean, string], (n: number) => number, Counter, string | number] = [
    { x: 1, y: 2 }, [3, 4], [true, "in"], (n) => n * 2, new Counter(), "s",
];
mixed[0].x = 10;
mixed[1].push(5);
mixed[2][1] += "ner";
mixed[5] = 6;
console.log(mixed[0], mixed[1], mixed[2], mixed[3](21), mixed[4].hit("me"), mixed[5], typeof mixed[5]);
console.log(mixed[4].last === mixed[4].hit("you"), mixed[4].last[0], mixed[4], mixed.length);
const holder: { pair: Entry; maybe?: Entry } = { pair: ["p", 1] };
holder.pair[1]++;
holder.maybe = holder.pair;
holder.maybe[0] = "q";
console.log(holder, holder.pair === holder.maybe);

// Elements, and tuples, that may be null or undefined.
let u: [number | undefined, string | null, number | null | undefined] = [undefined, null, undefined];
console.log(u, u[0] === undefined, u[1] === null, u[2] ?? "nullish");
u[0] = 1;
u[1] = "s";
u[2] = null;
console.log(u, u[0] + 1, u[1] + "!", u[2]);
const maybe = (n: number): Entry | null | undefined => (n > 1 ? null : n > 0 ? ["m", 1] : undefined);
console.log(maybe(0)?.length, maybe(1)?.length, maybe(2)?.length, maybe(1)?.[1], maybe(2)?.[1], maybe(2), maybe(1)?.[0] === "m");
let none: Entry | undefined;
let nul: Entry | null = null;
let both: Entry | null | undefined = undefined;
console.log(none, nul, both, none === undefined, nul === null);
function absent(a: Entry | undefined, b: Entry | null, c: Entry | null | undefined): void {
    console.log(a?.[0], b?.[1], c?.length, a ? a[0] : "-", !b, c && c[1], a === c, b === c, typeof a, typeof b, typeof c);
}
absent(undefined, null, undefined);
absent(e, e, e);
absent(e, null, null);
const pick = (n: number): Entry | undefined => (n > 0 ? ["n", n] : undefined);
console.log(pick(1)?.[0], pick(0)?.[0], pick(2)?.length, pick(1) ? "yes" : "no", (pick(0) ?? ["d", 0])[0]);
none = ["now", 1];
nul = none;
both = nul;
console.log(none, nul === both, typeof none);
console.log(typeof e, `${e[0]} ${e[1]} ${e.length}`);

// as const, and a readonly tuple of literal types.
const fixed = ["GET", 200] as const;
console.log(fixed, fixed[0], fixed[1] + 1, fixed.length);
type Method = "GET" | "PUT";
const route: [Method, string] = ["PUT", "/"];
switch (route[0]) {
    case "GET":
        console.log("get");
        break;
    case "PUT":
        console.log("put", route[1]);
}

// A tuple type that refers to itself.
type Chain = [number, Chain | null];
let chain: Chain | null = null;
for (let i = 0; i < 3; i++) {
    chain = [i, chain];
}
let sum = 0;
for (let c: Chain | null = chain; c !== null; c = c[1]) {
    sum += c[0];
}
console.log(sum, chain);

// Tuple and object literals in the header of a for loop.
for (let i = 0, fib: [number, number] = [0, 1]; i < 4; i++) {
    fib = [fib[1], fib[0] + fib[1]];
    console.log(i, fib);
}
let step: [number, string];
for (step = [1, "a"]; step[0] < 3; step = [step[0] + 1, step[1] + "b"]) {
    console.log(step);
}
for (let o = { n: 1 }; o.n < 3; o = { n: o.n + 1 }) {
    console.log(o);
}
