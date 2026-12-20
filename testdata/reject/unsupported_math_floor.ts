// WSL2003: library members other than console.log, console.error, and an
// array's .length and .push are not supported yet. The diagnostic names the
// member.
// @expect WSL2003 @line 5
console.log(Math.floor(2.5));
