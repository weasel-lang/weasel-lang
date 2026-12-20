// tsc's own errors stop the build too.
// @expect TS2322 @line 3
const s: string = 42;
console.log(s);
