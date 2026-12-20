// WSL2003: printing an error with console.log or console.error is not
// supported, since Node.js prints its stack trace; neither is its stack.
// Its message and name can be read but not written, and its other members
// (cause, toString) are not supported yet.
// @expect WSL2003 @line 13
// @expect WSL2003 @line 14
// @expect WSL2003 @line 15
// @expect WSL2003 @line 16
// @expect WSL2003 @line 17
// @expect WSL2003 @line 18
// @expect WSL2003 @line 18
const e = new TypeError("t");
console.log(e);
console.error("errors:", [e], e.message);
console.log(e.stack);
e.message = "changed";
e.name += "!";
console.log(e.toString(), e.cause);
