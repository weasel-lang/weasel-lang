// WSL2002: with target ES2020, tsc gives class fields its older semantics
// (assignments in the constructor, no field without an initializer), unless
// useDefineForClassFields is set: weasel-ts lowers JavaScript's own.
// @expect WSL2002 @line 5
export class Point {
    x = 1;
    y: number | undefined;
}
