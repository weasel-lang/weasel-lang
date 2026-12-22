// Operands read before a library call whose callback assigns them keep the
// value read (WSL-T-0052), as those before a call of the program's own
// functions do: array methods, forEach of maps and sets, and Array.from.
// (forEach returns void, which no operand can be, so it is in a function.)
let x = 1;
const xs = [1, 2, 3];
console.log(x + xs.map((v) => { x = 10; return v; }).length);

// Every method that takes a callback, with the variable read on both sides.
let n = 0;
const cmp = (a: number, b: number): number => { n++; return b - a; };
console.log(n + xs.map((v) => { n++; return v * 2; }).length + n);
console.log(n + xs.filter((v) => { n++; return v > 1; }).length + n);
console.log(n + xs.reduce((a, v) => { n++; return a + v; }, 0) + n);
console.log(n + xs.reduce((a, v) => { n++; return a + v; }) + n);
console.log(n + xs.findIndex((v) => { n++; return v === 2; }) + n);
console.log(n + xs.findLastIndex((v) => { n++; return v === 2; }) + n);
console.log(n + (xs.find((v) => { n++; return v === 2; }) ?? 0) + n);
console.log(n + (xs.findLast((v) => { n++; return v === 2; }) ?? 0) + n);
console.log(n + (xs.some((v) => { n++; return v === 2; }) ? 100 : 200) + n);
console.log(n + (xs.every((v) => { n++; return v > 0; }) ? 100 : 200) + n);
console.log(n < 0 === xs.some(() => { n = -1; return false; }), n);
n = 0;
console.log(n, [3, 1].sort(cmp).length, n > 0);
n = 0;
console.log(n, [3, 1].sort((a, b) => { n = 7; return a - b; }), n);
console.log([n, Array.from(xs, (v) => { n++; return v; }).length, n]);
console.log([n, Array.from({ length: 2 }, (_, i) => { n++; return i; }).length, n]);

// The callback as a name, a parameter, a property, in parentheses, and in
// an optional chain.
function bump(v: number): number {
    n += 100;
    return v;
}
const held = { f: bump, k: 0 };
const fs = [bump];
function use(g: (v: number) => number, ys: number[] | undefined): void {
    n = 0;
    console.log(n + xs.map(g).length, n);
    console.log(n + (ys?.map(g).length ?? 0), n);
    console.log(n + (ys?.map(g)?.length ?? 0) + n);
}
use(bump, xs);
use((v) => { n--; return v; }, undefined);
n = 0;
console.log(n + xs.map(bump).length, n);
console.log(n + xs.map((bump)).length, n);
console.log(n + xs.map((held.f)).length, n);
const f0 = fs[0];
if (f0) {
    console.log(n + xs.map(f0).length, n);
}

// Maps and sets.
const m = new Map([["a", 1], ["b", 2]]);
const s = new Set([1, 2, 3]);
n = 0;
console.log(n, ((): number => { m.forEach((v) => { n += v; }); return n; })(), n);
console.log(n, ((): number => { s.forEach((v) => { n += v; }); return n; })(), n);
let maybe: Map<string, number> | undefined = m;
maybe?.forEach((v, k) => { n += v; maybe = undefined; console.log(k, n, maybe); });
let live = s;
live.forEach((v) => { live = new Set([9]); console.log(v, live); });

// A property, a tuple's element, and a static field.
interface Box { v: number; name: string }
class Counter {
    static total = 0;
    count = 0;
    add(ys: number[]): number {
        return this.count + ys.map((y) => { this.count += y; return y; }).length + this.count;
    }
}
const box: Box = { v: 1, name: "b" };
const t: [number, string] = [1, "t"];
console.log(box.v + xs.map((v) => { box.v += v; return v; }).length, box.v);
console.log(t[0] + xs.filter((v) => { t[0] += v; return true; }).length, t[0]);
console.log(Counter.total + xs.filter((v) => { Counter.total += v; return true; }).length, Counter.total);
console.log(new Counter().add(xs));
console.log(box.v, ((): number => { s.forEach((v) => { box.v -= v; }); return 0; })(), box.v);
console.log(t[0], ((): number => { m.forEach((v) => { t[0] -= v; }); return 0; })(), t[0]);

// The arguments of a call and of a method, and the receiver.
function three(a: number, b: number, c: number): string {
    return a + "," + b + "," + c;
}
n = 1;
console.log(three(n, xs.map(() => ++n).length, n));
console.log(three(box.v, xs.filter(() => { box.v = 50; return false; }).length, box.v));
console.log(Math.max(n, xs.map(() => { n = -5; return 0; }).length, n));
let list = [1];
const first = list;
list.push(xs.map(() => { list = []; return 0; }).length);
console.log(first, list);
list = first;
console.log(list.concat(xs.map((v) => { list = [0]; return v; })), list);

// Array, tuple and object literals, keys and strings.
let word = "a";
n = 1;
console.log([n, xs.map(() => ++n).length, n]);
const tuple: [number, number, number] = [n, xs.map(() => ++n).length, n];
console.log(tuple);
console.log({ before: n, len: xs.map(() => ++n).length, n });
console.log({ v: box.v, len: xs.map(() => ++box.v).length, w: box.v });
const dict: Record<string, number> = { [word]: n, len: xs.map(() => { word += "b"; return ++n; }).length, [word]: n };
console.log(dict);
console.log(word + xs.map(() => { word += "c"; return 0; }).length + word);
console.log(`${word} ${xs.map(() => { word = "d"; return 0; }).length} ${word} ${n}`);
console.log(word === xs.map(() => { word = "e"; return "d"; }).join(""), word < xs.map(() => { word = "z"; return "f"; }).join(""));
const [d0, d1, d2] = [n, xs.map(() => ++n).length, n];
console.log(d0, d1, d2);

// Compound assignment: the target is read before the callback runs.
n = 1;
n += xs.map((v) => { n = 100; return v; }).length;
console.log(n);
n *= xs.reduce((a, v) => { n = 0; return a + v; }, 0);
console.log(n);
word += xs.map((v) => { word = "lost"; return v; }).join("-");
console.log(word);
box.v = 1;
box.v += xs.map((v) => { box.v = 100; return v; }).length;
box.name += xs.map((v) => { box.name = "lost"; return v; }).join("");
console.log(box);
t[0] = 1;
t[0] -= xs.map((v) => { t[0] = 100; return v; }).length;
console.log(t);
Counter.total = 1;
Counter.total += xs.map((v) => { Counter.total = 100; return v; }).length;
console.log(Counter.total);
let i = 0;
const nums = [1, 2, 3];
nums[i] = xs.map((v) => { i = 2; return v; }).length;
nums[i] = (nums[i] ?? 0) + xs.map((v) => { i = 1; nums[2] = 100; return v; }).length;
console.log(nums, i);
let target: Box = { v: 1, name: "first" };
const old = target;
target.v = xs.map((v) => { target = { v: 0, name: "second" }; return v; }).length;
console.log(old, target);
target = old;
target.v += xs.map((v) => { target = { v: 0, name: "third" }; return v; }).length;
console.log(old, target);

// Calls that run no function of the program, between reads of a variable
// that one assigns.
const calls: (() => void)[] = [];
n = 1;
console.log(n + calls.push(() => { n = 100; }) + n, box.v + nums.push(box.v++, n++) + box.v, n);
