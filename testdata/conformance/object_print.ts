// Printing objects with console.log and console.error, as Node.js's
// util.inspect lays them out: property order, quoting of names, nesting to
// depth 2, line breaking, and the format specifiers.

interface Point { x: number; y: number }
interface Options { verbose?: boolean; level?: number }
interface Labelled { label: string; at: Point; tags: string[] }

// Literals in and out of declaration order: each prints in its own order.
const p1: Point = { x: 1, y: 2 };
const p2: Point = { y: 3, x: 4 };
const flipped = { y: 5, x: 6 };
console.log(p1, p2, flipped);
console.log([p1, p2, flipped]);
console.error(p2);

// Nested objects and arrays of objects.
const lab: Labelled = { tags: ["a", "b"], at: { y: 1, x: 0 }, label: "origin" };
console.log(lab);
console.log([lab, lab]);
const points: Point[] = [];
for (let i = 0; i < 26; i++) points.push(i % 2 ? { x: i, y: -i } : { y: i * 1.5, x: i });
console.log(points);
const few: Point[] = [{ x: 1, y: 1 }, { x: 22, y: 22 }, { x: 333, y: 333 }, { x: 4, y: 4 }, { x: 5, y: 5 }, { x: 6, y: 6 }, { x: 7, y: 7 }];
console.log(few);
const big: { k: number }[] = [];
for (let i = 0; i < 105; i++) big.push({ k: i });
console.log(big);
console.log({ big });

// Depth: [Object] and [Array] beyond two levels.
const deep = { l1: { l2: { l3: { l4: { l5: 1 } } } }, arr: [[[[1]]]], mix: [{ a: [{ b: [1] }] }] };
console.log(deep);
console.log([deep]);
console.log([[[deep]]]);
const empty: Options = {};
console.log({ e: { e: { e: { e: empty } } } });

// Values: strings that need other quotes or escapes, numbers, booleans,
// null and undefined, and a missing optional property, which is not printed.
interface Values {
    s: string;
    n: number;
    b: boolean;
    u: number | undefined;
    z: string | null;
    opt?: number;
    optNull?: string | null;
    list: (number | null | undefined)[];
}
const vals: Values = { s: "it's", n: -0, b: false, u: undefined, z: null, list: [1, null, undefined, NaN, -Infinity] };
console.log(vals);
const vals2: Values = { opt: 7, optNull: null, list: [], z: "z", u: 1, b: true, n: NaN, s: "say \"hi\"" };
console.log(vals2);
console.log({ q1: "a'b\"c", q2: "a'b\"c`d", q3: "a'b\"c`d${e}", nl: "line\nnext", tab: "\t", bs: "\\", e: "" });
console.log({ big: 1e21, small: 1e-7, neg: -1.5, int: 123456789012345680000 });

// Property names that util.inspect quotes.
const names = { $dollar: 1, café: 2, _under: 3, a1: 4, ñ: 5, Upper: 6, x$: 7 };
console.log(names);

// An object of optional properties only, with none present.
const none: Options = {};
const some: Options = { level: 2 };
console.log(none, [none], { none }, some);

// Line breaking: an object breaks when it does not fit in 80 columns, or
// holds objects nested more than two deep.
const wide = { alpha: "aaaaaaaaaaaaaaaaaaaa", beta: "bbbbbbbbbbbbbbbbbbbb", gamma: "ccccccccccccccc", d: 1 };
const wider = { alpha: "aaaaaaaaaaaaaaaaaaaa", beta: "bbbbbbbbbbbbbbbbbbbb", gamma: "cccccccccccccccccc", d: 1 };
console.log(wide);
console.log(wider);
console.log({ inner: wide });
console.log({ text: "x".repeat(100) });
console.log({ lines: "one\ntwo\nthree\nfour\nfive\nsix\nseven\neight\nnine\nten\n" });
console.log({ a: { b: { c: 1 } }, d: 2 });
console.log({ a: { b: { c: empty } } });
const noNumbers: number[] = [];
console.log({ a: { b: { c: noNumbers } } });

// Several arguments, and the format specifiers.
console.log("point:", p1, "label:", lab.label);
console.log(p1, "%s");
console.log("%s", lab);
console.log("%s", [p1]);
console.log("%j", lab);
console.log("%j", vals);
console.log("%j", vals2);
console.log("%o", lab);
console.log("%o", deep);
console.log("%O", deep);
console.log("%d %i %f", p1, p1, p1);
console.log("%c%s|", "color: red", p1);
console.log("%s and %j", p1, p2, "rest", p2);
