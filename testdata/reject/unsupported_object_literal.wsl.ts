// Data shapes and behavioural interfaces are supported: interfaces and
// type aliases (recursive ones included), object type literals, and object
// literals with plain and shorthand properties and methods. What stays
// outside the subset around them is reported.
// @expect WSL2002 @line 29
// @expect WSL2002 @line 30
// @expect WSL2002 @line 31
// @expect WSL2002 @line 32
// @expect WSL2002 @line 32
// @expect WSL2002 @line 35
// @expect WSL2002 @line 36
// @expect WSL2002 @line 37
// @expect WSL2001 @line 38
// @expect WSL2001 @line 39
// @expect WSL2001 @line 40
// @expect WSL2002 @line 41
// @expect WSL2001 @line 42
// @expect WSL2001 @line 43
// @expect WSL2003 @line 47
// @expect WSL2002 @line 49
// @expect WSL2002 @line 49
// @expect WSL2002 @line 50
interface Point {
    x: number;
    y: number;
}
const p: Point = { x: 1, y: 2 };
const key = "x";
const method = { area() { return this; } };
const getter = { get size() { return 1; } };
const computed = { [key]: 1 };
const quoted = { "x": 1, "y": 2 };

// Declarations outside the subset.
interface Box<T> { value: T }
interface Point3 extends Box<number> { z: number }
interface Repo { get?(): number }
interface Maybe { value?: number | undefined }
interface Empty {}
type Nest = Nest[];
type Pair<A> = { first: A; second: A };
interface Dict { [k: string]: number; a: number }
const empty = {};

// Printing an object holding a function; objects of two shapes are never
// the same object; __proto__.
console.log({ p, f: () => 0 });
const wide = { x: 1, y: 2, z: 3 };
console.log(p === wide, `${p}`);
const proto = { __proto__: p };
