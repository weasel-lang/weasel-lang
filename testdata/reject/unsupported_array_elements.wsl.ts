// WSL2002 (WSL-A-0003 rule 5): arrays whose elements have different Go
// representations do not convert to each other, also where they are the
// values of an iterable or the results of a callback of Array.from. A new
// outer array does not help: the inner ones are shared.
// @expect WSL2002 @line 14
// @expect WSL2002 @line 15
// @expect WSL2002 @line 16
// @expect WSL2002 @line 17
// @expect WSL2002 @line 18
// @expect WSL2002 @line 19
// @expect WSL2002 @line 21
const m = new Map([["a", [1]]]);
const xs = [1, 2];
const direct: (number | undefined)[] = xs;
const spread: (number | null)[][] = [...m.values()];
const from: (number | null)[][] = Array.from(m.values());
const results: (number | null)[][] = Array.from(m, ([, v]) => v);
const values = new Set<(number | null)[]>(m.values());
const copy = new Map<string, (number | null)[]>(m);
interface P { x: number }
const shapes: P[] = Array.from(xs, (x) => { const q = { x, y: x }; return q; });
