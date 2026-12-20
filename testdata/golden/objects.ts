// Data shapes: one struct per structure, named after the first declaration
// that names it (Point; the inline type and the alias share it), object
// literals in their written order, an optional property, Rule 0 on
// property reads, and compound assignments on fields.
interface Point {
    x: number;
    y: number;
}
type Same = { y: number; x: number };
interface Labelled {
    at: Point;
    label?: string;
}

function mid(a: Same, b: { x: number; y: number }): Point {
    return { y: (a.y + b.y) / 2, x: (a.x + b.x) / 2 };
}

const l: Labelled = { at: mid({ x: 0, y: 0 }, { x: 4, y: 2 }) };
l.at.x += 1;
l.at.y++;
if (l.label === undefined) {
    l.label = "mid";
}
console.log(l.label, l.at.x, l.at.y);
