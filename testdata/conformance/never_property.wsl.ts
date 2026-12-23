// A property narrowed to never, in a default clause that never runs, passed
// on and read (WSL-T-0026): code of the type never for a path as for a
// variable.
type Shape = { kind: "circle"; r: number } | { kind: "square"; side: number };
interface Box { shape: Shape; tag: string | undefined }

function assertNever(x: never): never {
    throw new Error("unexpected");
}
function area(b: Box): number {
    switch (b.shape.kind) {
        case "circle":
            return 3 * b.shape.r ** 2;
        case "square":
            return b.shape.side ** 2;
        default:
            return assertNever(b.shape);
    }
}
function describe(b: Box): string {
    if (b.tag === undefined) {
        return "none";
    } else if (typeof b.tag === "string") {
        return b.tag;
    }
    return assertNever(b.tag);
}
const boxes: Box[] = [{ shape: { kind: "circle", r: 2 }, tag: "c" }, { shape: { kind: "square", side: 3 }, tag: undefined }];
for (const b of boxes) {
    console.log(area(b), describe(b));
}
