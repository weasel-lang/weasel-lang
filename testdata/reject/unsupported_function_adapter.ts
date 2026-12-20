// WSL2002: a function whose Go type differs from the function type it is
// assigned to (here: it returns a number where a void result is expected)
// would need an adapter, which lowering does not generate yet. (An arrow
// function written in place gets the expected type directly.)
// @expect WSL2002 @line 9
function increment(x: number): number {
    return x + 1;
}
const f: (x: number) => void = increment;
f(1);
