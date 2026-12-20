// Mixed unions of primitives are supported (WSL-T-0039); what stays outside
// the subset around them is reported: unions of a primitive with an object,
// an array, a function or an error, each named in its message (WSL2001);
// typeof in a type position (WSL2001); a caught value narrowed by typeof
// to a primitive, unary minus and a member call on a mixed value (WSL2002
// and WSL2003); and loose equality with a mixed value (WSL2009).
// @expect WSL2001 @line 15
// @expect WSL2001 @line 16
// @expect WSL2001 @line 17
// @expect WSL2001 @line 18
// @expect WSL2001 @line 19
interface User {
    name: string;
}
let a: string | User = "x";
let b: number | number[] = 1;
let c: string | (() => void) = "f";
let d: number | Error | undefined;
let e: typeof b = 1;

// @expect WSL2002 @line 25
try {
    console.log("try");
} catch (err) {
    if (typeof err === "string") console.log(err);
}
// @expect WSL2002 @line 31
// @expect WSL2003 @line 32
// @expect WSL2009 @line 33
function f(m: string | number): void {
    console.log(-m);
    console.log(m.toString());
    console.log(m == 1);
}
f(1);

