// sort: in place, stable, by string forms without a comparator.

const nan = 0 / 0;
const inf = 1 / 0;

// Without a comparator, elements compare as strings.
console.log([10, 9, 1].sort(), [3, 20, 100, -1, -0, 0, nan, inf, -inf, 1e21, 1e-7, 2e-7, 0.5, -0.5].sort());
console.log(["b", "a", "B", "A", "", "aa", "a ", "ab"].sort());
// UTF-16 code-unit order: an astral character (a surrogate pair, from
// U+D800) sorts before U+E000 to U+FFFF, unlike in code-point order.
console.log(["\uFF61", "😀", "\uE000", "z", "é", "e\u0301", "ö", "Ω", "\u{10000}", "日本"].sort().join(" "));
const lists: number[][] = [[2, 1], [1, 10], [1, 9], [], [1], [0, 5]];
console.log([true, false, true].sort(), lists.sort());
const empty: number[] = [];
console.log(empty.sort(), [1].sort());

// undefined goes last; null sorts as the string "null".
const withUndefined: (number | undefined)[] = [3, undefined, 1, undefined, 2];
console.log(withUndefined.sort(), withUndefined.length);
const withNull: (string | null)[] = ["nulm", null, "nulk", "a"];
console.log(withNull.sort());
const both: (number | null | undefined)[] = [undefined, 3, null, 1, undefined];
console.log(both.sort());
const arrays: (number[] | undefined)[] = [[2], undefined, [1]];
console.log(arrays.sort());

// With a comparator.
const xs = [5, 1, 4, 2, 3];
console.log(xs.sort((a, b) => a - b), xs.sort((a, b) => b - a), xs);
const words = ["pear", "fig", "banana", "kiwi"];
const rankOf = ["fig", "kiwi", "pear", "banana"];
console.log(words.sort((a, b) => rankOf.indexOf(a) - rankOf.indexOf(b)));
// A comparator's result: negative, positive, zero; NaN counts as zero.
console.log([3, 1, 2].sort(() => 0), [3, 1, 2].sort(() => nan), [3, 1, 2].sort((a, b) => (a - b) * inf));

// Stable: equal elements keep their order.
// (The tens are the order of insertion, the units the key.)
const pairs = [13, 21, 33, 42, 51, 62, 73, 81, 92, 103];
console.log(pairs.sort((a, b) => (a % 10) - (b % 10)));
// 200 elements: V8 merges runs (TimSort) rather than only inserting.
const keys: number[] = [];
for (let i = 0; i < 200; i++) {
    keys.push((i * 7) % 5);
}
const order = keys.map((k, i) => i);
console.log(order.sort((a, b) => (keys[a] ?? 0) - (keys[b] ?? 0)).join(" "));

// undefined elements are not passed to the comparator; null ones are.
const opt: (number | undefined)[] = [3, undefined, 1, 2, undefined];
console.log(opt.sort((a, b) => {
    if (a === undefined || b === undefined) {
        console.log("undefined passed");
        return 0;
    }
    return a - b;
}));
const nul: (number | null)[] = [3, null, 1];
console.log(nul.sort((a, b) => (a ?? -1) - (b ?? -1)));

// sort returns the same array.
const ys = [3, 2, 1];
const sorted = ys.sort();
console.log(sorted === ys, ys, ys.sort((a, b) => b - a) === ys);

// A declared comparator, and an optional one.
function descending(p: number, q: number): number {
    return q - p;
}
function sortWith(zs: number[], c?: (p: number, q: number) => number): number[] {
    return zs.sort(c);
}
console.log([1, 3, 2].sort(descending), sortWith([10, 9, 1]), sortWith([10, 9, 1], descending), [3, 1, 2].sort(undefined));

// The comparator is called exactly as V8 calls it (its TimSort: binary
// insertion for short arrays, runs, merges and galloping for longer ones).
let calls = "";
console.log([3, 1, 2, 5, 4].sort((a, b) => {
    calls += `${a}${b},`;
    return a - b;
}), calls);
const long: number[] = [];
for (let i = 0; i < 300; i++) {
    long.push(i < 150 ? (i * 37) % 101 : 300 - i);
}
let count = 0;
let trace = 0;
long.sort((a, b) => {
    count++;
    trace = (trace * 31 + a * 7 + b) % 1000003;
    return (a % 10) - (b % 10);
});
console.log(count, trace, long.slice(0, 12).join(" "), long.slice(-12).join(" "));
// Inconsistent comparators give V8's order.
console.log([5, 3, 8, 1, 9, 2, 7, 4, 6, 0].sort(() => -1), [5, 3, 8, 1, 9, 2, 7, 4, 6, 0].sort(() => 1));
console.log([0, -0, 1, 0, -0, 2, -0, 0, 1, 0].sort((a, b) => (a > b ? 1 : -1)));
const many: number[] = [];
for (let i = 0; i < 100; i++) {
    many.push(i % 2 === 0 ? 0 : -0);
}
const signs = many.sort((a, b) => (a > b ? 1 : -1)).map((z) => (1 / z > 0 ? "+" : "-")).join("");
console.log(signs);
// A comparator that changes the array sees it unchanged by the sort, which
// writes the sorted elements back at the end.
const changing = [4, 2, 3, 1];
console.log(changing.sort((a, b) => {
    if (changing.length < 6) {
        changing.push(9);
    }
    return a - b;
}));
const shrinking = [4, 2, 3, 1, 5];
console.log(shrinking.sort((a, b) => {
    shrinking.pop();
    return a - b;
}), shrinking.length);
