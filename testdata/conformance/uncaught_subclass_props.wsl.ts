// The fields of an uncaught object of a subclass of RangeError
// (WSL-T-0036) as Node.js lists them after the stack trace: nested objects
// to depth 5, arrays in columns, long and multi-line strings, null,
// undefined and a missing optional field, a nested object of a class,
// private fields left out. The name is changed in the subclass; the error
// leaves a try statement whose finally block prints first.

class Point {
    #id = 7;
    constructor(public x: number, public y: number) {}
}

interface Limits {
    low: number;
    high: number;
    note?: string;
}

class OutOfRange extends RangeError {
    limits: Limits = { low: 0, high: 10 };
    nested = { a: { b: { c: { d: { e: { f: 1 } } } } } };
    samples = [1.5, 22, 333, 4444, 55555, 666666, 7777777, 1, 2, 3];
    text = "first line\nsecond line";
    long = "y".repeat(90);
    at: Point = new Point(1, 2);
    none: string | null = null;
    unset: number | undefined = undefined;
    later?: number;
    #secret = "hidden";
}

class Overflow extends OutOfRange {
    constructor(public value: number) {
        super(`${value} is too large`);
        this.name = "Overflow";
        this.limits.note = "inclusive";
    }
}

try {
    console.log("checking");
    throw new Overflow(99);
} finally {
    console.log("finally");
}
