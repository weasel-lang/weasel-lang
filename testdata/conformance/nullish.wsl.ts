// a ?? b on values that may be undefined, and x ??= y on variables: the
// right operand is evaluated only when the left one is undefined.

function note(label: string, n: number): number {
    console.log("evaluated", label);
    return n;
}

// Numbers, including the falsy ones that '??' keeps (unlike '||').
const nums: number[] = [0, -0, 5];
console.log(nums[0] ?? 7, nums[1] ?? 7, nums[2] ?? 7, nums[3] ?? 7);
console.log(nums[0] ?? note("not", 1), nums[9] ?? note("yes", 2));
function orDefault(x: number | undefined): number {
    return x ?? -1;
}
console.log(orDefault(3), orDefault(undefined), orDefault(0));

// Strings and booleans.
const words: string[] = ["", "b"];
console.log(`[${words[0] ?? "none"}]`, words[1] ?? "none", words[2] ?? "none");
const flags: boolean[] = [false];
console.log(flags[0] ?? true, flags[1] ?? true);

// Arrays and functions.
function lengthOf(xs: number[] | undefined): number {
    return (xs ?? []).length;
}
console.log(lengthOf([1, 2]), lengthOf(undefined));
let cb: ((x: number) => number) | undefined;
const double = (x: number): number => x * 2;
console.log((cb ?? double)(5));
function maybeFn(on: boolean): ((x: number) => number) | undefined {
    return on ? (x) => x + 1 : undefined;
}
const chosen = maybeFn(true) ?? double;
console.log(chosen(5), (maybeFn(false) ?? double)(5));
const lists: number[][] = [[1]];
console.log((lists[0] ?? [9, 9]).length, (lists[1] ?? [9, 9]).length);

// Chains, and a right operand that may be undefined itself.
const a: number | undefined = nums[5];
const b: number | undefined = nums[2];
console.log(a ?? b ?? 0, a ?? nums[8] ?? 0);
const c: number | undefined = a ?? nums[8];
console.log(c);

// A value the checker knows to be undefined.
let later: string | undefined;
console.log(later ?? "unset");

// As a statement: the right operand runs only when the left is undefined.
let fallbacks = 0;
function fallback(): number {
    fallbacks++;
    return 0;
}
nums[0] ?? fallback();
nums[4] ?? fallback();
console.log("fallbacks", fallbacks);

// ??= on variables of value and reference representations.
let count: number | undefined;
count ??= 1;
count ??= 2;
console.log(count);
let name2: string | undefined = "set";
name2 ??= note("name2", 0) > 0 ? "x" : "y";
console.log(name2);
let items: number[] | undefined;
items ??= [];
items.push(4);
items ??= [7, 7];
console.log(items.length);
let handler: ((n: number) => number) | undefined;
handler ??= double;
handler ??= (n) => n;
console.log(handler(21));

// ??= as a value.
let total: number | undefined;
console.log((total ??= 10) + 1, (total ??= 20) + 1, total);

// Evaluation order: the left operand is read before the right one runs.
let k: number | undefined = nums[2];
function clearK(): number {
    k = undefined;
    return 100;
}
console.log(k ?? 0, (k ?? 0) + clearK(), k ?? 0);
