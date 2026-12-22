// Sets (WSL-T-0046): construction, add, has, delete, clear, size, forEach,
// for…of, and the places a set can be held in.
const s = new Set([3, 1, 3, 2]);
s.add(5).add(1);
console.log(s, s.size, s.has(3), s.has(4), s.delete(3), s.delete(3), s);
s.add(3);
for (const x of s) {
    console.log(x);
}
s.forEach((value, key, all) => { console.log(value === key, all === s, value); });
s.forEach((value) => { console.log(value); });
s.clear();
console.log(s, s.size, typeof s);

const words = ["b", "a", "b"];
const typed: Set<string> = new Set();
const wide: Set<string | number> = new Set(words);
wide.add(1);
const sizes = new Set(["s", "m"] as const);
sizes.add("s");
console.log(new Set(words), typed, wide, sizes, new Set([...words, "c"]), new Set<number>(null), new Set<number>(undefined), new Set<string>([]));
for (const size of sizes) {
    console.log(size === "s" ? "small" : "medium");
}
console.log(new Set([true, false, true]), new Set([NaN, NaN, -0, 0]), new Set([1, "1", true, "true"]));

interface Tagged { tags: Set<string>; more?: ReadonlySet<number> }
const tagged: Tagged = { tags: new Set(["x"]) };
tagged.tags.add("y");
tagged.more = new Set([1]);
console.log(tagged, tagged.more.has(1));
const byTag = new Map<string, Set<number>>();
function tag(name: string, id: number): void {
    let ids = byTag.get(name);
    if (ids === undefined) {
        ids = new Set();
        byTag.set(name, ids);
    }
    ids.add(id);
}
tag("a", 1);
tag("b", 2);
tag("a", 3);
console.log(byTag, byTag.get("a")?.has(3), byTag.get("c")?.size);
const list: Set<string | number>[] = [new Set(["a"]), new Set([1])];
console.log(list, list.length, list[0] === list[1], list[0] === list[0]);
const same: ReadonlySet<string | number> = wide;
console.log(same === wide, same.has("a"), same.size);
let current: Set<number> | undefined = list.length > 1 ? new Set([1]) : undefined;
console.log(current?.size, current?.has(2));
current = undefined;
console.log(current);
