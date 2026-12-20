// An uncaught object of a subclass of a subclass of TypeError
// (WSL-T-0036), without fields and with an empty message: the class's name
// contains the inherited name "TypeError", so Node.js reports just
// "StrictTypeError".

class BadTypeError extends TypeError {}

class StrictTypeError extends BadTypeError {}

function expectNumber(kind: string): void {
    if (kind !== "number") {
        throw new StrictTypeError();
    }
}

expectNumber("number");
console.log("checked", `[${new StrictTypeError()}]`, new BadTypeError("b").name);
expectNumber("string");
