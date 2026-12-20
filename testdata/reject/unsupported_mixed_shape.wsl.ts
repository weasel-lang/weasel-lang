// The members of a mixed union of primitives are part of a data shape's
// structure (WSL-T-0039): an object is never seen through a type that
// leaves out a member it may hold, so an object of { v: string | number }
// where { v: string | number | boolean } is expected is rejected by the
// lowering (WSL-A-0003 rule 5), with a message naming both types.
// @expect WSL2002 @line 13
type SN = { v: string | number };
type SNB = { v: string | number | boolean };
const sn: SN = { v: 1 };
function show(o: SNB): void {
    console.log(o);
}
show(sn);
