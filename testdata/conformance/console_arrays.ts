// console.log and console.error of arrays, with null and undefined elements,
// as Node.js's util.inspect lays them out.

const empty: number[] = [];
console.log(empty, [1, 2, 3], ["a", "it's", ""], [true, false]);
console.log([-0, 0, 0 / 0, 1 / 0, -1.5e300, 0.1 + 0.2]);

// null and undefined elements, and arrays that are null or undefined.
const withNull: (number | null)[] = [1, null, 3];
const withUndefined: (number | undefined)[] = [1, undefined, 3];
const withBoth: (string | null | undefined)[] = ["a", null, undefined];
console.log(withNull, withUndefined, withBoth);
let missing: number[] | null = null;
let unset: number[] | undefined;
console.log(missing, unset);
missing = [4];
unset = [5];
console.log(missing, unset);
const rows: (number[] | null)[] = [[1, 2], null];
const deep: ((number | null)[] | undefined)[] = [[null], undefined, []];
console.log(rows, deep);
function maybeRow(k: number): (string | null)[] | null | undefined {
    if (k === 0) return null;
    if (k === 1) return undefined;
    return ["x", null];
}
console.log(maybeRow(0), maybeRow(1), maybeRow(2));
console.error(withNull, [withNull.length > 2]);

// Nesting: three levels are shown, deeper arrays as [Array].
const nested: number[][][][] = [[[[1, 2]], [[3]]], [[[]]]];
console.log(nested);
const levels: number[][][] = [[[1, 2], [3]], [[4]]];
const emptyInside: number[][][] = [[[]]];
console.log(levels, emptyInside);

// Long arrays: grouped in columns, cut after 100 elements.
const counts: number[] = [];
for (let i = 0; i < 30; i++) counts.push(i * i);
console.log(counts);
const many: number[] = [];
for (let i = 0; i < 120; i++) many.push(i);
console.log(many);
const words: string[] = [];
for (let i = 0; i < 12; i++) words.push("word" + i);
console.log(words);
const flags: (boolean | null)[] = [true, null, false, true, null, false, true];
console.log(flags);

// Long entries: one per line, and long strings split.
const long: string[] = ["a fairly long string that takes up space", "another fairly long string", "and a third"];
console.log(long);
const longer: string[] = ["line one\nline two\nline three\nline four\nline five\nline six\nline seven\n"];
console.log(longer, [["an inner string that is long enough to be split across lines when nested\n!"]]);

// Format specifiers with arrays and null.
console.log("%s|%s|%s", levels, null, withNull);
console.log("%d %d %d %d", [5], empty, [1, 2], null);
console.log("%i %f", ["12.5px"], [[2.5]]);
console.log("%j %j", withBoth, null);
console.log("%o", [1, 2, 3]);
console.log("%o %O", empty, nested);
console.log("rows:", rows, "null:", null);
