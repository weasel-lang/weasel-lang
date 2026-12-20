// WSL2004: the type any is denied, whether written or inferred. JSON.parse
// returns any; JSON.parse itself is also not supported yet (WSL2003).
// @expect WSL2004 @line 6
// @expect WSL2004 @line 7
// @expect WSL2003 @line 7
let written: any = 1;
const inferred = JSON.parse("[1, 2]");
console.log(written, inferred);
