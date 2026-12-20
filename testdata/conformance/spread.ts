// Rest parameters (...xs: T[]) and spread elements (...xs) in calls and array
// literals: a rest parameter is a new array of the remaining arguments, empty
// when there are none; a spread copies the elements in order, so the array it
// builds is new.

// Rest parameters with zero, one and many arguments.
function sum(...ns: number[]): number {
    let total = 0;
    for (const n of ns) total += n;
    return total;
}
console.log(sum(), sum(1), sum(1, 2, 3), sum(0.1, 0.2, -0.3, 1e21));
function count(label: string, ...items: string[]): string {
    return label + ":" + items.length;
}
console.log(count("none"), count("one", "a"), count("three", "a", "b", "c"));
function lengths(...groups: number[][]): number {
    let n = 0;
    for (const g of groups) n += g.length;
    return n;
}
console.log(lengths(), lengths([]), lengths([1, 2], [3]));
function optionals(...xs: (number | undefined)[]): (number | undefined)[] {
    return xs;
}
console.log(optionals(), optionals(1, undefined, 3));
function nulls(...xs: (string | null)[]): (string | null)[] {
    return xs;
}
console.log(nulls("a", null));

// The rest array is new: the callee may change it.
function grab(...xs: number[]): number[] {
    xs.push(99);
    return xs;
}
const a = grab(1);
const b = grab(1);
a.push(5);
console.log(a, b, a === b);

// Spread into rest parameters: the elements are copied in order, and the
// caller's array is not the callee's.
const nums: number[] = [1, 2, 3];
console.log(sum(...nums), sum(10, ...nums), sum(...nums, 10), sum(...nums, 0, ...nums));
const got = grab(...nums);
console.log(got, nums, got === nums);
const letters: string[] = ["x", "y"];
console.log(count("spread", ...letters), count("mixed", "w", ...letters, "z"));
const empty: number[] = [];
console.log(sum(...empty), grab(...empty, ...empty));

// Elements converted on the way: numbers spread into (number | undefined)[]
// and (number | null)[].
console.log(optionals(...nums, undefined), nulls(...letters, null));

// Spread in array literals builds a new array.
const left = [1, 2];
const right = [3, 4];
const both = [...left, 0, ...right];
console.log(both, [...left], [...right, ...left], [...empty], [0, ...empty, 0]);
const copy = [...left];
copy.push(7);
copy[0] = -1;
left.push(8);
console.log(left, copy, copy === left);
const nested = [[1], [2]];
const shallow = [...nested];
const inner = shallow[0];
if (inner !== undefined) inner.push(100);
console.log(nested, shallow, shallow === nested);
const widened: (number | undefined)[] = [...nums, undefined];
console.log(widened);

// push with spread arguments, including the array itself.
const grow = [1, 2];
grow.push(...grow);
const five: number[] = [5];
grow.push(...five, 6, ...empty);
console.log(grow, grow.push(...grow));

// Spread into console.log and console.error.
console.log(...nums);
const flags: boolean[] = [true, false];
console.log("before", ...nums, "after", ...flags);
const words: string[] = ["to", "stderr"];
console.error(...words);
const two: number[] = [2];
console.log("%d items", ...two);
const maybeNulls: (number | null)[] = [null, 1];
const maybeUndefined: (string | undefined)[] = [undefined, "u"];
console.log(...maybeNulls, ...maybeUndefined);
console.log(...nested, ...[...nums]);

// Evaluation order: every argument and element left to right, a spread
// reading its array when it is evaluated.
let xs: number[] = [1, 2];
function mutate(): number {
    xs.push(9);
    xs[0] = 7;
    return 5;
}
console.log(sum(...xs, mutate(), ...xs), xs);
xs = [1, 2];
console.log([...xs, mutate(), ...xs]);
let k = 1;
function bump(): number {
    k = 50;
    return 0;
}
console.log(grab(k, ...xs, bump(), k));
k = 1;
console.log([k, ...xs, bump(), k]);
k = 1;
console.log(k, ...xs, (k = 3), k);
function order(tag: string, n: number): number[] {
    console.log("evaluated", tag);
    return [n];
}
console.log(sum(...order("first", 1), ...order("second", 2)), [...order("third", 3), ...order("fourth", 4)]);

// Rest parameters through function values: function types, arrow functions,
// callbacks.
const total: (...ns: number[]) => number = (...ns) => sum(...ns);
console.log(total(), total(1, 2), total(...nums));
function applyAll(f: (first: number, ...more: number[]) => number): number {
    return f(1) + f(1, 2, 3);
}
console.log(applyAll((first, ...more) => first * 10 + more.length));
console.log(applyAll(sum));
const pairSum: (x: number, y: number) => number = sum;
console.log(pairSum(20, 22));
