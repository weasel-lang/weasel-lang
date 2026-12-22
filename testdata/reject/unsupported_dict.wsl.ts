// Dictionaries (WSL-T-0048) and what of them is not supported: other key
// types, properties beside the index signature, Record with literal keys,
// constant keys that name a member of Object.prototype, delete, for…in
// on anything else, and Object functions (see unsupported_object_funcs).
// @expect WSL2001 @line 40
// @expect WSL2001 @line 41
// @expect WSL2001 @line 42
// @expect WSL2001 @line 43
// @expect WSL2001 @line 44
// @expect WSL2001 @line 45
// @expect WSL2001 @line 46
// @expect WSL2001 @line 47
// @expect WSL2004 @line 48
// @expect WSL2001 @line 49
// @expect WSL2001 @line 50
// @expect WSL2001 @line 51
// @expect WSL2001 @line 52
// @expect WSL2002 @line 61
// @expect WSL2002 @line 61
// @expect WSL2002 @line 62
// @expect WSL2002 @line 63
// @expect WSL2002 @line 66
// @expect WSL2002 @line 67
// @expect WSL2002 @line 68
// @expect WSL2002 @line 71
// @expect WSL2002 @line 72
// @expect WSL2002 @line 73
// @expect WSL2002 @line 74
// @expect WSL2002 @line 77
// @expect WSL2002 @line 78
// @expect WSL2002 @line 79
// @expect WSL2002 @line 80
// @expect WSL2002 @line 82
// @expect WSL2002 @line 85
// @expect WSL2002 @line 86
// @expect WSL2002 @line 87
// @expect WSL2002 @line 88
// @expect WSL2003 @line 89
// @expect WSL2003 @line 90
interface ByNumber { [i: number]: string }
type RecordByNumber = Record<number, string>;
type RecordBySymbol = Record<symbol, string>;
type RecordByTemplate = Record<`a${string}`, string>;
type RecordByEither = Record<string | number, number>;
type RecordByLiteral = Record<"a" | "b", number>;
interface WithProperty { [k: string]: number; a: number }
interface WithMethod { [k: string]: () => void; run(): void }
type OfAny = Record<string, any>;
type OfUnknown = Record<string, unknown>;
interface OfItself { [k: string]: OfItself }
type Either = Record<string, number> | string;
type EitherObject = Record<string, number> | { x: number };
type Dict = Record<string, number>;
type Shape = { a: number };

const d: Dict = { a: 1 };
const shape: Shape = { a: 1 };
const names: string[] = ["a"];

// Keys that every object inherits.
console.log(d["toString"], d.constructor);
d["__proto__"] = 1;
const e: Dict = { __proto__: 1 };

// Literals and spread.
const f: Dict = { get a() { return 1; } };
const g: Dict = { ...shape };
const h: Shape = { a: 1, ...d };

// Assignments and patterns.
d.a ||= 1;
d.a &&= 2;
const { a } = d;
const { ...rest } = d;

// delete, for…in.
delete names[0];
delete d?.a;
for (const k in shape) { console.log(k); }
for (const k in names) { console.log(k); }
let k2 = "";
for (k2 in d) { console.log(k2); }

// Conditions, comparisons, conversions and members.
if (d) { console.log(1); }
console.log(d === shape);
console.log(`${d}`);
console.log(d.hasOwnProperty("a"));
console.log(Object.hasOwn(d, "a"));
console.log(Object.assign(d, d));
