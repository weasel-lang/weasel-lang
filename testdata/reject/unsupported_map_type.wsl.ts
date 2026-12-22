// WSL2001: a type that has no Go representation yet, written in an
// annotation (WeakMap), or inferred (a union of a number and an array).
// @expect WSL2001 @line 5
// @expect WSL2001 @line 8
function count(m: WeakMap<object, number>): void {
    console.log("count");
}
function pick(b: boolean) {
    if (b) {
        return 1;
    }
    return [1];
}
