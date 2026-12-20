// Unions of object types that weasel-ts cannot represent or lower
// (WSL-T-0038): discriminants of different types, or with the same value
// in two members (WSL2001); reading a property whose types in the members
// mix a primitive and an array, assigning a property through the union, reading a
// method without calling it, 'in' where no member has the property, 'in'
// on classes, and instanceof with a class unrelated to the members
// (WSL2002).
// @expect WSL2001 @line 13
// @expect WSL2001 @line 17
type A = { kind: "a"; x: number };
type B = { kind: 1; y: number };
// Members disagree on the type of 'kind'.
type AB = A | B;
type P = { kind: "p"; x: number };
type Q = { kind: "p"; y: string };
// Both members have kind "p".
type PQ = P | Q;

type R = { kind: "r"; v: number };
type S = { kind: "s"; v: string[] };
type RS = R | S;
// @expect WSL2002 @line 24
function value(rs: RS) {
    return rs.v;
}
// @expect WSL2002 @line 28
function rename(rs: RS) {
    rs.kind = "r";
}
type X = { a: number };
type Y = { b: string };
// @expect WSL2002 @line 34
function hasC(xy: X | Y): boolean {
    return "c" in xy;
}
class K {
    k = 1;
    m(): number { return 1; }
}
class L {
    l = 2;
    m(): number { return 2; }
}
class Other {}
// @expect WSL2002 @line 47
function hasK(kl: K | L): boolean {
    return "k" in kl;
}
// @expect WSL2002 @line 51
function method(kl: K | L) {
    const f = kl.m;
    return f;
}
// @expect WSL2002 @line 56
function other(kl: K | L): boolean {
    return kl instanceof Other;
}
