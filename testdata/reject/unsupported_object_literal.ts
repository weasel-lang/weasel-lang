// Data shapes are supported: interfaces and type aliases with only
// properties, object type literals, and object literals with plain and
// shorthand properties. What stays outside the subset around them is
// reported.
// @expect WSL2002 @line 30
// @expect WSL2002 @line 31
// @expect WSL2002 @line 32
// @expect WSL2002 @line 33
// @expect WSL2002 @line 34
// @expect WSL2002 @line 34
// @expect WSL2002 @line 37
// @expect WSL2002 @line 38
// @expect WSL2002 @line 39
// @expect WSL2001 @line 40
// @expect WSL2001 @line 41
// @expect WSL2001 @line 42
// @expect WSL2002 @line 43
// @expect WSL2002 @line 44
// @expect WSL2001 @line 45
// @expect WSL2003 @line 49
// @expect WSL2002 @line 51
// @expect WSL2002 @line 51
// @expect WSL2002 @line 52
interface Point {
    x: number;
    y: number;
}
const p: Point = { x: 1, y: 2 };
const key = "x";
const spread = { ...p };
const method = { area() { return 0; } };
const getter = { get size() { return 1; } };
const computed = { [key]: 1 };
const quoted = { "x": 1, "y": 2 };

// Declarations outside the subset.
interface Box<T> { value: T }
interface Point3 extends Point { z: number }
interface Repo { get(): number }
interface Maybe { value?: number | undefined }
interface Empty {}
interface List { value: number; next: List | null }
type Pair<A> = { first: A; second: A };
interface Dict { [k: string]: number }
const empty = {};

// Printing an object waits for WSL-T-0032; objects of two shapes are never
// the same object; optional chaining waits for WSL-T-0033.
console.log(p);
const wide = { x: 1, y: 2, z: 3 };
console.log(p === wide, `${p}`);
const q = p?.x;
