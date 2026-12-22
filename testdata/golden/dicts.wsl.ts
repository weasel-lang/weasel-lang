// Dictionaries: rt.Dict, its literals and spread, reads with their
// undefined, compound assignment and ??=, in, delete and for…in.
interface Item { name: string; attrs: Record<string, string> }

function count(words: string[]): Record<string, number> {
    const counts: Record<string, number> = {};
    for (const w of words) {
        counts[w] = (counts[w] ?? 0) + 1;
    }
    return counts;
}

const counts = count(["a", "b", "a"]);
for (const word in counts) {
    console.log(word, counts[word]);
}
if (counts.a !== undefined) {
    counts.a += 2;
    counts.a++;
}
const groups: Record<string, string[]> = {};
(groups["x"] ??= []).push("y");
groups[1 + 1] = [];
const key: string = "b";
console.log(key in counts, "zz" in counts, delete counts[key], counts);
delete counts["zz"];
const items: Record<string, Item | null> = { i: { name: "i", attrs: { t: "u" } }, none: null };
const item = items["i"];
if (item) {
    item.attrs[key] = "v";
}
const more: Record<string, Item | null> = { ...items, [key]: null, "2": null };
console.log(more, items.i?.attrs.t, typeof more["zz"]);
