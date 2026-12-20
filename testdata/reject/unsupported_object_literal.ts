// WSL2002: object literals are not supported yet. The variable's type, which
// comes from the rejected literal, is not reported again.
// @expect WSL2002 @line 4
const point = { x: 1, y: 2 };
