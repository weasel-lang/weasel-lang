// A mixed union of primitives (a Go any holding a float64, a string or a
// bool, nil for undefined and rt.Null for null), narrowed by typeof in an
// if and in a switch (rt.TypeOf, then rt.Unbox at each narrowed reference),
// compared with === (Go's == on any), tested for truthiness, converted to a
// string, and stored in an array.
type Cell = string | number | boolean | null | undefined;

function label(c: Cell): string {
    if (typeof c === "string") {
        return c.trim();
    }
    if (c === null || c === undefined) {
        return "-";
    }
    return `${c}`;
}

function weight(c: Cell): number {
    switch (typeof c) {
        case "number":
            return c * 2;
        case "string":
            return c === "" ? 0 : 1;
        case "boolean":
            return c ? 1 : 0;
        default:
            return -1;
    }
}

const cells: Cell[] = [1.5, " a ", true, null, undefined, ""];
for (const c of cells) {
    console.log(label(c), weight(c), typeof c, c === 1.5, c ? "truthy" : "falsy");
}
console.log(cells);
