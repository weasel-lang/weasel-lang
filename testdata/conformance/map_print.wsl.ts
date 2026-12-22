// Printing maps and sets exactly as Node.js does (WSL-T-0046).
interface Item { name: string; next: Map<string, Item>; all: Set<Item>; pair?: [string, Item] }

const none = new Map<string, number>();
console.log(none, new Set<string>(), [none], { none });
console.log(new Map([["a", 1], ["it's", -0]]), new Map([[1, "a\nb"]]), new Set(["a", 'q"', "b\\c"]), new Set([true, false]));

// Nesting and depth: three levels are printed, also of keys.
console.log(new Map([[new Map([[1, 2]]), new Set([new Set([new Set([new Set([1])])])])]]));
console.log({ a: { b: { m: new Map([[1, 1]]), s: new Set([1]), empty: none } } });
console.log({ a: { b: { c: { m: new Map([[1, 1]]) } } } });
console.log(new Map([[{ a: 1, b: { c: [1, 2] } }, [[[[1]]]]]]));
console.log([new Map([["k", { deep: [new Set(["x"])] }]])]);

// Absent values.
console.log(new Map<string, number | null>([["a", null]]), new Map<string, number | undefined>([["a", undefined]]));
console.log(new Map<string, (string | null)[]>([["a", [null, "b"]]]), [new Map<number, { x: number | null }>([[1, { x: null }]])]);

// Circular references through maps, sets, tuples and objects.
const node: Item = { name: "root", next: new Map(), all: new Set() };
const child: Item = { name: "child", next: new Map([["up", node]]), all: new Set() };
node.next.set("child", child).set("self", node);
node.all.add(child).add(node);
child.pair = ["p", child];
console.log(node);
console.log(child);
console.log(node.next);
console.log([node.all]);

// Line breaking: by the width and the number of entries, and never in
// columns, as arrays are.
const many = ["alpha", "beta", "gamma", "delta", "epsilon", "zeta", "eta", "theta"];
console.log(many, new Set(many), new Map(many.map((s): [string, number] => [s, s.includes("a") ? 1 : 0])));
for (let i = 26; i < 52; i++) {
    const a = "a".repeat(i);
    const b = "b".repeat(20);
    console.log(new Set([a, b]));
    console.log(new Map([[a, b]]));
    console.log({ k: new Set([a, b]) });
    console.log([new Map([[a, 1], [b, 2]])]);
    console.log(new Map([[a, new Set([b])]]));
}

// More than a hundred entries.
const hundred = new Set<number>();
const hundredOne = new Map<number, number>();
const more = new Set<number>();
for (let i = 0; i < 105; i++) {
    if (i < 100) {
        hundred.add(i);
    }
    if (i < 101) {
        hundredOne.set(i, i * i);
    }
    more.add(i);
}
console.log(hundred);
console.log(hundredOne);
console.log(more);

// Format specifiers.
const m = new Map([["a", [1, 2]]]);
const s = new Set([[1], [2]]);
console.log("%s|%s|%s|%s", m, s, none, new Map([["o", { x: 1 }]]));
console.log("%o|%o", new Map([["a", 1]]), new Set([1]));
console.log("%o", m);
console.log("%O|%O", m, s);
console.log("%d|%i|%f|%j|%c|", m, s, m, s, m);
console.log("%j", { m, list: [s] });
console.error(m, s);
