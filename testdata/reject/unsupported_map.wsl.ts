// Maps and sets (WSL-T-0046): what the subset leaves out, from the types
// of keys to iterators (WSL-T-0047) and set-likes.
// @expect WSL2001 @line 45
// @expect WSL2001 @line 46
// @expect WSL2001 @line 47
// @expect WSL2001 @line 48
// @expect WSL2001 @line 49
// @expect WSL2004 @line 50
// @expect WSL2004 @line 51
// @expect WSL2001 @line 52
// @expect WSL2003 @line 57
// @expect WSL2003 @line 58
// @expect WSL2003 @line 59
// @expect WSL2002 @line 60
// @expect WSL2002 @line 61
// @expect WSL2002 @line 62
// @expect WSL2002 @line 63
// @expect WSL2002 @line 65
// @expect WSL2002 @line 66
// @expect WSL2003 @line 67
// @expect WSL2002 @line 68
// @expect WSL2002 @line 69
// @expect WSL2003 @line 70
// @expect WSL2003 @line 71
// @expect WSL2003 @line 72
// @expect WSL2003 @line 73
// @expect WSL2003 @line 74
// @expect WSL2002 @line 75
// @expect WSL2002 @line 76
// @expect WSL2002 @line 79
// @expect WSL2002 @line 82
// @expect WSL2002 @line 83
// @expect WSL2003 @line 84
// @expect WSL2003 @line 85
// @expect WSL2003 @line 86
// @expect WSL2003 @line 87
// @expect WSL2003 @line 88
// @expect WSL2003 @line 89
// @expect WSL2002 @line 90
// @expect WSL2002 @line 91
// @expect WSL2002 @line 92
// @expect WSL2001 @line 95
// @expect WSL2002 @line 96
type Callback = () => void;
let functionKey: Map<Callback, number>;
let undefinedKey: Set<string | undefined>;
let nullKey: ReadonlyMap<{ a: number } | null, number>;
let mixedNullKey: ReadonlySet<string | number | null>;
const inferredKey = new Set([1, undefined]);
let anyValue: Map<string, any>;
const anyMap = new Map();
const unknownSet = new Set();

const m = new Map<string, number>([["a", 1]]);
const s = new Set([1, 2]);
const pairs: [string, number][] = [["a", 1]];
m.keys();
m.values();
s.entries();
const spreadSet = [...s];
const copy = new Map(m);
const fromSet = new Set(s);
const fromString = new Set("abc");
const constant = ["a", "b"] as const;
const fromConstant = new Set(constant);
new Map(m.size > 0 ? pairs : undefined);
Array.from(s);
const [one] = s;
const { size } = m;
const get = m.get;
m.forEach((v) => { console.log(v); }, 1);
m.getOrInsert("a", 1);
Map.groupBy([1, 2], (x) => x);
const constructor = Map;
console.log(m instanceof Map);
if (m) {
    console.log("always");
}
while (!s) {
    console.log("never");
}
console.log(`${m}`);
console.log(m === new Map<string, string | number>());
s.union(new Map([[1, 2]]));
s.union(new Set(["a"]));
s.isSubsetOf(new Set<string | number>());
console.log(new Set([new Error("e")]));
console.log(new Map([["f", () => 1]]));
console.log(new Map<(number | null)[], (number | undefined)[]>());
class Counter extends Map<string, number> { }
class Tags extends Set<string> { }
for (const { length } of m) {
    console.log(length);
}
let either: Map<string, number> | Set<number>;
const weak = new WeakMap<object, number>();
