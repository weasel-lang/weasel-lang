// Error values (WSL-T-0015): new Error, TypeError and RangeError with a
// message, none, or undefined; message and name; errors as variables,
// parameters, results, array elements and optional values; truthiness and
// identity; and an error in a template literal or a concatenation, which
// JavaScript converts with Error.prototype.toString. Nothing is thrown here:
// a function that throws for some arguments is called with others.

const plain = new Error("plain");
const typed: Error = new TypeError("typed");
const ranged: RangeError = new RangeError("ranged");
const blank = new Error();
let noMessage: string | undefined;
const fromUndefined = new TypeError(undefined);
const fromOptional = new RangeError(noMessage);
noMessage = "now set";
const fromSet = new Error(noMessage);

console.log(plain.message, plain.name, typed.message, typed.name, ranged.message, ranged.name);
console.log(`[${blank.message}] [${blank.name}] [${fromUndefined.message}] [${fromOptional.message}] ${fromSet.message}`);
console.log(`${plain} | ${typed} | ${blank} | ${fromUndefined}`, "and " + ranged, typed + "!");

// Errors as parameters and results, and in arrays.
function describeError(e: Error): string {
    return e.name + " (" + e.message + ")";
}
function make(kind: string, message: string): Error {
    if (kind === "type") {
        return new TypeError(message);
    }
    return kind === "range" ? new RangeError(message) : new Error(message);
}
const all: Error[] = [plain, typed, make("range", "made"), make("type", "also made"), make("other", "")];
all.push(new Error("pushed"));
for (const e of all) {
    console.log(describeError(e));
}
console.log(all.map((e) => e.name).join(","), all.filter((e) => e.message === "").length);
console.log(all.indexOf(typed), all.includes(blank), all.some((e) => e === plain));

// An error that may be undefined or null.
let last: Error | undefined;
console.log(last === undefined, last ? "set" : "unset");
last = all[all.length - 1];
if (last) {
    console.log("last:", last.message);
}
let maybe: TypeError | null = all.length > 100 ? new TypeError("big") : null;
console.log(maybe === null, maybe !== null && maybe.message === "x");
maybe = new TypeError("x");
console.log(maybe === null, maybe !== null && maybe.message === "x");
const pick = (b: boolean) => (b ? new TypeError("t") : new RangeError("r"));
console.log(pick(true).name, pick(false).name, pick(true) === pick(true));

// Identity: each new Error is a new object.
const same = plain;
console.log(same === plain, new Error("plain") === plain, typed !== ranged);

// A function that throws for some inputs: a case clause that ends in a
// throw does not fall through, and a function whose end only throws needs
// no return.
function classify(n: number): string {
    switch (n) {
        case 0:
            return "zero";
        case -1:
            throw new RangeError("minus one");
        case 1:
            return "one";
        default:
            if (n > 100) {
                throw new RangeError("too big");
            }
            return "some";
    }
}
function mustBePositive(n: number): number {
    if (n > 0) {
        return n;
    }
    throw new RangeError(`${n} is not positive`);
}
console.log(classify(0), classify(1), classify(7), mustBePositive(3));
