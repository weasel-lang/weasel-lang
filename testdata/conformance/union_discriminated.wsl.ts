// Discriminated unions of data shapes (WSL-T-0038): a union of shapes that
// share a literal-typed discriminant, narrowed by it in if and switch
// statements (fallthrough, grouped cases, default, nested switches, early
// returns), with '?:', '&&' and '||', through properties and '?.', with
// exhaustiveness checks through never; literals of the union in arrays,
// arguments and results; identity; printing; and a recursive union.

interface Circle { kind: "circle"; r: number }
interface Rect { kind: "rect"; w: number; h: number }
type Tri = { kind: "tri"; a: number; b: number; label?: string };
type Shape = Circle | Rect | Tri;

function area(s: Shape): number {
    switch (s.kind) {
        case "circle":
            return Math.PI * s.r ** 2;
        case "rect":
            return s.w * s.h;
        case "tri":
            return (s.a * s.b) / 2;
        default: {
            const _exhaustive: never = s;
            return _exhaustive;
        }
    }
}
function assertNever(x: never): never {
    throw new Error("Unexpected: " + x);
}
function perimeter(s: Shape): number {
    if (s.kind === "circle") return 2 * Math.PI * s.r;
    if (s.kind !== "rect") {
        return s.a + s.b + Math.sqrt(s.a * s.a + s.b * s.b);
    }
    return 2 * (s.w + s.h);
}
function describe(s: Shape): string {
    switch (s.kind) {
        case "circle":
        case "rect":
            return "round or square " + s.kind;
        case "tri":
            return "tri " + (s.label ?? "none");
    }
    return assertNever(s);
}
const shapes: Shape[] = [{ kind: "circle", r: 1 }, { kind: "rect", w: 2, h: 3 }, { kind: "tri", a: 3, b: 4 }];
shapes.push({ kind: "tri", label: "x", a: 1, b: 1 });
for (const s of shapes) {
    console.log(s.kind, area(s).toFixed(3), perimeter(s).toFixed(3), describe(s));
}
console.log(shapes);
const first = shapes[0];
if (first !== undefined && first.kind === "circle") {
    console.log("first radius", first.r, first);
}
const c: Circle = { kind: "circle", r: 5 };
const s2: Shape = c;
console.log(s2 === c, shapes.includes(c), shapes.indexOf(s2));
shapes.push(c);
console.log(shapes.indexOf(c), shapes[4] === c);
let maybe: Shape | undefined = shapes.find((s) => s.kind === "rect");
console.log(maybe?.kind, maybe);
maybe = shapes.length > 100 ? maybe : undefined;
console.log(maybe?.kind, maybe);
const kinds = shapes.map((s) => s.kind);
console.log(kinds.join(","));
function mk(n: number): Shape {
    if (n > 2) return { kind: "rect", w: n, h: n };
    return n > 1 ? { kind: "circle", r: n } : { kind: "tri", a: n, b: n, label: "small" };
}
console.log(mk(1), mk(2), mk(3));
const big = mk(3);
const ok = big.kind === "rect" && big.w > 2;
console.log(ok, big.kind === "circle" ? big.r : -1);

type A = { tag: 1; x: number; note?: string };
type B = { tag: 2; y: string; note?: string };
type C = { tag: 3 | 4; z: boolean; note: string };
type ABC = A | B | C;
function f(v: ABC): string {
    switch (v.tag) {
        case 1:
            return "A " + v.x;
        case 2:
            v.note = "seen";
        // falls through
        case 3:
            return "B or C(3) " + v.tag + " " + (v.note ?? "-");
        default:
            switch (v.tag) {
                case 4:
                    return "C(4) " + v.z;
            }
    }
}
const vs: ABC[] = [{ tag: 1, x: 5 }, { tag: 2, y: "w" }, { tag: 3, z: true, note: "n3" }, { tag: 4, z: false, note: "n4" }, { note: "first", tag: 1, x: 6 }];
for (const v of vs) console.log(f(v), v.note, v);
console.log(vs);

type Box = { inner: ABC; id: number };
const box: Box = { inner: { tag: 2, y: "inside" }, id: 7 };
if (box.inner.tag === 2) console.log(box.inner.y + "!");
box.inner = { tag: 1, x: 9 };
if (box.inner.tag === 1) console.log(box.inner.x + 1);
console.log(box);

let cur: ABC = { tag: 1, x: 1 };
console.log(cur.tag === 1 ? cur.x : 0);
cur = { tag: 3, z: false, note: "c" };
console.log(cur.note, cur.z);
let other: ABC = vs[1] ?? cur;
const label = other.tag === 2 && other.y !== "" ? other.y : "?";
console.log(label, other.tag !== 1 || other.x > 0);

type Flag = { on: true; level: number } | { on: false };
const flags: Flag[] = [{ on: true, level: 3 }, { on: false }];
for (const fl of flags) {
    if (fl.on) console.log("level", fl.level);
    else console.log("off", fl);
}
const getFlag = (n: number): Flag => (n > 0 ? { on: true, level: n } : { on: false });
console.log(getFlag(2), getFlag(0));
const sorted = vs.slice().sort((p, q) => p.tag - q.tag);
console.log(sorted.map((v) => v.tag).join(" "), vs.filter((v) => v.tag === 1).length, vs.find((v) => v.tag === 4));
let held: ABC | undefined;
const later = () => held?.tag;
console.log(later());
held = vs[2];
console.log(later(), held?.note);
const tag = (vs[0] ?? cur).tag;
console.log(tag);

// nested and recursive
type Leaf = { kind: "leaf"; value: number };
type Node2 = { kind: "node"; children: Tree[] };
type Tree = Leaf | Node2;
function sum(t: Tree): number {
    switch (t.kind) {
        case "leaf": return t.value;
        case "node": {
            let s = 0;
            for (const c of t.children) s += sum(c);
            return s;
        }
    }
}
const tree: Tree = { kind: "node", children: [{ kind: "leaf", value: 1 }, { kind: "node", children: [{ kind: "leaf", value: 2 }, { kind: "leaf", value: 3 }] }] };
console.log(sum(tree));
console.log(tree);
console.log(JSONish(tree));
function JSONish(t: Tree): string {
    return t.kind === "leaf" ? String(t.value) : "[" + t.children.map(JSONish).join(",") + "]";
}


// null unions
type Ev = { type: "click"; x: number } | { type: "key"; key: string };
let e: Ev | null = null;
console.log(e);
e = { type: "key", key: "a" };
function show(ev: Ev | null): string {
    if (ev === null) return "none";
    switch (ev.type) {
        case "click": return "click " + ev.x;
        default: return "key " + ev.key;
    }
}
console.log(show(e), show(null), show({ type: "click", x: 3 }));
const evs: (Ev | undefined)[] = [undefined, { type: "click", x: 1 }];
console.log(evs, evs[1]?.type);
