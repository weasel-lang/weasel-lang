// undefined, T | undefined values and narrowing.
function describe(x: number | undefined): string {
    if (x === undefined) {
        return "none";
    }
    return "some " + x;
}
console.log(describe(undefined), describe(0), describe(-0), describe(1.5));
function orDefault(x: string | undefined, d: string): string {
    if (x !== undefined) return x;
    return d;
}
console.log(orDefault("v", "d"), orDefault(undefined, "d"));

// A variable is narrowed by assignments and tests.
let maybe: number | undefined;
console.log(maybe, maybe === undefined);
maybe = 3;
console.log(maybe + 1);
maybe = undefined;
console.log(maybe);
function pick(flag: boolean): number | undefined {
    if (flag) return 7;
    return undefined;
}
const picked = pick(true);
if (picked !== undefined) {
    console.log(picked * 2);
} else {
    console.log(picked);
}
const notPicked = pick(false);
if (notPicked === undefined) {
    console.log("not picked", notPicked);
}

// Index reads.
const xs = [10, 20];
const first = xs[0];
const missing = xs[5];
console.log(first, missing === undefined, missing);
function find(values: number[], target: number): number | undefined {
    for (let i = 0; i < values.length; i++) {
        if (values[i] === target) return i;
    }
    return undefined;
}
console.log(find(xs, 20), find(xs, 99));

// T | undefined for reference types: arrays and functions.
let arr: number[] | undefined;
console.log(arr === undefined);
arr = xs;
if (arr !== undefined) console.log(arr.length);
const nested: number[][] = [[1]];
console.log(nested[3] === undefined, nested[0] === undefined);
function maybeFn(flag: boolean): (() => string) | undefined {
    if (flag) return () => "called";
    return undefined;
}
const mf = maybeFn(true);
if (mf !== undefined) console.log(mf());
console.log(maybeFn(false) === undefined);

// undefined itself.
const bs: boolean | undefined = undefined;
let ss: string | undefined;
console.log(bs, ss, undefined);
ss = "set";
console.log(ss + "!", ss === "set");
