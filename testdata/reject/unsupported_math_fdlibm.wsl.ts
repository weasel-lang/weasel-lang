// WSL2003: the Math functions that V8 computes with its own port of fdlibm
// (sin, cos, exp, log, cbrt, …) need an exact port of V8's fdlibm: Go's math
// package gives other results in the last bit for some arguments. Math
// members that are not fdlibm functions but are not supported yet (fround,
// imul, clz32) are reported too. The exactly reproducible ones (floor, round,
// sqrt, min, …) are supported.
// @expect WSL2003 @line 13
// @expect WSL2003 @line 13
// @expect WSL2003 @line 14
// @expect WSL2003 @line 14
// @expect WSL2003 @line 15
const x = 2.5;
console.log(Math.sin(x), Math.floor(x), Math.cbrt(x), Math.round(x));
console.log(Math.log(x), Math.sqrt(x), Math.exp(x), Math.max(x, 1));
console.log(Math.fround(x), Math.PI);
