// Rule 5 of WSL-A-0003 for dictionaries (WSL-T-0048): a dictionary is not a
// data shape, and dictionaries with different types of values are kept apart.
// @expect WSL2002 @line 21
// @expect WSL2002 @line 22
// @expect WSL2002 @line 23
// @expect WSL2002 @line 24
// @expect WSL2002 @line 25
// @expect WSL2002 @line 26
// @expect WSL2002 @line 27
// @expect WSL2002 @line 28
// @expect WSL2002 @line 29
// @expect WSL2002 @line 30
type Shape = { a: number };
interface Loose { a?: number }
type Dict = Record<string, number>;

const d: Dict = { a: 1 };
const shape: Shape = { a: 1 };
const lits: Record<string, "a" | "b"> = { x: "a" };
const f = (x: Dict): number => x.a ?? 0;
const toDict: Dict = shape;
const toShape: Loose = d;
const wider: Record<string, number | string> = d;
const withUndefined: Record<string, number | undefined>[] = [d];
const strings: Record<string, string> = lits;
const nested: Record<string, Dict> = { a: shape };
const list: Dict[] = [shape];
console.log(f(shape));
const back = (): Dict => shape;
nested.b = shape;
