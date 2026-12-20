// Both lowerings of a try statement: rt.Try when no return, break or
// continue leaves the try or catch block, and rt.TryC with completion codes
// and a dispatch after it when one does.
export function firstNegative(xs: number[]): number | undefined {
    for (const x of xs) {
        try {
            if (x < 0) {
                return x;
            }
            if (x === 0) {
                continue;
            }
            if (x > 100) {
                break;
            }
            console.log("checked", x);
        } finally {
            console.log("finally", x);
        }
    }
    return undefined;
}

export function parse(s: string): number {
    let n = 0;
    try {
        if (s === "") {
            throw new RangeError("empty");
        }
        n = 1;
    } catch (e) {
        if (e instanceof RangeError) {
            console.log(e.message);
        }
    }
    return n;
}

console.log(firstNegative([1, 0, -2, 3]), parse(""));
