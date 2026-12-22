// The ES2025 methods of Set (WSL-T-0046), whose results are in the order the
// specification gives: intersection, for example, goes through the smaller
// set.
const a = new Set([1, 2, 3, 4]);
const b = new Set([5, 4, 2]);
const none = new Set<number>();
console.log(a.union(b), b.union(a));
console.log(a.intersection(b), b.intersection(a), new Set([4, 2, 9]).intersection(b), b.intersection(new Set([4, 2, 9])));
console.log(a.difference(b), b.difference(a), none.difference(a));
console.log(a.symmetricDifference(b), b.symmetricDifference(a));
console.log(a.isSubsetOf(b), new Set([2, 4]).isSubsetOf(a), none.isSubsetOf(a), a.isSubsetOf(none));
console.log(a.isSupersetOf(b), a.isSupersetOf(new Set([1])), a.isSupersetOf(none), none.isSupersetOf(a));
console.log(a.isDisjointFrom(b), a.isDisjointFrom(new Set([7])), a.isDisjointFrom(none));

// With itself.
console.log(a.union(a), a.intersection(a), a.difference(a), a.symmetricDifference(a), a.isSubsetOf(a), a.isSupersetOf(a), a.isDisjointFrom(a));

// The result is a new set, and the operands stay as they are.
const u = a.union(none);
u.add(100);
console.log(u === a, u.size, a, b);

// NaN and 0, objects by identity, and mixed unions.
console.log(new Set([NaN, 0]).intersection(new Set([-0, NaN])), new Set([NaN]).union(new Set([NaN])));
const p = { id: 1 };
const q = { id: 2 };
console.log(new Set([p, q]).difference(new Set([p])), new Set([{ id: 1 }]).isDisjointFrom(new Set([p])));
console.log(new Set<string | number>([1, "1"]).symmetricDifference(new Set<string | number>(["1", 2])));

// Through ReadonlySet, and a receiver that may be absent.
const view: ReadonlySet<number> = a;
console.log(view.union(b).size, a.isSupersetOf(view));
function join(s: Set<number> | undefined): number | undefined {
    return s?.union(b).size;
}
console.log(join(undefined), join(a));
for (const x of a.union(b)) {
    if (x > 3) {
        console.log(x);
    }
}
