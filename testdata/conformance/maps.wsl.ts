// Maps (WSL-T-0046): construction, get, set, has, delete, clear, size and
// forEach, and every place a map can be held in.
interface Point { x: number; y?: number }
interface Box { m?: Map<string, number>; s: Set<number> | null; readonly names: ReadonlyMap<number, string> }

// Construction.
const m = new Map<string, number>();
m.set("a", 1).set("b", 2);
const literal = new Map([["a", 1], ["b", 2]]);
const pairs: [string, number][] = [["x", 1], ["y", 2], ["x", 3]];
const fromArray = new Map(pairs);
const spread = new Map([...pairs, ["z", 9]]);
const typed: Map<string, number> = new Map();
const empty = [new Map<string, number>(null), new Map<string, number>(undefined), new Map<string, number>([])];
const constant = new Map([["k", 1], ["l", 2]] as const);
console.log(m, literal, fromArray, spread, typed, empty, constant, constant.get("k"));

// A new map is built with the types its context expects, which may be wider
// than those of its argument.
const wide: Map<string, string | number> = new Map([["a", "s"]]);
wide.set("b", 2);
const wideFromArray: Map<string, number | undefined> = new Map(pairs);
wideFromArray.set("u", undefined);
const deep: Map<string, Map<string, (string | number)[]>> = new Map([["a", new Map([["b", ["c"]]])]]);
deep.get("a")?.get("b")?.push(4);
console.log(wide, wideFromArray, deep);

// Methods.
console.log(m.size, m.get("a"), m.get("z"), m.has("b"), m.has("z"), m.delete("a"), m.delete("a"), m.size);
m.set("b", 20).set("a", 10);
console.log(m);
m.clear();
console.log(m, m.size, typeof m);

// Values that may be undefined or null: get does not tell, has does.
const maybe = new Map<string, number | undefined>([["u", undefined], ["v", 1]]);
console.log(maybe.get("u"), maybe.has("u"), maybe.get("w"), maybe.has("w"), maybe);
const nullable = new Map<string, number | null>([["n", null], ["v", 1]]);
const n = nullable.get("n");
const w = nullable.get("w");
console.log(n === null, n === undefined, w === null, w === undefined, n, w, nullable);
const refs = new Map<string, Point | null>([["n", null], ["p", { x: 1 }]]);
console.log(refs.get("n"), refs.get("p")?.x, refs.get("p")?.y, refs.get("w"), refs);
const both = new Map<string, Point | null | undefined>([["n", null], ["u", undefined], ["p", { x: 1 }]]);
console.log(both.get("n"), both.get("u"), both.get("p"), both);
const mixed = new Map<string, string | number | null>([["s", "1"], ["n", 1], ["0", null]]);
const s = mixed.get("s");
if (typeof s === "string") {
    console.log(s + "!");
}
console.log(typeof mixed.get("n"), mixed.get("0"), mixed.get("q"), mixed);

// Grouping and counting.
const groups = new Map<boolean, string[]>();
const counts = new Map<string, number>();
for (const word of ["to", "be", "or", "not", "to", "be"]) {
    counts.set(word, (counts.get(word) ?? 0) + 1);
    const group = groups.get(word.includes("o"));
    if (group) {
        group.push(word);
    } else {
        groups.set(word.includes("o"), [word]);
    }
}
console.log(counts, groups);

// forEach: its callback takes one to three arguments, or none.
literal.forEach((v, k, all) => { console.log(k, v, all === literal); });
literal.forEach((v, k) => { console.log(k, v); });
literal.forEach((v) => { console.log(v); });
literal.forEach(() => { console.log("entry"); });
function show(v: number, k: string): void { console.log("show", k, v); }
literal.forEach(show);
new Map<string, [number, Point]>([["a", [1, { x: 2 }]]]).forEach(([i, { x, y = 3 }], k) => { console.log(k, i, x, y); });

// As parameters, results, properties, elements and values of maps.
function total(of: ReadonlyMap<string, number>, only: ReadonlySet<string> = new Set(["a"])): number {
    let t = 0;
    for (const [k, v] of of) {
        if (only.has(k)) {
            t += v;
        }
    }
    return t;
}
console.log(total(literal), total(literal, new Set(["a", "b"])), total(new Map()));
const box: Box = { s: null, names: new Map([[1, "one"]]) };
function inspect(b: Box): void {
    console.log(b, b.m?.size, b.m?.get("a"), b.s?.has(1), b.names.get(1));
    if (b.m) {
        console.log("has a map", b.m.set("a", 1).size);
    }
    b.m?.forEach((v, k) => { console.log(k, v); });
}
inspect(box);
box.m = new Map();
box.s = new Set([1]);
inspect(box);
const nested = new Map<string, Map<string, number>>([["a", new Map([["b", 1]])], ["c", new Map()]]);
const inner = nested.get("d") ?? new Map<string, number>();
console.log(nested.get("a")?.get("b"), nested.get("c")?.size, nested.get("z")?.size, inner.size);
const tuple: [Map<string, number>, string] = [literal, "t"];
const list = [literal, m];
console.log(tuple[0].size, list.map((x) => x.size), list.indexOf(m), list.includes(new Map()));
const handlers = new Map<string, (x: number) => number>([["inc", (x) => x + 1], ["double", (x) => x * 2]]);
console.log(handlers.get("inc")?.(1), handlers.get("double")?.(4), handlers.get("none")?.(1));

// Classes.
class Registry {
    static readonly all = new Map<string, Registry>();
    readonly children = new Map<string, Registry>();
    #seen: Map<string, number> = new Map();
    constructor(name: string) {
        this.name = name;
        Registry.all.set(name, this);
    }
    readonly name: string;
    add(child: Registry): this {
        this.children.set(child.name, child);
        this.#seen.set(child.name, (this.#seen.get(child.name) ?? 0) + 1);
        return this;
    }
    seen(name: string): number {
        return this.#seen.get(name) ?? 0;
    }
    get size(): number {
        return this.children.size;
    }
}
const leaf = new Registry("leaf");
const root = new Registry("root").add(leaf).add(leaf);
console.log(root, root.size, root.seen("leaf"), Registry.all.size, Registry.all.get("root") === root);

// Identity.
const alias: ReadonlyMap<string, number> = literal;
const other = new Map([["a", 1], ["b", 2]]);
console.log(alias === literal, literal === other, literal !== other, m === m.set("q", 1), typeof alias);
