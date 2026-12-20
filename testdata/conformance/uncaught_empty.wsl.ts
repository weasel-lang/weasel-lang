// Uncaught errors with an empty message print only the name: here a
// RangeError created without a message, thrown from a nested function,
// after an Error with an empty message was created and printed.

const quiet = new Error("");
console.log(`[${quiet}] [${quiet.message}]`);
function check(xs: number[]): void {
    if (xs.length === 0) {
        throw new RangeError();
    }
    console.log("checked", xs.length);
}
check([1, 2]);
check([]);
console.log("not reached");
