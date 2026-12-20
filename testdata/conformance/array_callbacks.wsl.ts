// Callbacks of the Array methods: JavaScript passes (value, index, array).

const xs = [3, 1, 4, 1, 5];
const empty: number[] = [];

// Callbacks that declare one, two or three parameters.
xs.forEach((x) => console.log("one", x));
xs.forEach((x, i) => console.log("two", x, i));
xs.forEach((x, i, a) => console.log("three", x, i, a.length, a === xs));
empty.forEach((x) => console.log("never", x));
console.log(xs.map((x) => x * x), xs.map((x, i) => x + i), xs.map((x, i, a) => a[i] === x));
console.log(empty.map((x) => x + 1), xs.map(() => "c"));

// Functions declared elsewhere, and function values, as callbacks.
function square(x: number): number {
    return x * x;
}
function isOdd(x: number): boolean {
    return x % 2 === 1;
}
function withIndex(x: number, i: number): string {
    return `${i}=${x}`;
}
// JavaScript passes the index to a second parameter, even an optional one.
function scale(x: number, by?: number): number {
    return x * (by ?? 10);
}
function withDefault(x: number, by: number = 100): number {
    return x + by;
}
const negate = (x: number): number => -x;
let pick: (x: number) => boolean = (x) => x > 2;
console.log(xs.map(square), xs.filter(isOdd), xs.map(withIndex), xs.map(scale), xs.map(withDefault));
console.log(xs.map(negate), xs.filter(pick), xs.some(pick), xs.every(pick));
pick = (x) => x < 2;
console.log(xs.filter(pick));
function count(x: number, i: number, a: number[]): void {
    console.log("count", x, i, a.length);
}
xs.forEach(count);
const results: number[] = [];
xs.forEach((x) => results.push(x * 2)); // push's result is dropped
console.log(results);

// filter, some, every.
console.log(xs.filter((x) => x > 2), xs.filter((x, i) => i % 2 === 0), empty.filter((x) => true));
console.log(xs.some((x) => x > 4), xs.some((x) => x > 5), empty.some((x) => true));
console.log(xs.every((x) => x > 0), xs.every((x) => x > 1), empty.every((x) => false));
// some and every stop at the first decisive element.
xs.some((x, i) => {
    console.log("some visits", i);
    return x === 4;
});
xs.every((x, i) => {
    console.log("every visits", i);
    return x !== 1;
});

// Predicates are tested for truthiness, as JavaScript does.
const words = ["a", "", "b", ""];
console.log(words.filter((w) => w), xs.filter((x) => x % 2), xs.find((x) => x - 3), xs.some((x) => x - x));
const maybe: (number | undefined)[] = [0, undefined, 2, 0 / 0];
console.log(maybe.filter((m) => m), maybe.findIndex((m) => m));

// A type predicate narrows the element type.
const nums: number[] = maybe.filter((m) => m !== undefined);
console.log(nums, nums.length);
const nulls: (string | null)[] = ["x", null, "y"];
const present: string[] = nulls.filter((s) => s !== null);
console.log(present);

// find and findLast return the element or undefined; findIndex and
// findLastIndex the index or -1.
console.log(xs.find((x) => x > 3), xs.find((x) => x > 9), xs.findLast((x) => x === 1), xs.findLast((x) => x > 9));
console.log(xs.findIndex((x) => x === 1), xs.findLastIndex((x) => x === 1), xs.findIndex((x) => x > 9), xs.findLastIndex((x) => x > 9));
console.log(empty.find((x) => true), empty.findLast((x) => true), empty.findIndex((x) => true), empty.findLastIndex((x) => true));
xs.findLast((x, i) => {
    console.log("findLast visits", i, x);
    return false;
});
const found = xs.find((x) => x > 3);
if (found !== undefined) {
    console.log(found * 2);
}
console.log((xs.find((x) => x > 100) ?? -1) + 1);
// Elements that may be undefined: found undefined and not found look alike.
console.log(maybe.find((m) => m === undefined), maybe.find((m) => m === 2), maybe.findIndex((m) => m === undefined));
const grid: number[][] = [[1, 2], [3], []];
const row = grid.find((r) => r.length === 1);
console.log(row, grid.find((r) => r.length > 5), grid.findLast((r) => r.length > 0));
if (row !== undefined) {
    row.push(4);
}
console.log(grid);
const nullable: (number | null)[] = [1, null, 3];
console.log(nullable.find((n) => n === null), nullable.find((n) => n === 7), nullable.find((n) => n !== null && n > 1));

// reduce with an initial value.
console.log(xs.reduce((sum, x) => sum + x, 0), empty.reduce((sum, x) => sum + x, 42));
console.log(xs.reduce((acc, x, i) => `${acc}[${i}]${x}`, ">"));
console.log(xs.reduce((acc, x, i, a) => acc + (a.length - i) * x, 0));
console.log(xs.reduce((best, x) => (x > best ? x : best), -1 / 0));
const firstLong = ["ab", "abcd", "abc"].reduce((acc: string | undefined, w) => (acc === undefined && w !== "ab" ? w : acc), undefined);
console.log(firstLong);
const flat: number[] = [];
console.log(grid.reduce((acc, r) => acc.concat(r), flat));
console.log(xs.reduce((acc, x) => { acc.push(x * 3); return acc; }, empty));

// reduce without an initial value starts from the first element (an empty
// array throws, see reduce_empty.wsl.ts); the length is read once.
console.log(xs.reduce((sum, x) => sum + x), [7].reduce((a, x) => a * x), ["a", "b", "c"].reduce((acc, w, i) => `${acc}${i}${w}`));
console.log(xs.reduce((best, x) => (x > best ? x : best)), [[1], [2, 3]].reduce((acc, r) => acc.concat(r)));
const shrinking = [1, 2, 3, 4];
console.log(shrinking.reduce((acc, x, i, a) => {
    if (i === 1) {
        a.pop();
    }
    a.push(0);
    return acc + x;
}), shrinking);

// Method chains.
console.log(xs.filter((x) => x > 1).map((x) => x * 10).join("-"));
console.log(xs.map((x, i) => x * i).filter((x) => x > 0).reduce((a, x) => a + x, 0));
console.log(["b", "c", "a"].map((s) => s + s).sort().reverse().join());
console.log(xs.slice().sort((a, b) => a - b).map((x) => `<${x}>`).join(""), xs);

// Mutating the array during the iteration: the length is read once at the
// start, so pushed elements are not visited, and removed ones are skipped.
const m1 = [1, 2, 3];
m1.forEach((x, i, a) => {
    a.push(x * 10);
    console.log("push in forEach", i, x, a.length);
});
console.log(m1);
const m2 = [1, 2, 3, 4];
m2.forEach((x, i, a) => {
    console.log("pop in forEach", i, x);
    if (i === 0) {
        a.pop();
    }
});
const m3 = [1, 2, 3, 4];
m3.forEach((x, i, a) => {
    console.log("pop and push in forEach", i, x);
    if (i === 0) {
        a.pop();
        a.pop();
        a.push(9);
    }
});
const m4 = [1, 2, 3];
console.log(m4.map((x, i, a) => {
    a.push(x);
    return x * a.length;
}), m4);
const m5 = [1, 2, 3, 4];
console.log(m5.filter((x, i, a) => {
    if (i === 1) {
        a.pop();
    }
    return true;
}), m5);
const m6 = [5, 6, 7];
console.log(m6.some((x, i, a) => {
    a.shift();
    console.log("shift in some", i, x);
    return false;
}), m6);
const m7 = [1, 2, 3];
console.log(m7.every((x, i, a) => {
    a.unshift(0);
    console.log("unshift in every", i, x);
    return true;
}), m7);
const m8 = [1, 2, 3];
console.log(m8.reduce((acc, x, i, a) => {
    if (i === 0) {
        a.pop();
    }
    return acc + x;
}, 0), m8);
const m9 = [1, 2, 3];
console.log(m9.findIndex((x, i, a) => {
    a.push(x);
    return x > 5;
}), m9);
const m10 = [1, 2, 3];
m10.forEach((x, i, a) => {
    a[i] = x * 100; // a changed element is read when it is visited
    if (i + 1 < a.length) {
        a[i + 1] = -1;
    }
});
console.log(m10);

// Callbacks whose parameters differ from what JavaScript passes are adapted.
console.log(xs.map((x: number | undefined) => (x ?? 0) + 1), xs.map((x, i = 5) => x + i), xs.filter((x, i = 0) => i > 0));
const twice = (x?: number): number => (x ?? 7) * 2;
console.log(xs.map(twice), xs.map(() => 1));
// map's result type follows the callback's.
console.log(xs.map((x) => [x, x]), xs.map((x) => (x > 2 ? x : undefined)), xs.map((x) => (x > 2 ? "big" : null)));
console.log(xs.reduce((acc: number[], x) => {
    acc.push(x * 2);
    return acc;
}, []));
console.log(xs.reduce((acc, x) => acc && x > 0, true));
// Arrays of functions.
const fns = [(x: number) => x + 1, (x: number) => x * 2];
console.log(fns.map((f) => f(10)), fns.filter((f, i) => i > 0).length, fns.reverse().map((f) => f(1)), fns.at(0) === undefined);
// Calls whose result is not used.
const s1 = [3, 1, 2];
s1.map((x) => x + 1);
s1.find((x) => x > 1);
s1.filter((x) => x > 1);
s1.sort();
s1.pop();
console.log(s1);
