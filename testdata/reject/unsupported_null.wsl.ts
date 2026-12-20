// null is supported in T | null and T | null | undefined; what stays outside
// the subset around it is reported.
// @expect WSL2001 @line 13
// @expect WSL2009 @line 15
// @expect WSL2009 @line 16
// @expect WSL2002 @line 17
// @expect WSL2002 @line 18
// @expect WSL2002 @line 19
// @expect WSL2002 @line 20
function get(): number | null {
    return null;
}
let onlyNull: null = null;
const n = get();
console.log(n == 0);
console.log(n != undefined);
console.log(`${n}`);
console.log(n === get() ? "same" : "different", n === (get() !== null ? "x" : null));
switch (n) { default: }
console.log(n !== null ? n ?? 1 : 0);
