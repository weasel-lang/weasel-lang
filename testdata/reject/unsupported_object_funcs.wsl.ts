// The functions of Object (WSL-T-0049): what they do not take, the calls
// that TypeScript types as any, and the functions that are not supported.
// @expect WSL2003 @line 47
// @expect WSL2003 @line 48
// @expect WSL2003 @line 49
// @expect WSL2003 @line 50
// @expect WSL2003 @line 51
// @expect WSL2003 @line 54
// @expect WSL2003 @line 55
// @expect WSL2003 @line 56
// @expect WSL2003 @line 57
// @expect WSL2003 @line 58
// @expect WSL2003 @line 59
// @expect WSL2003 @line 60
// @expect WSL2003 @line 61
// @expect WSL2003 @line 62
// @expect WSL2003 @line 63
// @expect WSL2003 @line 64
// @expect WSL2003 @line 64
// @expect WSL2004 @line 67
// @expect WSL2004 @line 68
// @expect WSL2004 @line 69
// @expect WSL2004 @line 70
// @expect WSL2001 @line 71
// @expect WSL2003 @line 74
// @expect WSL2003 @line 75
// @expect WSL2007 @line 76
// @expect WSL2003 @line 77
// @expect WSL2003 @line 78
// @expect WSL2003 @line 79
// @expect WSL2003 @line 80
interface Named { a: number; b: string }
type Alias = { a: number; b: string };
interface Runner { a: number; run(): void }
class Box { x = 1; }
const named: Named = { a: 1, b: "" };
const alias: Alias = named;
const runner: Runner = { a: 1, run() { } };
const box = new Box();
const xs = [1];
const t: [number, string] = [1, ""];
const m = new Map([["a", 1]]);
const d: Record<string, number> = { a: 1 };
const either: Box | Alias = xs.length > 0 ? box : alias;

// Object.values and Object.entries of data shapes.
const v1 = Object.values(named);
const v2 = Object.entries(named);
const v3 = Object.values(alias);
const v4 = Object.entries(alias);
const v5 = Object.values({ a: 1, b: 2 });

// Object.keys of anything but dictionaries and data shapes.
console.log(Object.keys(box));
console.log(Object.keys(xs));
console.log(Object.keys(t));
console.log(Object.keys(runner));
console.log(Object.keys(either));
console.log(Object.keys(m));
console.log(Object.keys("abc"));
console.log(Object.keys(1));
console.log(Object.keys(() => 1));
console.log(Object.keys(new Error("e")));
console.log(Object.values(xs), Object.entries(xs));

// Results of the type any.
const a1 = Object.fromEntries([["a", 1], ["b", "x"]]);
const a2: Record<string, number> = Object.fromEntries([["a", 1, 2]]);
const a3 = Object.fromEntries(new Map([[true, 1]]));
const a4 = Object.fromEntries([]);
const a5 = Object.fromEntries(d["a"] === 1 ? Object.entries(d) : []);

// Values, assertions, optional chains, spreads and other functions.
const { keys } = Object;
const f = xs.map(Object.keys);
const k1 = Object.keys(alias) as ("a" | "b")[];
const k2 = Object.keys?.(alias);
const s1 = Object.fromEntries(...([[["a", 1]]] as const));
const o1 = Object.freeze(alias);
const o2 = Object.groupBy(xs, () => "a");
