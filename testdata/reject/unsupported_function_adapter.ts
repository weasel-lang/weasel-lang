// WSL2002: a function whose Go type differs from the function type it is
// assigned to gets an adapter where that is possible (fewer or optional
// parameters, a result where none is expected, a rest parameter). These
// cannot be adapted: an array of numbers cannot become an array of
// number | undefined without copying it, which would lose its identity, and
// an expected rest parameter cannot fill required parameters.
// @expect WSL2002 @line 15
// @expect WSL2002 @line 19
function total(xs: (number | undefined)[]): number {
    return xs.length;
}
function first(a: number, b?: number): number {
    return a;
}
const f: (xs: number[]) => number = total;
f([1]);
// TypeScript allows this, but a call with no argument would leave 'a'
// undefined.
const g: (...xs: number[]) => number = first;
g(1);
