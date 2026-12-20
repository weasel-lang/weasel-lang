// WSL2002: a switch on a value that is not a number, a string or a boolean,
// a case whose representation differs from the value's (undefined, or a
// value that may be undefined), and a function declared directly in a case
// clause are not supported yet.
// @expect WSL2002 @line 13
// @expect WSL2002 @line 19
// @expect WSL2002 @line 20
// @expect WSL2002 @line 26
const xs: number[] = [1, 2];
let o: number | undefined;
function setO(): void { o = 1; }
setO();
switch (xs) {
    default:
        console.log("array");
}
const n: number = 1;
switch (n) {
    case o:
    case undefined:
        console.log("undefined");
        break;
}
switch (n) {
    case 1:
        function hello(): void {
            console.log("hello");
        }
        hello();
}
