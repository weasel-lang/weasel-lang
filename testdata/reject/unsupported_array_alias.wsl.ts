// WSL2002 (WSL-A-0003 rule 5, WSL-T-0044): an array whose elements are of a
// narrower type than those expected, in literal types, in the members of a
// mixed union or in undefined, would be one array with two types, and could
// be given an element that code relying on the narrower type does not
// handle. What is accepted is in testdata/conformance/array_aliases.wsl.ts.
// @expect WSL2002 @line 50
// @expect WSL2002 @line 51
// @expect WSL2002 @line 53
// @expect WSL2002 @line 55
// @expect WSL2002 @line 58
// @expect WSL2002 @line 59
// @expect WSL2002 @line 60
// @expect WSL2002 @line 62
// @expect WSL2002 @line 63
// @expect WSL2002 @line 64
// @expect WSL2002 @line 65
// @expect WSL2002 @line 66
// @expect WSL2002 @line 67
// @expect WSL2002 @line 68
// @expect WSL2002 @line 69
// @expect WSL2002 @line 71
// @expect WSL2002 @line 72
// @expect WSL2002 @line 73
// @expect WSL2002 @line 74
// @expect WSL2002 @line 75
// @expect WSL2002 @line 76
// @expect WSL2002 @line 77
// @expect WSL2002 @line 79
// @expect WSL2002 @line 80
// @expect WSL2002 @line 81
// @expect WSL2002 @line 82
// @expect WSL2002 @line 84
// @expect WSL2002 @line 85
// @expect WSL2002 @line 87
// @expect WSL2002 @line 88
// @expect WSL2002 @line 90
// @expect WSL2002 @line 91
// @expect WSL2002 @line 95
type AB = "a" | "b";
const a: AB[] = ["a"];
const mixed: (string | number)[] = [1];
const nested: AB[][] = [a];
const strs: string[] = ["s"];
const ro: readonly string[] = a;
const yes = strs.length > 0;
interface Holder { xs: string[] }
class Box { xs: string[] = []; }
function push(xs: string[]): void { xs.push("z"); }
function rest(...xs: string[][]): void { xs[0]?.push("z"); }
function opt(xs: string[] = a): void { xs.push("z"); }
function give(): string[] { return a; }
// The two programs of WSL-T-0044.
const w: string[] = a;
w.push("z");
const wm: (string | number | boolean)[] = mixed;
wm.push(true);
// Every way a value flows.
push(a);
rest(a);
rest(...nested);
let v: string[] = [];
v = a;
const cond: string[] = yes ? a : strs;
const lit: string[][] = [["x"], a];
const spread: string[][] = [...nested];
const holder: Holder = { xs: a };
holder.xs = a;
new Box().xs = a;
const tuple: [string[], number] = [a, 1];
const map = new Map<string, string[]>();
map.set("k", a);
const dict: Record<string, string[]> = { a };
const [d0]: string[][] = [a];
const absent: string[] | undefined = yes ? a : undefined;
const chain: string[] | undefined = nested[0]?.sort();
const nullable: (string | undefined)[] = strs;
for (const xs of [a, strs]) xs.push("z");
// Arrays inside arrays, objects, tuples and maps, which readonly outside does not help.
const deep: string[][] = nested;
const deepRead: readonly string[][] = nested;
const copied: string[][] = nested.slice();
const joined = [["x"]].concat(nested);
const inObject: { xs: AB[] } = { xs: a };
const object: Holder = inObject;
const readHolder: { readonly xs: readonly string[] } = holder;
// Functions: what is passed to them and what they return.
const f: (xs: AB[]) => void = push;
const g: () => string[] = () => a;
const fs: (() => AB[])[] = [];
const gs: (() => string[])[] = fs;
nested.forEach((xs: string[]) => { xs.push("z"); });
// readonly is not a way round: the checker does not allow the way back, but
// for an assignment, whose value has the type of its right operand.
let r: readonly string[] = [];
const back: string[] = (r = strs);
console.log(d0, r, ro, cond, lit, spread, tuple, dict, absent, chain, nullable, deep, deepRead, copied, joined, object, readHolder, back);
f(a);
console.log(g(), gs.length);
