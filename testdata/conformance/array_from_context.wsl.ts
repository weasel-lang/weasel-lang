// Array.from in a context whose element type is wider than the one tsc
// infers from the callback or the operand: the new array is of the expected
// type.
const a: number[][] = Array.from({ length: 2 }, () => { return []; });
const b: number[][] = Array.from({ length: 2 }, (_, i) => { if (i === 0) return []; return [i]; });
function f(xs: string[][]): number { return xs.length; }
console.log(f(Array.from("ab", () => [])), a, b);
class G { cells: number[][] = Array.from({ length: 2 }, () => []); }
const g = new G(); g.cells[0]?.push(3); console.log(g);
const ms: Map<string, number>[] = Array.from({ length: 2 }, () => new Map<string, number>());
console.log(ms);
const nested: number[][][] = Array.from({ length: 2 }, () => Array.from({ length: 1 }, (): number[] => []));
nested[0]?.[0]?.push(1);
console.log(nested);
const deep: number[][][] = Array.from([1,2], (x) => ([[], []]));
deep[0]?.[1]?.push(7);
console.log(deep);
const gs: ((x: number) => number)[] = Array.from([() => 1, () => 2]);
console.log(gs.map((h) => h(1)));
class A { a = 1; }
class B extends A { b = 2; }
const bs = [new B()];
const as: A[] = Array.from(bs);
const made: A[] = Array.from({ length: 2 }, () => new B());
const same: A[] = Array.from(bs, (x) => x);
console.log(as, made, same, as[0] === bs[0]);
const counts = new Map<string, number>([["a", 1]]);
const wide: [string, number | null][] = Array.from(counts);
const mapped: [string, number | null][] = Array.from(counts, ([k, v]) => [k, v]);
console.log(wide, mapped);
const rows: (number | null)[][] = Array.from([1, 2], (x) => Array.from([x], (y) => y + 1));
rows[0]?.push(null);
console.log(rows);
const c = counts.size > 0;
const branch: (number | undefined)[] = c ? Array.from([1]) : [undefined];
console.log(branch);
