// Mixed unions of primitives (WSL-T-0039) in arrays, objects and classes,
// printed as Node.js prints them: mixed arrays on one line and grouped in
// columns (numbers aligned to the right only where every entry is a
// number), the format specifiers, nested arrays, data shapes with mixed
// properties (optional ones too, added later), and class fields; array
// methods on mixed elements (search with ===, sort by string, join, pop,
// find, map, filter), destructuring with defaults, rest parameters and
// spread.

const small: (string | number | boolean | undefined | null)[] = [1, "a", true, undefined, null];
console.log(small, [small, small]);
const many: (string | number)[] = [1, 2, 3, "four", 5, 6, 7, 8, "nine", 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27];
console.log(many);
const grid: (string | number)[] = [];
for (let i = 0; i < 30; i++) grid.push(i % 7 === 0 ? String(i) : i * 3);
console.log(grid);
const numeric: (number | boolean)[] = [1, 22, 333, 4444, 5, 66, 777, 8, 99, 1000, 1, 2, 3];
console.log(numeric);
const withBool: (number | boolean)[] = [1, 22, 333, 4444, 5, 66, 777, 8, 99, 1000, 1, 2, true];
console.log(withBool);
console.log("%s %d %i %j %o", grid[0], grid[1], many[3], numeric, ["a", 1]);
const nested: (string | number)[][] = [[1, "a"], ["b", 2]];
console.log(nested);

interface Cell {
    id: number;
    value: string | number | null;
    note?: string | boolean;
}
const cells: Cell[] = [{ id: 1, value: 3 }, { id: 2, value: "x", note: true }, { note: "n", id: 3, value: null }];
console.log(cells);
for (const c of cells) {
    if (c.note !== undefined) c.note = typeof c.note;
    else c.note = false;
    c.value = c.value === null ? "nil" : c.value;
}
const fresh: Cell = { id: 4, value: 1 };
const c0 = cells[0];
console.log(cells, "note" in fresh, c0 !== undefined && "note" in c0);
const found = cells.find((c) => c.value === "x");
console.log(found?.value, cells.map((c) => c.value), cells.map((c) => c.note));
const { value = "none", note = "unset" } = cells[0] ?? { id: 0, value: null };
console.log(value, note);

class Box {
    v: string | number;
    opt?: boolean | number;
    constructor(v: string | number) {
        this.v = v;
    }
    show(): string {
        if (typeof this.v === "string") return "s:" + this.v.trim();
        return "n:" + this.v.toFixed(1);
    }
}
const boxes = [new Box(" a "), new Box(2)];
for (const b of boxes) {
    if (typeof b.v === "number") b.opt = b.v > 1;
    console.log(b.show(), b, typeof b.opt);
}

const vals: (string | number | undefined)[] = [3, "b", undefined, 1, "a", undefined, 2, "10", 10];
console.log([...vals].sort(), vals.join("-"), vals.indexOf("a"), vals.indexOf(undefined), vals.includes(10), vals.lastIndexOf(undefined));
console.log(vals.pop(), vals.shift(), vals.at(-1), vals.length, vals.find((v) => typeof v === "string"));
console.log([10, 9, "1", true, false, "z", null].sort(), [0 / 0, "NaN"].includes(0 / 0), [0 / 0, "x"].indexOf(0 / 0));
const mapped = vals.map((e) => (typeof e === "number" ? e * 10 : e === undefined ? null : e + "!"));
console.log(mapped, mapped.filter((e) => typeof e === "number"));
const sorted = [3, "b", 1, "a"].sort((p, q) => String(p) < String(q) ? -1 : 1);
console.log(sorted);

const [p, q = "q", r, s = "s"] = many;
console.log(p, q, r, s);
function count(...args: (string | number | boolean)[]): string {
    return args.length + ": " + args.join(" ");
}
console.log(count(1, "a", true), count(...many), ...small);
