// An empty array literal in a branch of the argument of new Map, new Set,
// Array.from or Object.fromEntries has the type never[], which has no
// representation: a diagnostic, not an internal error.
// @expect WSL2001 @line 15
// @expect WSL2001 @line 16
// @expect WSL2001 @line 17
// @expect WSL2001 @line 18
// @expect WSL2001 @line 19
// @expect WSL2001 @line 20
// @expect WSL2001 @line 21
const xs = [1, 2];
const pairs: [string, number][] = [["a", 1]];
const c = xs.length > 1;
const maybe: number[] | undefined = c ? xs : undefined;
console.log(new Set(c ? xs : []));
console.log(new Set<number>(maybe ?? []));
console.log(new Map(c ? pairs : []));
console.log(new Map<string, number>(c ? [] : pairs));
console.log(Array.from(c ? xs : []));
console.log(Array.from(maybe ?? [], (x) => x + 1));
console.log(Object.fromEntries(c ? pairs : []));
