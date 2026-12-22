// Object.fromEntries: dictionaries from pairs, in JavaScript's key order.
console.log(Object.fromEntries([["b", 1], ["2", 2], ["a", 3], ["1", 4], ["b", 5]]));
const pairs: [string, number][] = [["z", 1], ["10", 2], ["9", 3], ["z", 4]];
console.log(Object.fromEntries(pairs), Object.fromEntries(new Set(pairs)));

// From maps, iterators and Array.from; number keys become strings.
const byName = new Map([["x", 1], ["y", 2]]);
console.log(Object.fromEntries(byName), Object.fromEntries(byName.entries()), Object.fromEntries([...byName, ["w", 0]]));
const byNumber = new Map<number, string>([[2, "b"], [1, "a"], [-0, "z"], [1.5, "h"], [NaN, "n"], [1e21, "e"]]);
console.log(Object.fromEntries(byNumber), Object.fromEntries(Array.from(byNumber)));
console.log(Object.fromEntries(["p", "q"].entries()));
const literalKeys = new Map<"a" | "b", number | undefined>([["b", 1], ["a", undefined]]);
const mixedKeys: [string | number, boolean | null][] = [["a", null], [3, true], ["3", false]];
console.log(Object.fromEntries(literalKeys), Object.fromEntries(mixedKeys));

// Round trips and transformations.
const d: Record<string, number> = { b: 1, 5: 2, a: 3 };
console.log(Object.fromEntries(Object.entries(d)), Object.fromEntries(new Map(Object.entries(d))));
console.log(Object.fromEntries(Object.entries(d).filter(([, v]) => v > 1)));
console.log(Object.fromEntries(Object.entries(d).map(([k, v]) => [k, v * 2])));
console.log(Object.fromEntries(Object.entries(d).map(([k, v]) => [v, k])));
console.log(Object.fromEntries(Object.entries(d).sort(([a], [b]) => (a < b ? -1 : 1))));
const users = [{ id: "u2", n: 1 }, { id: "u1", n: 2 }];
const index = Object.fromEntries(users.map((u) => [u.id, u]));
console.log(index, index["u1"] === users[1]);
const copy = Object.fromEntries(Object.entries(d));
copy["b"] = 10;
delete copy["a"];
copy["a"] = 11;
console.log(d, copy);

// The keys that every object inherits are keys like any other here.
const odd = Object.fromEntries([["__proto__", 1], ["toString", 2]]);
console.log(odd, Object.keys(odd), Object.entries(odd));

// Built in the type that the context expects.
const wide: Record<string, number | string> = Object.fromEntries([["a", 1]]);
wide["b"] = "x";
const narrow: Record<string, "x" | "y"> = Object.fromEntries([["a", "x"]]);
const lists: Record<string, number[]> = Object.fromEntries([["a", []]]);
(lists["a"] ?? [0]).push(1);
const empty: Record<string, number> = Object.fromEntries([]);
const explicit = Object.fromEntries<number | string>([["a", 1], ["b", "x"]]);
const holder: { d: Record<string, number | null> } = { d: Object.fromEntries(Object.entries(d)) };
const inMap: Map<string, Record<string, number | string>> = new Map([["m", Object.fromEntries([["x", 1]])]]);
console.log(wide, narrow, lists, empty, explicit, holder, inMap);
console.log(Object.fromEntries([["n", null], ["one", 1]]), Object.fromEntries([["a", 1], ["b", 2]] as const));
const fns = Object.fromEntries([["inc", (x: number) => x + 1], ["dbl", (x: number) => x * 2]]);
console.log(fns["dbl"]?.(4), Object.keys(fns));

// The order of evaluation: every key and value in the order written, and a
// tuple read once the whole array has been built.
let n = 0;
const next = (): number => {
  n++;
  return n;
};
const key = (k: string): string => {
  console.log("key", k, n);
  return k + next();
};
const values: Record<string, number | string> = Object.fromEntries([["a", n], [key("b"), n], [n, next()], ["c", n], [key("d"), next()]]);
console.log(values, n);
const t: [string, number] = ["t", 1];
const change = (): [string, number] => {
  t[1] = 9;
  return ["l", 2];
};
console.log(Object.fromEntries([t, change(), ["m", 3]]));
