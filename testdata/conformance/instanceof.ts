// instanceof with Error, TypeError and RangeError (WSL-T-0016): the
// hierarchy (a TypeError is an Error, not the other way round), and the
// narrowing of a catch binding, of type unknown, that makes message and
// name readable: in if and else-if chains, after an early throw on
// !(e instanceof Error), in && and ?:, through a boolean kept in a
// constant, and in a closure inside the narrowed branch. Also instanceof on
// a value of an error type, which may be undefined.

const samples: Error[] = [new Error("e"), new TypeError("t"), new RangeError("r")];
for (const s of samples) {
    console.log(s.name, s instanceof Error, s instanceof TypeError, s instanceof RangeError);
}

function classify(e: Error | undefined): string {
    if (e instanceof RangeError) {
        return "range " + e.message;
    } else if (e instanceof TypeError) {
        return "type " + e.message;
    } else if (e instanceof Error) {
        return "plain " + e.message;
    }
    return "none";
}
console.log(classify(samples[0]), "|", classify(samples[1]), "|", classify(samples[2]), "|", classify(undefined));
const maybe: TypeError | undefined = samples.length > 5 ? new TypeError("x") : undefined;
console.log(maybe instanceof Error, maybe instanceof TypeError);

function thrower(kind: number): void {
    if (kind === 0) {
        throw new Error("zero");
    }
    if (kind === 1) {
        throw new TypeError("one");
    }
    throw new RangeError("two");
}

function describeError(e: Error): string {
    return `${e.name}<${e.message}>`;
}

const caught: Error[] = [];
for (let kind = 0; kind < 3; kind++) {
    try {
        thrower(kind);
    } catch (e: unknown) {
        // An else-if chain, most specific first.
        if (e instanceof TypeError) {
            console.log("chain: TypeError", e.message);
        } else if (e instanceof RangeError) {
            console.log("chain: RangeError", e.message);
        } else if (e instanceof Error) {
            console.log("chain: Error", e.message);
        }

        // && and ?: narrow their right operand.
        const isOne = e instanceof TypeError && e.message === "one";
        const label = e instanceof RangeError ? "range:" + e.name : "not a RangeError";
        console.log(isOne, label);

        // A boolean kept in a constant narrows where it is tested.
        const isError = e instanceof Error;
        if (isError) {
            console.log("aliased:", e.message);
        }

        // After an early exit, the rest of the block sees an Error: passed
        // on, stored, captured by a closure, and in a template literal.
        if (!(e instanceof Error)) {
            throw e;
        }
        caught.push(e);
        const later = (): string => e.name + "/" + e.message;
        console.log(describeError(e), later(), `${e}`, "is " + e);
    }
}
console.log(caught.map((c) => c.name).join(","), caught.every((c) => c instanceof Error));
