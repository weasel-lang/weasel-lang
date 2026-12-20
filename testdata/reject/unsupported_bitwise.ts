// WSL2002: the binary bitwise operators are not supported yet (unary '~' is).
// @expect WSL2002 @line 5
// @expect WSL2002 @line 6
let flags = 6;
const low = flags & 1;
flags |= 8;
console.log(low, ~flags);
