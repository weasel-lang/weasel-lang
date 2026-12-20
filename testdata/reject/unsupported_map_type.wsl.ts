// WSL2001: a type that has no Go representation yet, written in an
// annotation (Map), or inferred (a union of a number and an array).
// @expect WSL2001 @line 5
// @expect WSL2001 @line 8
function count(m: Map<string, number>): void {
    console.log("count");
}
function pick(b: boolean) {
    if (b) {
        return 1;
    }
    return [1];
}
