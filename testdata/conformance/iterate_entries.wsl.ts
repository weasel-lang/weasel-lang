// for…of over keys(), values() and entries() of arrays, maps and sets: live,
// without building the entries that a pattern takes apart.
const xs = ["a", "b", "c"];
for (const [i, x] of xs.entries()) console.log(i, x);
for (const i of xs.keys()) console.log(i);
for (const x of xs.values()) console.log(x);
for (const [i] of xs.entries()) console.log("index", i);
for (const [, x] of xs.entries()) console.log("value", x);
for (const [] of xs.entries()) console.log("nothing");
for (const _ of xs.entries()) console.log("unused");
for (const e of xs.entries()) console.log(e, e[0], e[1], e.length);
for (let [i, x] of xs.entries()) { i += 10; x += "!"; console.log(i, x); }
for (const [i, ...rest] of xs.entries()) console.log(i, rest);
for (const [...all] of xs.entries()) console.log(all);

const m = new Map([["x", 1], ["y", 2]]);
for (const k of m.keys()) console.log(k);
for (const v of m.values()) console.log(v);
for (const [k, v] of m.entries()) console.log(k, v);
for (const e of m.entries()) console.log(e);
const s = new Set([3, 1, 2]);
for (const v of s.keys()) console.log(v);
for (const v of s.values()) console.log(v);
for (const [a, b] of s.entries()) console.log(a, b, a === b);
for (const e of s.entries()) console.log(e);

// Values that may be absent, and defaults for them.
const holes: (number | undefined)[] = [1, undefined, 3];
for (const [i, x = -1] of holes.entries()) console.log(i, x);
for (const [i, x] of holes.entries()) console.log(i, x === undefined ? "none" : x + 1);
const nulls = new Map<string, number | null>([["n", null], ["o", 1]]);
for (const v of nulls.values()) console.log(v, v ?? "null");
for (const [k, v] of nulls.entries()) console.log(k, v === null);
const undef = new Map<string, { a: number } | undefined>([["u", undefined], ["p", { a: 1 }]]);
for (const v of undef.values()) console.log(v, v?.a);

// Nested patterns, objects by identity.
const pts = [{ x: 1, y: 2 }, { x: 3, y: 4 }];
for (const [i, { x, y }] of pts.entries()) console.log(i, x + y);
for (const [i, p] of pts.entries()) { p.x += i; console.log(p === pts[i]); }
const pairs: [string, [number, boolean]][] = [["p", [1, true]], ["q", [2, false]]];
for (const [i, [name, [n, b]]] of pairs.entries()) console.log(i, name, n, b);
for (const [name, [n]] of pairs.values()) console.log(name, n);
for (const [k, [n]] of new Map(pairs).entries()) console.log(k, n);

// Liveness: arrays read their length and elements at each step.
const live = [1, 2, 3];
for (const [i, x] of live.entries()) {
    if (x < 3) live.push(x * 10);
    if (i === 1) live[2] = 99;
    console.log(i, x);
}
for (const i of live.keys()) { if (i === 0) { live.pop(); live.pop(); } console.log("key", i); }
for (const x of live.values()) { if (live.length < 6) live.push(x + 1); console.log("val", x); }
for (const [i, x] of live.entries()) { live.shift(); console.log(i, x, live.length); }
const lm = new Map([[1, "one"], [2, "two"], [3, "three"]]);
for (const k of lm.keys()) { if (k === 1) { lm.delete(2); lm.set(4, "four"); } console.log(k); }
for (const v of lm.values()) { if (v === "one") { lm.clear(); lm.set(9, "nine"); } console.log(v); }
for (const [k, v] of lm.entries()) { if (k < 12) { lm.delete(k); lm.set(k + 1, v + k); } console.log(k, v); }
const ls = new Set([1, 2, 3]);
for (const [a] of ls.entries()) { ls.delete(a); if (a < 6) ls.add(a + 3); console.log(a); }
console.log(ls, lm);

// The variables of each iteration are its own, and the operand is evaluated
// once, before the loop.
const fs: (() => string)[] = [];
for (const [i, x] of xs.entries()) fs.push(() => x + i);
console.log(fs.map((f) => f()));
let calls = 0;
function source(): string[] { calls++; return xs; }
for (const i of source().keys()) console.log(i, calls);
let swap = xs;
for (const [i, x] of swap.entries()) { swap = ["z"]; console.log(i, x); }
outer: for (const i of xs.keys()) {
    for (const [j, x] of xs.entries()) {
        if (j === 1) continue outer;
        if (i === 2) break outer;
        console.log(i, j, x);
    }
}
function find(want: string): number {
    for (const [i, x] of xs.entries()) if (x === want) return i;
    return -1;
}
console.log(find("c"), find("d"));
for (const [i, k] of k2().entries()) console.log(i, k);
function k2(): readonly string[] { return ["ro"]; }
for (const _ of new Map<string, number>().keys()) console.log("never");
