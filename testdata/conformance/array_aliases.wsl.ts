// Arrays of narrower elements where wider ones are expected (WSL-T-0044).
// Sharing one is rejected (testdata/reject/unsupported_array_alias.wsl.ts),
// as it could be given an element that its own type rules out; what is safe
// is accepted: equal types however they are written, readonly targets, new
// arrays, and the copies that the message suggests.
type AB = "a" | "b";
type Names = string[];
interface P { x: number }
const a: AB[] = ["a", "b"];
const strs: string[] = ["s"];
const mixed: (string | number)[] = [1, "m"];
const nested: AB[][] = [["a"], ["b", "a"]];
const yes = strs.length > 0;

function code(v: AB): number {
    switch (v) {
        case "a": return 1;
        case "b": return 2;
    }
}
function push(xs: string[]): string[] {
    xs.push("z");
    return xs;
}
function count(xs: readonly string[]): number {
    let n = 0;
    for (const x of xs) n += x === "a" ? 1 : 10;
    return n;
}
function first(xs: readonly (string | number | boolean)[]): string {
    const x = xs[0];
    return typeof x === "string" ? "s" + x : typeof x === "number" ? "n" + (x + 1) : "other";
}

// The same type, written differently.
const same1: ("b" | "a")[] = a;
const same2: Array<AB> = same1;
const same3: Names = strs;
const same4: Array<string> = same3;
const flags: boolean[] = [true];
const same5: (true | false)[] = flags;
const same6: (number | string)[] = mixed;
const same7: AB[] | null = a;
function pick(xs: AB[] | null): AB[] | undefined { return xs ?? undefined; }
const same8 = pick(same7);
same5.push(false);
console.log(same2 === a, same4 === strs, flags, same6 === mixed, same8 === a);

// Readonly targets share the array.
const ro: readonly string[] = a;
const roMixed: readonly (string | number | boolean)[] = mixed;
const roOptional: (readonly (string | undefined)[]) | null = yes ? null : [];
const roNested: readonly (readonly string[])[] = nested;
const roPoints: readonly (P | null)[] = [{ x: 1 }];
const roBranch: readonly string[] = yes ? a : strs;
const asRead: (xs: AB[]) => number = count;
a.push("a");
console.log(ro.length, ro[2], count(a), first(mixed), roMixed.length, roOptional, roNested[1]?.length, roPoints, roBranch === ro, asRead(a));
const holder: { readonly xs: readonly string[]; n: number } = { xs: a, n: 1 };
const entries: [readonly string[], number] = [a, 2];
const byName = new Map<string, readonly string[]>([["a", a], ["strs", strs]]);
byName.set("ab", a);
const dict: Record<string, readonly string[]> = { a };
console.log(holder, entries, byName, dict, holder.xs === a);

// New arrays: literals, and the results of the methods that make one.
const lit: string[] = ["a", "b"];
const none: string[] = [];
const opt: (number | undefined)[] = [1, 2];
const branch: string[] = yes ? ["a"] : strs;
const branch2: string[] = yes ? [...a] : strs;
const branch3 = yes ? [...a] : strs;
const widened: (AB | "c")[] = [...a, "c"];
const sliced: string[] = a.slice(1);
const mapped: string[] = a.map((x) => x);
const filtered: string[] = a.filter((x) => x === "a");
const joined: string[] = a.concat(["b"]);
const from: string[] = Array.from(a);
const spliced: string[] = [...a].splice(0, 1);
const sorted: string[] = a.slice().sort();
const reversed: string[] = [...a].reverse();
const filled: string[] = a.slice().fill("b");
const maybe: string[] | undefined = yes ? a.slice() : undefined;
const copied: string[] = same8 === undefined ? [] : [...same8];
const [head, ...tail] = a;
let rest: string[] = [];
[, ...rest] = a;
for (const xs of [lit, none, branch, branch2, branch3, sliced, mapped, filtered, joined, from, spliced, sorted, reversed, filled, copied, rest]) {
    push(xs);
}
widened.push("c");
maybe?.push("z");
tail.push("a");
console.log(lit, none, opt, branch, branch2, branch3, widened, sliced);
console.log(mapped, filtered, joined, from, spliced, sorted, reversed, filled, maybe, copied, head, tail, rest);
console.log(push(["b"]), push([...a]), push(a.slice()), strs);

// Functions that return or take new arrays.
const make: () => string[] = () => [...a];
const make2: () => string[] = () => { return a.slice(); };
const collect: (...xs: AB[]) => string[] = (...xs: string[]) => push(xs);
function fallback(xs: string[] = [...a]): string[] { return push(xs); }
function give(): string[] { return a.slice(); }
console.log(push(make()), push(make2()), collect(...a), fallback(), push(give()));

// The copies that the message suggests, also of the arrays inside.
const w1: string[] = [...a];
const w2: (string | number | boolean)[] = [...mixed];
const w3: string[][] = nested.map((ys): string[] => [...ys]);
const w4: (string[] | undefined)[] = nested.map((ys): string[] | undefined => [...ys]);
const w5: string[][][] = [nested].map((ys): string[][] => ys.map((zs): string[] => [...zs]));
const w6: readonly (readonly string[])[] = nested;
const w7: string[][] = Array.from(nested, (ys) => [...ys]);
w1.push("z");
w2.push(true);
for (const xs of w3) xs.push("z");
w4[0]?.push("z");
w5[0]?.[0]?.push("z");
w7[0]?.push("z");
console.log(w1, w2, w3, w4, w5, w6, w7);

// concat copies the arrays it is given.
console.log(strs.concat(a), strs.concat(ro), nested.concat([["b"]]), nested.concat([yes ? ["b"] : ["a"]]));

// So everything that reads the narrower types may rely on them.
for (const v of a) console.log(code(v));
for (const v of tail) console.log(code(v));
for (const vs of nested) for (const v of vs) console.log(code(v));
for (const v of mixed) {
    if (typeof v === "string") {
        console.log("string", v);
    } else {
        const n: number = v;
        console.log("number", n + 1);
    }
}

// A class and an interface may promise more, or need less, of an array.
interface Store {
    readonly names: readonly string[];
    add(names: AB[]): void;
    all(): readonly string[];
}
class Base {
    names: string[] = [];
    add(names: readonly string[]): void { this.names.push(...names); }
    all(): string[] { return this.names; }
}
class Loud extends Base {
    add(names: readonly string[]): void { super.add(names.map((n) => n + "!")); }
}
const stores: Store[] = [new Base(), new Loud()];
for (const s of stores) {
    s.add(a);
    console.log(s.names, s.all().length, s.names === s.all());
}
