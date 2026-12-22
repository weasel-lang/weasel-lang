// Maps and sets: rt.Map and rt.Set, construction from literals and arrays,
// get with its undefined, chained calls, forEach trimmed to its arity,
// for…of without entry tuples and with one, and printing with null values.
interface Item { name: string; tags: Set<string> }

function count(words: string[]): Map<string, number> {
    const counts = new Map<string, number>();
    for (const w of words) {
        counts.set(w, (counts.get(w) ?? 0) + 1);
    }
    return counts;
}

const counts = count(["a", "b", "a"]);
for (const [word, n] of counts) {
    console.log(word, n);
}
for (const [, n = 0] of counts) {
    console.log(n);
}
for (const entry of counts) {
    console.log(entry);
}
counts.forEach((n, word) => { console.log(word, n); });
const pairs: [string, number][] = [["x", 1]];
const items = new Map<string, Item | null>([["i", { name: "i", tags: new Set(["t"]) }], ["none", null]]);
const item = items.get("i");
if (item) {
    item.tags.add("u").delete("t");
}
for (const tag of new Set(["p"]).union(item?.tags ?? new Set<string>())) {
    console.log(tag, counts.size);
}
const keys = new Map<string | number, "s" | "n">([["1", "s"], [1, "n"]]);
console.log(new Map(pairs), new Set([1, 2]), items, keys.get(1));
