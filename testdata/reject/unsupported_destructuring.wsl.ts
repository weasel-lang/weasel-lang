// Destructuring, object spread and optional chaining are supported
// (WSL-T-0033). What stays outside the subset around them is reported.
// @expect WSL2002 @line 24
// @expect WSL2002 @line 25
// @expect WSL2002 @line 27
// @expect WSL2002 @line 30
// @expect WSL2002 @line 31
// @expect WSL2002 @line 32
// @expect WSL2001 @line 33
// @expect WSL2002 @line 34
// @expect WSL2002 @line 38
// @expect WSL2002 @line 39
// @expect WSL2002 @line 43
// @expect WSL2002 @line 50
// @expect WSL2002 @line 51
// @expect WSL2001 @line 55
// @expect WSL2002 @line 61
interface Point { x: number; y: number }
const p: Point = { x: 1, y: 2 };
const key = "x";
const xs: number[] = [1, 2];

// Computed and quoted keys in patterns.
const { [key]: kx } = p;
const { "y": qy } = p;
let ax = 0;
({ [key]: ax } = p);

// Tuples, strings and other values that are not arrays or objects.
const [[t0, t1]] = [[1, 2]];
const [c0] = "ab";
const { length: len } = xs;
function pair(t: [number, string]): void {
    const [n, s] = t;
}

// Rest patterns, loop variables, nested rest in assignments.
function rest(...[r0]: number[]): void {}
for (let [i] = [0]; i === undefined; ) {}
const nested = { inner: p };
let ry = { y: 0 };
let rx = 0;
({ inner: { x: rx, ...ry } } = nested);

// A swap used as a value; spreading an array into an object (a spread
// with properties that the expected type lacks is rejected by rule 5, see
// unsupported_shape_assignment.wsl.ts).
let s1 = 1;
let s2 = 2;
const swapped = ([s1, s2] = [s2, s1]);
const fromArray = { ...xs };

// An optional call of a function without a result, used as a value.
let cb: (() => void) | undefined;
const r = cb?.();

// A chain on a variable that the checker has narrowed to a value that is
// not null or undefined, used where its value cannot be undefined.
let maybePoint: Point | undefined;
maybePoint = p;
const px = maybePoint?.x;

