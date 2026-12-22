// Dictionaries (WSL-T-0048): Record<string, V> and string index signatures.
// Reads, writes, in, delete and the order of keys in printing.
interface Counts { [key: string]: number }
interface P { x: number; y?: string }

const d: Counts = { b: 1, "2": 2, a: 3, "1": 4, "x-y": 5, "01": 6 };
console.log(d);
const same: Record<string, number> = d;
console.log(same === d, same["b"], same.b, same.zz, same["zz"], d[1], d[0x2]);
same.c = 7;
same["c"] = 8;
const k: string = "dyn";
same[k] = 1;
console.log(d, same[k], k in same, "nope" in same, 1 in same);
delete same[k];
console.log(same[k], k in same, delete same.zz, delete d.b, same[k] === undefined);
d.b = 10; // at the end now
d.a = 11; // where it was
console.log(d);

// Keys that look like array indices come first, in numeric order; these do
// not look like one, or are above the largest index.
const odd: Record<string, string> = {};
for (const key of ["b", "10", "01", "-1", "2", "-0", "1.5", "4294967296", "4294967295", "4294967294", " 1", "1e3", "", "0", "a"]) {
  odd[key] = `<${key}>`;
}
console.log(odd);
delete odd["2"];
delete odd["b"];
odd["b"] = "again";
odd["2"] = "again";
odd["01"] = "kept";
console.log(odd);

// Number keys become strings as JavaScript converts them.
const num: Record<string, number> = {};
for (const x of [1e21, -0, 0.1, NaN, 1, -1, Infinity, 1e-7, 123456789012345680000, 4294967295, 4294967294]) {
  num[x] = x;
}
console.log(num, num[-0], num[NaN], num[1e21], 1 in num, 0.1 in num, NaN in num, num["0.1"]);

// The usual uses.
const counts: Record<string, number> = {};
for (const w of ["a", "b", "a", "c", "a"]) {
  counts[w] = (counts[w] ?? 0) + 1;
}
console.log(counts);
const groups: Record<string, string[]> = {};
for (const w of ["apple", "avocado", "bean", "cherry", "blueberry"]) {
  (groups[[...w][0] ?? ""] ??= []).push(w);
}
console.log(groups, groups["b"]?.length, groups["z"]?.length);

const people: Record<string, P> = {};
console.log(people);
people.a = { x: 1 };
people["b"] = { x: 2, y: "s" };
console.log(people, people.a?.x, people.q?.x, people["b"].y, [people, people]);

// Names that every object inherits from Object.prototype: 'in' finds them,
// and once set they are keys like any other.
const words: Record<string, number> = {};
for (const w of ["toString", "constructor", "valueOf"]) {
  console.log(w in words, delete words[w], w in words);
  words[w] = 1;
}
console.log(words, "hasOwn" + "Property" in words);
for (const w of ["__proto__"]) {
  words[w] = 5; // sets the prototype, which ignores a number
  console.log(w in words);
}
console.log(words);

// A read after delete, which TypeScript takes for undefined, sees what the
// calls in between have done.
const later: Record<string, number> = { a: 1 };
const put = (): void => { later.a = 5; };
if (later.a !== undefined) {
  delete later.a;
  console.log(later.a, later.a === undefined, typeof later.a);
  put();
  console.log(later.a, later.a === undefined, typeof later.a);
}
