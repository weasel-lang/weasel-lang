// Strict and loose equality on primitives, arrays and undefined.
let one = 1;
let alsoOne = 1;
let two = 2;
const nan = 0 / 0;
console.log(one === alsoOne, one !== alsoOne, one === two, nan === nan, nan !== nan, 0 === -0, -0 == 0, one == alsoOne, one != two);

let a = "a";
let b = "b";
console.log(a === "a", a === b, a !== b, a == "a", a != b, "" === "");
const pair = "\uD83D\uDE00";
let face = "\u{1F600}";
let accent = "e\u0301";
console.log(pair === "😀", face === pair, face + face === "😀😀", face !== "\uD83D\uDE01", accent === "é", accent !== "\u00e9", accent == "e" + "\u0301");

function flag(b: boolean): boolean {
    return b;
}
const yes = flag(true);
const no = flag(false);
console.log(yes === true, yes !== no, yes == no, no != false);

// Arrays compare by identity.
const xs = [1, 2];
const ys = xs;
const zs = [1, 2];
console.log(xs === ys, xs === zs, xs !== zs, ys !== xs);

// T | undefined values.
function same(p: number | undefined, q: number | undefined): boolean {
    return p === q;
}
function isNone(p: number | undefined): boolean {
    return p === undefined;
}
function matches(p: number | undefined, q: number): boolean {
    return p === q || q !== p;
}
function equalsTwo(p: number | undefined): boolean {
    return 2 === p;
}
console.log(same(undefined, undefined), same(1, undefined), same(undefined, 1), same(1, 1), same(nan, nan), same(0, -0));
console.log(isNone(undefined), isNone(0), matches(undefined, 1), matches(1, 1), equalsTwo(2), equalsTwo(undefined));
console.log(undefined === undefined, undefined !== undefined);

function sameText(p: string | undefined, q: string | undefined): boolean {
    return p === q;
}
console.log(sameText("x", "x"), sameText("x", undefined), sameText(undefined, undefined));

function noArray(p: number[] | undefined): boolean {
    return p === undefined;
}
console.log(noArray(undefined), noArray(xs), noArray([]));
