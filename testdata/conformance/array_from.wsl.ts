// Array.from of iterables and of { length: n }.
const m = new Map([["a", 1], ["b", 2]]);
const s = new Set([3, 1, 2]);
const xs = [10, 20, 30];
console.log(Array.from(m), Array.from(s), Array.from(xs), Array.from("héllo😀"), Array.from(xs) === xs);
console.log(Array.from(m.keys()), Array.from(m.values()), Array.from(m.entries()), Array.from(s.entries()), Array.from(xs.entries()), Array.from(xs.keys()));
console.log(Array.from(m, ([k, v]) => k + v), Array.from(m, ([k], i) => k + i), Array.from(m, ([, v]) => v), Array.from(m, (e) => e), Array.from(m, (e, i) => e[1] + i));
console.log(Array.from(m.entries(), ([k, v = 5]) => v + k), Array.from(m, () => 0), Array.from(m, ([...r]) => r), Array.from(m, ([k, ...r]) => r));
console.log(Array.from(s, (x) => x * 2), Array.from(s, (x, i) => x * i), Array.from(xs, (x, i) => ({ x, i })), Array.from("abc", (c, i) => c + i), Array.from(xs.entries(), ([i, x]) => i + x), Array.from(xs.keys(), (i) => i + 1));
function twice(x: number): number { return 2 * x; }
function entryText(e: [string, number], i: number, extra = "!"): string { return e[0] + e[1] + i + extra; }
console.log(Array.from(s, twice), Array.from(m, entryText), Array.from(xs, (x, i = 7) => x + i));
console.log(Array.from(m.keys()).sort().reverse(), Array.from(new Set("hello"), (c) => c + c).join(""));

console.log(Array.from({ length: 3 }, (_, i) => i * 2), Array.from({ length: 2 }, () => "x"), Array.from({ length: 0 }, () => 1));
function squares(length: number): number[] { return Array.from({ length }, (_, i) => i * i); }
console.log(squares(3), Array.from({ length: xs.length }, (_, i) => xs[i]));
const grid = Array.from({ length: 2 }, () => Array.from({ length: 3 }, () => 0));
const row = grid[0];
if (row) row[1] = 5;
console.log(grid);
const empty: number[][] = Array.from({ length: 2 }, () => []);
empty[0]?.push(1);
console.log(empty);
const lists: number[][] = Array.from(s, () => []);
lists[1]?.push(4);
const byEntry: number[][] = Array.from(m, ([, v]) => (v > 1 ? [] : [v]));
console.log(lists, byEntry);
console.log(Array.from({ length: 2 }, (_, i): [string, number] => ["k" + i, i]), Array.from({ length: 2 }, (_: unknown, i: number) => ({ id: i, tags: new Set([i]) })));
const opts: (number | undefined)[] = Array.from({ length: 3 }, (_, i) => (i === 1 ? undefined : i));
const nulls: (string | null)[] = Array.from({ length: 2 }, (_, i) => { if (i === 0) return null; return "s"; });
const mixed: (string | number)[] = Array.from({ length: 2 }, (_, i) => (i ? "s" : i));
console.log(opts, nulls, mixed, Array.from<string | number>(xs), Array.from<number, string | number>(s, (x) => x));
function make(): number { return 4; }
console.log(Array.from({ length: 2 }, make), Array.from<number, number>({ length: 2 }, (_, i) => -i), Array.from({ length: 2 }, (_: number) => 1));
for (const n of [2.9, -3, NaN, -0, 0.5, -Infinity, "a,b".split(",").length]) console.log(n, Array.from({ length: n }, (_, i) => i));
for (const n of [Infinity, 2 ** 32, 2 ** 53, 2 ** 32 - 1]) {
    let calls = 0;
    try {
        Array.from({ length: n }, () => { if (++calls > 5) throw new Error("stop"); return 1; });
    } catch (e) {
        if (e instanceof RangeError) console.log("RangeError", e.message, calls);
        else if (e instanceof Error) console.log(e.message, calls);
    }
}
const readonlyPairs: readonly (readonly [string, number])[] = [["q", 1]];
console.log(Array.from(readonlyPairs, ([k]) => k), Array.from(new Set(readonlyPairs)));

// The callback sees and changes the source: each value is read after the
// callback for the one before has returned.
const live = [1, 2, 3];
console.log(Array.from(live, (x, i) => { if (x < 3) live.push(x + 10); live[2] = 9; return x * 100 + i; }), live);
console.log(Array.from(live.entries(), ([i, x]) => { live.pop(); return i + ":" + x; }), live);
const lm = new Map([[1, "a"], [2, "b"], [3, "c"]]);
console.log(Array.from(lm, ([k, v]) => { lm.delete(k + 1); if (k < 10) lm.set(k + 10, v + "+"); return v; }), lm);
console.log(Array.from(lm.values(), (v) => { if (lm.size > 0 && v === "a") { lm.clear(); lm.set(0, "zero"); } return v; }), lm);
const ls = new Set([1]);
console.log(Array.from(ls, (x) => { if (x < 5) ls.add(x + 1); ls.delete(x); return x; }), ls);

// Order of evaluation, and variables that a callback assigns.
function src(): Set<number> { console.log("source"); return new Set([1, 2]); }
function fn(): (x: number) => number { console.log("callback"); return (x) => { console.log("call", x); return x; }; }
function len(): number { console.log("length"); return 2; }
console.log(Array.from(src(), fn()));
console.log(Array.from({ length: len() }, (_, i) => { console.log("make", i); return i; }));
let total = 1;
console.log(total + Array.from(xs, (x) => { total += x; return x; }).length + total, total);
let t2 = "a";
console.log(t2 + Array.from({ length: 2 }, () => { t2 += "b"; return 1; }).length + t2);
const box = { v: 1 };
console.log(box.v + Array.from("xy", () => ++box.v).length, [total, Array.from(m, () => { total = 0; return 1; }).length, total]);
let from = new Set([1]);
function reassign(): (x: number) => number { from.add(2); from = new Set([8]); return (x) => x; }
console.log(Array.from(from, reassign()), from);
let n = 2;
function grow(): () => number { n = 5; return () => n; }
console.log(Array.from({ length: n }, grow()));
try { Array.from(xs, (x) => { if (x > 10) throw new TypeError("at " + x); return x; }); } catch (e) { if (e instanceof TypeError) console.log(e.message); }
