// Searching, copying and changing arrays, with JavaScript's index rules.

const nan = 0 / 0;
const inf = 1 / 0;
const negZero = -0;
const xs = [10, 20, 30, 40, 50];
const empty: number[] = [];

// at: negative indices count from the end; fractions are truncated.
console.log(xs.at(0), xs.at(1), xs.at(-1), xs.at(-5), xs.at(-6), xs.at(5), xs.at(1.9), xs.at(-1.9), xs.at(nan), xs.at(inf), xs.at(-inf), xs.at(negZero));
console.log(empty.at(0), empty.at(-1));
const last = xs.at(-1);
if (last !== undefined) {
    console.log(last + 1);
}
console.log((xs.at(9) ?? 0) + 1);

// indexOf and lastIndexOf use strict equality: NaN is never found, -0 equals 0.
const vals = [1, nan, negZero, 2, 1, 0, nan];
console.log(vals.indexOf(1), vals.indexOf(nan), vals.indexOf(0), vals.indexOf(negZero), vals.indexOf(7));
console.log(vals.lastIndexOf(1), vals.lastIndexOf(nan), vals.lastIndexOf(0), vals.lastIndexOf(negZero), vals.lastIndexOf(7));
// includes uses SameValueZero: it finds NaN.
console.log(vals.includes(nan), vals.includes(0), vals.includes(negZero), vals.includes(7), empty.includes(nan));
// The optional start index.
console.log(vals.indexOf(1, 1), vals.indexOf(1, -3), vals.indexOf(1, -100), vals.indexOf(1, 100), vals.indexOf(1, 1.5), vals.indexOf(1, nan), vals.indexOf(1, inf), vals.indexOf(1, -inf));
console.log(vals.lastIndexOf(1, 3), vals.lastIndexOf(1, -3), vals.lastIndexOf(1, -100), vals.lastIndexOf(1, 100), vals.lastIndexOf(1, 0), vals.lastIndexOf(1, nan), vals.lastIndexOf(1, inf), vals.lastIndexOf(1, -inf));
console.log(vals.includes(1, 5), vals.includes(1, -3), vals.includes(nan, -1), vals.includes(nan, 7), vals.includes(1, -inf));
let from: number | undefined;
console.log(vals.indexOf(1, from), vals.lastIndexOf(1, from), vals.includes(1, from), vals.lastIndexOf(1, undefined));
from = 2;
console.log(vals.indexOf(1, from), vals.lastIndexOf(1, from), vals.includes(1, from));
const words = ["a", "b", "a"];
console.log(words.indexOf("a"), words.lastIndexOf("a"), words.includes("c"), words.indexOf(""));
const flags = [true, false];
console.log(flags.indexOf(false), flags.includes(true));
const maybe: (number | undefined)[] = [1, undefined, nan];
console.log(maybe.indexOf(undefined), maybe.includes(undefined), maybe.indexOf(nan), maybe.includes(nan), maybe.lastIndexOf(1));
const nullable: (string | null)[] = ["x", null];
console.log(nullable.indexOf(null), nullable.includes(null), nullable.indexOf("x"));
const inner = [1];
const nested = [[1], inner];
console.log(nested.indexOf(inner), nested.indexOf([1]), nested.includes(inner));

// slice copies; both ends count from the end if negative and are clamped.
console.log(xs.slice(), xs.slice(1), xs.slice(1, 3), xs.slice(-2), xs.slice(-2, -1), xs.slice(3, 1), xs.slice(10), xs.slice(-10), xs.slice(1.7, 3.2));
console.log(xs.slice(nan), xs.slice(0, nan), xs.slice(-inf, inf), xs.slice(inf), empty.slice(), xs.slice(0, undefined), xs.slice(undefined, 2));
let end: number | undefined;
console.log(xs.slice(1, end));
end = -1;
console.log(xs.slice(1, end));
const copy = xs.slice();
copy.push(60);
console.log(copy === xs, copy.length, xs.length);

// concat: arrays are spread, other arguments are elements.
console.log(xs.concat(), xs.concat([1, 2]), xs.concat(1, [2, 3], 4, empty), empty.concat(empty), xs.concat() === xs);
const grid: number[][] = [[1], [2]];
console.log(grid.concat([[3]], [[4], [5]]), grid.concat(grid));
const later = [1];
function grow(): number {
    later.push(2);
    return 3;
}
console.log(empty.concat(later, grow())); // concat reads later after the arguments are evaluated

// join: "," by default; numbers as String does, null and undefined empty.
console.log(xs.join(), xs.join(""), xs.join(" | "), empty.join(), [1].join("-"));
console.log([0.1 + 0.2, negZero, nan, inf, -inf, 1e21, 1e-7, 123456789012].join());
console.log(flags.join(), words.join("+"), maybe.join(), nullable.join(), grid.join(";"));
const deep: (number | null | undefined)[][][] = [[[1, null], [undefined, 2]], [], [[]]];
console.log(deep.join("/"));
let sep: string | undefined;
console.log(xs.join(sep), xs.join(undefined));
sep = ":";
console.log(xs.join(sep));

// pop and shift return the element, or undefined.
const q = [1, 2, 3];
console.log(q.pop(), q.shift(), q, q.pop(), q.pop(), q.shift(), q.length);
const popped = [7].pop();
if (popped !== undefined) {
    console.log(popped * 2);
}
console.log(grid.pop(), grid.shift(), grid.pop(), grid);
const qs: (string | undefined)[] = ["a", undefined];
console.log(qs.pop(), qs.pop(), qs.pop());
const ns: (number | null)[] = [null, 1];
console.log(ns.shift(), ns.shift(), ns.shift());
pop();
function pop(): void {
    const stack = [1, 2, 3];
    while (stack.length > 0) {
        const top = stack.pop();
        console.log("top", top);
    }
}
// shift and push as a queue.
const queue: number[] = [];
for (let i = 0; i < 10; i++) {
    queue.push(i);
    if (i % 3 === 0) {
        queue.shift();
    }
}
console.log(queue, queue.at(0));

// unshift returns the new length.
const u = [3];
console.log(u.unshift(1, 2), u, u.unshift(), u.unshift(...u), u);

// reverse and fill change the array in place and return it.
const r = [1, 2, 3, 4];
const rr = r.reverse();
console.log(rr, rr === r, empty.reverse());
console.log(r.fill(0, 1, 3), r.fill(7, -1), r.fill(5, 10), r.fill(9, 1, -2), r.fill(8, nan, nan), r.fill(6, -inf, inf) === r);
console.log([1, 2, 3].fill(4), [1, 2, 3].fill(4, 1), [1, 2, 3].fill(4, 1.5, 2.5), [1, 2, 3].fill(4, undefined, undefined));

// splice removes and inserts in place and returns what it removed.
const sp = [1, 2, 3, 4, 5];
console.log(sp.splice(1, 2), sp);
console.log(sp.splice(1, 0, 7, 8), sp);
console.log(sp.splice(-2), sp);
console.log(sp.splice(0, 1, 9), sp);
console.log(sp.splice(10, 1, 6), sp);
console.log(sp.splice(1, 100), sp);
console.log(sp.splice(0, -1, 0), sp);
console.log(sp.splice(nan, nan), sp.splice(0, undefined), sp);
const items = [4, 5];
console.log(sp.splice(1, 0, ...items, 6), sp);
console.log(sp.splice(0), sp, empty.splice(0));

// Arrays are references: the methods that return the array return the same one.
const same = [3, 1, 2];
console.log(same.sort() === same, same.reverse() === same, same.fill(0) === same, same.slice() === same, same.concat() === same, same.splice(0, 0) === same);

// readonly arrays have the methods that do not change them.
const ro: readonly number[] = [5, 6, 7];
console.log(ro.map((x) => x + 1), ro.filter((x, i, a) => a.length > i + 1), ro.slice(1), ro.indexOf(6), ro.at(-1), ro.join("."), ro.concat([8]));

// Array literals as receivers, and results used in expressions.
console.log([1, 2, 3].includes(2) && xs.indexOf(30) > 0, [4, 5].join("") + "!", ["x"].concat(["y"]).length);

// Evaluation order: the receiver first, then the arguments.
let ea = [1];
console.log(ea.concat((ea = [2])), ea);
let eb = [5, 6];
console.log(eb.indexOf((eb = [6, 5]).length > 0 ? 6 : 0), eb);

// Elements that may be null or undefined.
const nn: (number | null | undefined)[] = [null, 1, undefined, 2];
console.log(nn.find((v) => v === undefined), nn.find((v) => v === null), nn.at(1), nn.at(2), nn.pop(), nn.shift(), nn, nn.indexOf(null), nn.includes(undefined), nn.indexOf(1));
