// Destructuring, object spread and optional chaining (WSL-T-0033).
interface Point {
    x: number;
    y: number;
    label?: string;
}
interface Path {
    points: Point[];
    next?: Path;
}
const start: Point = { x: 0, y: 0 };
const path: Path = { points: [start, { x: 3, y: 4 }] };

const { x, y, label = "origin" } = start;
const [first, ...others] = path.points;
console.log(x, y, label, first, others);

function shift({ x, y, ...rest }: Point, dx: number): Point {
    return { ...rest, x: x + dx, y };
}
const moved = shift(start, 2);
console.log(moved, { ...moved, label: "moved" });

console.log(path.next?.points.length, path.points[1]?.label?.trim());
let a = 1;
let b = 2;
[a, b] = [b, a];
console.log(a, b);
