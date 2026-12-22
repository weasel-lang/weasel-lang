// A tuple cannot become an array, nor a tuple of another structure: the
// target would need a copy, which loses the identity (WSL-A-0003 rule 5).
// @expect WSL2002 @line 40
type Pair = [number, number];
interface Holder { xs: readonly number[] }
interface Named { p: Pair }
const t: Pair = [1, 2];
const ts: Pair[] = [t];

// A tuple to an array: variables, assignments, arguments, returns,
// properties, elements, defaults and arrays of tuples.
const xs: number[] = t;
let ys: readonly number[] = [];
ys = t;
function take(ns: readonly number[]): number { return ns.length; }
take(t);
function give(): readonly number[] { return t; }
const h: Holder = { xs: t };
h.xs = t;
const nested: number[][] = [[1], t];
const inTuple: [number[], number] = [t, 1];
const all: number[][] = ts;
const named: Named = { p: t };
const { p } = named;
const viaProp: number[] = named.p;
const viaCond: readonly number[] = take([1]) > 0 ? t : [1];
const callback: number[][] = [1].map(() => t);

// Tuples of other structures: literal types and wider elements.
type Dir = ["up" | "down", number];
type Wide = [string, number];
const d: Dir = ["up", 1];
const w: Wide = d;
const maybe: readonly [number | undefined, number] = t;
const consts = [1, 2] as const;
const widened: readonly [number, number] = consts;

// A nested pattern whose default is an array where the value is a tuple.
const outer: [Pair | undefined, number] = [undefined, 1];
const [[first] = [1, 2, 3], second] = outer;
