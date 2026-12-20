// Array destructuring (WSL-T-0033): elements are T | undefined under
// noUncheckedIndexedAccess, with defaults, holes, rest elements and nesting;
// an array literal destructured directly is assigned element by element.
const xs: number[] = [10, 20, 30, 40];
const [first, , third = 99, ...more] = xs;
console.log(first, third, more, more === xs);
const [a, b, c, d, e = 5, f] = xs;
console.log(a, b, c, d, e, f);
const seven: number[] = [7];
const [only, ...none] = seven;
console.log(only, none, none.length);
const empty: string[] = [];
const [s0 = "default", s1] = empty;
console.log(s0, s1);
const [, , , , , ...pastEnd] = xs;
console.log(pastEnd);

// Elements that may be null keep null; only undefined takes the default.
const maybe: (number | null)[] = [null, 2];
const [m0 = 1, m1 = 1, m2 = 1] = maybe;
console.log(m0, m1, m2);

// Nested arrays and objects.
const grid: number[][] = [[1, 2], [3], []];
const noRow: number[] = [];
const [[g00, g01 = -1] = noRow, [g10, g11 = -1] = noRow] = grid;
console.log(g00, g01, g10, g11);
for (const [p, q = 0] of grid) {
    console.log(p, q);
}
interface Named {
    title: string;
    scores: number[];
}
const fallback: Named = { title: "none", scores: [] };
const people: Named[] = [{ title: "ada", scores: [9, 8] }, { title: "bob", scores: [] }];
const [{ title: firstTitle, scores: [best = 0] } = fallback] = people;
console.log(firstTitle, best);
const [, , { title: thirdTitle } = fallback] = people;
console.log(thirdTitle);

// Strings and arrays of objects.
const words: string[] = "the quick brown fox".split(" ");
const [w0, w1, ...restWords] = words;
console.log(w0, w1, restWords.join("+"));

// Parameters and arrow functions.
function head([h = 0, ...t]: number[]): string {
    return h + ":" + t.length;
}
console.log(head(xs), head([]), grid.map(([x = 0]) => x * 2));

// Literals: [a, b] = [b, a] swaps, and declarations of mixed types.
let left = 1;
let right = 2;
[left, right] = [right, left];
console.log(left, right);
const [label, count, flag] = ["n", 3, true];
console.log(label, count, flag);
let fa = 0;
let fb = 1;
const fibs: number[] = [];
for ([fa, fb] = [0, 1]; fa < 50; [fa, fb] = [fb, fa + fb]) {
    fibs.push(fa);
}
console.log(fibs);

// Assignments to elements and properties, with holes and rest.
const out: (number | undefined)[] = [0, 0, 0];
const obj: { v: number | undefined; rest: number[] } = { v: 0, rest: [] };
[out[2], , obj.v, ...obj.rest] = xs;
console.log(out, obj);
let u0: number | undefined = 0;
let u1: number | undefined = 0;
const noNumbers: number[] = [];
[u0, u1 = 5] = noNumbers;
console.log(u0, u1);
