// Nested shapes, arrays of shapes, and shapes that may be undefined or
// null.

type Point = { x: number; y: number };
type Segment = { from: Point; to: Point; label: string };
interface Drawing {
    segments: Segment[];
    origin: { x: number; y: number };
    selected: Segment | undefined;
    hover: Point | null;
}

const d: Drawing = {
    segments: [
        { from: { x: 0, y: 0 }, to: { x: 3, y: 4 }, label: "a" },
        { from: { x: 1, y: 1 }, to: { x: 1, y: 5 }, label: "b" },
    ],
    origin: { x: 10, y: 20 },
    selected: undefined,
    hover: null,
};

function size(s: Segment): number {
    const dx = s.to.x - s.from.x;
    const dy = s.to.y - s.from.y;
    return Math.sqrt(dx * dx + dy * dy);
}

for (const s of d.segments) {
    console.log(s.label, size(s), s.from.x + d.origin.x, s.to.y + d.origin.y);
}
console.log(d.segments.length, d.selected === undefined, d.hover === null);

// Writes through nested properties and array elements.
d.origin.x += 5;
const first = d.segments[0];
if (first !== undefined) {
    first.to.x = 6;
}
const second = d.segments[1];
if (second !== undefined) {
    second.from.y = -1;
    second.label += "!";
    d.selected = second;
}
for (const s of d.segments) {
    console.log(s.label, s.to.x, s.from.y, s === d.selected);
}
console.log(d.origin.x);

// A shape that may be undefined or null, tested and narrowed.
function pick(ss: Segment[], label: string): Segment | undefined {
    for (const s of ss) {
        if (s.label === label) return s;
    }
    return undefined;
}
const found = pick(d.segments, "a");
const missing = pick(d.segments, "zzz");
console.log(found !== undefined, missing === undefined, found === d.segments[0]);
if (found) {
    console.log("found", found.label, size(found));
}
if (!missing) {
    console.log("missing");
}
d.hover = d.origin;
if (d.hover !== null) {
    d.hover.y++;
    console.log(d.hover.x, d.hover.y, d.origin.y, d.hover === d.origin);
}
d.hover = null;
console.log(d.hover === null, (d.hover ?? d.origin) === d.origin);
const sel = d.selected ?? d.segments[0];
console.log(sel === second, sel !== undefined ? sel.label : "none");

// Arrays of shapes with the array methods.
const pts: Point[] = [{ x: 3, y: 1 }, { x: 1, y: 2 }, { x: 2, y: 3 }];
pts.push({ x: 0, y: 9 });
const xs = pts.map((p) => p.x);
console.log(xs.join(","), pts.filter((p) => p.x > 1).length);
pts.sort((a, b) => a.x - b.x);
console.log(pts.map((p) => p.x + ":" + p.y).join(" "));
const far = pts.find((p) => p.y > 5);
const third = pts[2];
console.log(far !== undefined ? far.x : -1, third !== undefined && pts.indexOf(third) === 2, pts.indexOf(d.origin));
console.log(pts.includes(d.origin), pts.some((p) => p === pts[0]));
const total = pts.reduce((acc, p) => acc + p.x * p.y, 0);
console.log(total);

// An array of arrays of shapes, and a shape holding an array of shapes.
const grid: Point[][] = [[{ x: 0, y: 0 }], []];
const row = grid[1];
if (row !== undefined) {
    row.push({ x: 1, y: 1 }, { x: 2, y: 2 });
}
for (const r of grid) {
    console.log(r.length, r.map((p) => p.x).join("/"));
}
const path = { name: "p", points: grid[1] ?? [] };
path.points.push({ x: 7, y: 7 });
console.log(path.points.length, path.points === grid[1]);

// Truthiness of shapes that may be undefined or null: truthy exactly when
// present, in conditions, with '!', '?:' and loops, and as the operands
// that '&&' and '||' return.
type Opt = { a: string };
function get(n: number): Opt | undefined {
    return n > 0 ? { a: "u" + n } : undefined;
}
function getNull(n: number): Opt | null {
    return n > 0 ? { a: "n" + n } : null;
}
function either(n: number): Opt | null | undefined {
    if (n === 0) return null;
    if (n === 1) return undefined;
    return { a: "e" + n };
}
const fallbackOpt: Opt = { a: "fallback" };
for (let i = 0; i < 3; i++) {
    const m = get(i);
    const k = getNull(i);
    const e = either(i);
    if (m) console.log("m", m.a);
    if (!k) console.log("no k");
    console.log(m ? m.a : "none", k ? k.a : "none", e ? e.a : "none", !e);
    console.log(m && m.a, (m || fallbackOpt).a, (k || fallbackOpt).a, (e || fallbackOpt).a, (m && k) === k);
    if (m && k) console.log("both", m.a, k.a);
    if (!m || !k) console.log("not both");
    let w = e;
    while (w) {
        console.log("w", w.a);
        w = undefined;
    }
}
