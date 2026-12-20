// Object destructuring (WSL-T-0033): declarations, renaming, nesting,
// defaults, rest elements, parameters (arrow functions too), for…of, and
// assignments.
interface Point {
    x: number;
    y: number;
}
interface Box {
    tl: Point;
    br: Point;
    label?: string;
    weight?: number | null;
    tags: string[];
}
const box: Box = { tl: { x: 0, y: 1 }, br: { x: 5, y: 6 }, tags: ["a", "b"], weight: null };

// Declarations: renaming, nesting, defaults (applied to a missing or
// undefined property, not to null).
const { tl, br: { x: right, y: bottom }, label = "none", weight = 1 } = box;
console.log(tl, right, bottom, label, weight);
let { tl: { x: mx, y: my } } = box;
mx += 10;
my = mx * 2;
console.log(mx, my, box.tl);

// Rest elements: a new object of the remaining properties, in the
// source's order.
const { tl: _tl, ...withoutTl } = box;
console.log(withoutTl, withoutTl.br === box.br);
const labelled: Box = { label: "lbl", tags: [], br: { x: 1, y: 1 }, tl: { x: 2, y: 2 } };
const { tags, ...others } = labelled;
console.log(tags, others);
const { x: onlyX, ...onlyY } = box.br;
console.log(onlyX, onlyY);

// Parameters, with defaults and default parameter values.
function area({ tl: { x: x0, y: y0 }, br: { x: x1, y: y1 } }: Box): number {
    return (x1 - x0) * (y1 - y0);
}
console.log(area(box), area(labelled));
function describe({ label = "anonymous", tags: [firstTag = "-"] }: Box, { x, y }: Point = { x: -1, y: -1 }): string {
    return `${label} ${firstTag} ${x},${y}`;
}
console.log(describe(box), describe(labelled, { x: 3, y: 4 }));
const norm = ({ x, y }: Point): number => Math.sqrt(x * x + y * y);
const points: Point[] = [{ x: 3, y: 4 }, { x: 6, y: 8 }, { x: 0, y: 2 }];
console.log(points.map(norm), points.map(({ x }) => x), points.filter(({ y }) => y > 3));
points.forEach(({ x, y }, i) => console.log(i, x + y));

// for…of, with closures that capture each iteration's variables.
const fns: (() => number)[] = [];
for (const { x, y = 0 } of points) {
    fns.push(() => x * 10 + y);
}
console.log(fns.map((f) => f()));
interface Entry {
    key: string;
    value?: number;
}
const entries: Entry[] = [{ key: "a", value: 1 }, { key: "b" }];
for (const { key, value = -1 } of entries) {
    console.log(key, value);
}

// Assignments, to variables, properties and elements.
let px = 0;
let py = 0;
({ x: px, y: py } = points[1] ?? { x: 0, y: 0 });
console.log(px, py);
const target: Point = { x: 0, y: 0 };
const slots: number[] = [0, 0];
({ x: target.y, y: slots[1] } = { x: 7, y: 8 });
console.log(target, slots);
let restAfter: { y: number } = { y: 0 };
({ x: px, ...restAfter } = { x: 11, y: 12 });
console.log(px, restAfter);

// Walking a list by reassigning the destructured variable.
interface Link {
    v: number;
    next: Link | null;
}
let cursor: Link | null = { v: 1, next: { v: 2, next: { v: 3, next: null } } };
let total = 0;
let v = 0;
while (cursor) {
    ({ v, next: cursor } = cursor);
    total += v;
}
console.log(total);

// Destructured variables used by a function declared before them.
function late(): string {
    return lateLabel + lateTop;
}
const { label: lateLabel = "late", tl: { y: lateTop } } = box;
console.log(late());
