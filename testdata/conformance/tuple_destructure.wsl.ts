// Destructuring tuples (WSL-T-0045): declarations, assignments, parameters
// and for…of, with holes, defaults, nesting and rest elements.
type Entry = [string, number];
function make(k: string, v: number): Entry {
    console.log("make", k);
    return [k, v];
}
const [k, v] = make("a", 1);
const [, second] = make("b", 2);
const [first] = make("c", 3);
const [,] = make("d", 4);
console.log(k, v, second, first);

const entries: Entry[] = [["x", 1], ["y", 2]];
for (const [key, value] of entries) {
    console.log(key, value);
}
for (let [key, value] of entries) {
    value *= 2;
    key += "!";
    console.log(key, value);
}
for (const [, value] of entries) {
    console.log(value);
}
console.log(entries);

// Defaults, where an element may be undefined.
const opt: [number | undefined, string | undefined, number | null | undefined] = [undefined, "s", null];
const [a = 1, b = "d", c = 3] = opt;
console.log(a, b, c);

// Nested patterns, and patterns of arrays and objects.
const nested: [Entry, { p: Entry; q: number }, number[]] = [["n", 1], { p: ["o", 2], q: 3 }, [4, 5]];
const [[n0, n1], { p: [p0], q }, [r0, r1, r2 = 6]] = nested;
console.log(n0, n1, p0, q, r0, r1, r2);
const { p: [, last] } = nested[1];
console.log(last);

// Rest elements: a new tuple of the remaining elements.
const triple: [number, string, boolean] = [1, "two", true];
const [one, ...others] = triple;
others[0] = "changed";
console.log(one, others, others.length, triple);
const [...copy] = triple;
console.log(copy, (copy === triple) === false);
let tail: (number | string)[] = [];
let head = 0;
const four: [number, number, string, number] = [1, 2, "3", 4];
[head, ...tail] = four;
tail.push(5);
console.log(head, tail);

// Assignments: to variables, elements and properties, read as they are
// reached.
let x = 1;
let y = 2;
[x, y] = [y, x];
console.log(x, y);
const pair: [number, number] = [1, 2];
[x, y] = pair;
[y, x] = pair;
console.log(x, y);
[pair[0], pair[1]] = [pair[1], pair[0]];
console.log(pair);
[pair[1], pair[0]] = pair;
console.log(pair);
const o = { a: 0, b: "" };
let key = "";
const xs: number[] = [0, 0];
[o.b, xs[1]] = make("prop", 9);
[key, o.a] = make("var", 8);
[, o.a] = make("hole", 7);
console.log(o, xs, key);
let t: Entry = ["t", 0];
let num = 0;
[key, num] = t = ["u", 1];
console.log(t, key, num);
let w: number | undefined;
const uy: [number | undefined, number] = [undefined, 6];
[w = 5, y] = uy;
console.log(w, y);

// Parameters and callbacks.
function show([label, n]: Entry, [lo, hi = 9]: [number, number | undefined] = [0, undefined]): string {
    return label + n + lo + hi;
}
console.log(show(["s", 1]), show(["s", 1], [2, 3]));
console.log(entries.map(([s, n]) => s + n), entries.some(([s]) => s === "y"));
const add = ([m, n]: [number, number]): number => m + n;
console.log(add([1, 2]), add(pair));

// A tuple as the default of a pattern, and an array literal as that of an
// array.
const maybe: { t?: Entry; ns?: number[] } = {};
const { t: [d0, d1] = ["def", 1], ns: [m0 = -1, m1] = [7] } = maybe;
console.log(d0, d1, m0, m1);

// Literals inside a destructured literal.
const [[i0, i1], i2] = [[1, "in"], [2]];
console.log(i0, i1, i2);
const [g, h] = x > 0 ? [1, "g"] : [2, "h"];
console.log(g, h);

// A rest element of a destructured literal, in a declaration (a tuple) and in
// an assignment (a tuple or an array, as its target has it).
const [lr0, ...lr1] = [1, 2];
console.log(lr0, lr1, lr1.length);
const [, ...lr2] = ["a", lr0 + 2, true];
lr2[0] += 1;
console.log(lr2);
let lr3 = 0;
let lr4: [number, string] = [0, ""];
[lr3, ...lr4] = [lr4[0] + 7, lr3 + 8, lr4[1] + "s"];
console.log(lr3, lr4);
let lr5: number[] = [];
[lr3, ...lr5] = [lr5.length + 1, lr3, x];
console.log(lr3, lr5);
