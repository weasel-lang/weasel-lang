// The order of evaluation in destructuring (WSL-T-0033), as in
// JavaScript: the source once and first; then, per element in pattern order,
// an assignment target's object and index, the value, its default (only if
// the value is undefined), and the store.
const log: string[] = [];
function flush(label: string): void {
    console.log(label + ": " + log.join(" "));
    log.splice(0);
}
interface O {
    x: number;
    y: number;
    z?: number;
}
interface Holder {
    o: O;
    k: number;
}
const holder: Holder = { o: { x: 0, y: 0 }, k: 0 };
const arr: number[] = [0, 0, 0];
let i = 0;
function src(): O {
    log.push("src");
    return { x: 1, y: 2 };
}
function obj(): O {
    log.push("obj");
    return holder.o;
}
function idx(): number {
    log.push("idx" + i);
    return i++;
}
function num(s: string, v: number): number {
    log.push(s);
    return v;
}

({ x: obj().x, y: arr[idx()], z: holder.k = num("def", 5) } = src());
console.log(holder.o, arr, holder.k);
flush("assignment");

interface D {
    a?: number;
    b?: number | null;
    c?: number;
}
const d: D = { b: null, c: 3 };
const { a = num("a", 1), b = num("b", 2), c = num("c", 3) } = d;
console.log(a, b, c);
flush("defaults only where undefined");

const empty: D = {};
const { a: a1 = num("a1", 10), b: b1 = num("b1", a1 + 1), c: c1 = num("c1", b1 === null ? 0 : b1 + 1) } = empty;
console.log(a1, b1, c1);
flush("defaults left to right");

let calls = 0;
function make(): O {
    calls++;
    return { x: calls, y: calls * 10 };
}
const { x: mx, y: my } = make();
const [n0, n1] = [make().x, make().x];
console.log(mx, my, n0, n1, calls);

// A default that changes the source object: later reads see the change.
const live: O = { x: 1, y: 2 };
function setY(): number {
    log.push("set y");
    live.y = 20;
    return 20;
}
const { z: lz = setY(), y: ly } = live;
console.log(lz, ly);
// A default that reassigns the source variable: the pattern keeps reading
// the object it started with.
let current: O = { x: 1, y: 2 };
const other: O = { x: 100, y: 200 };
function swapCurrent(): number {
    current = other;
    return 0;
}
const { z: cz = swapCurrent(), y: cy } = current;
console.log(cz, cy, current === other);
flush("sources");

// Arrays: a default that pushes to the array; the iterator, once at the
// end, stays there.
const grows: number[] = [];
function pushTwo(): number {
    grows.push(1, 2);
    return 0;
}
const [g0 = pushTwo(), g1, g2] = grows;
console.log(g0, g1, g2, grows);
const ys: number[] = [1];
function pushSeven(): number {
    ys.push(7);
    return 3;
}
const [y0, y1 = pushSeven(), y2, ...yr] = ys;
console.log(y0, y1, y2, yr, ys);

// A target evaluated before a default that changes what it refers to.
let ti = 0;
const tgt: number[] = [0, 0, 0];
[tgt[ti], tgt[ti] = num("bump", ++ti)] = [5];
console.log(tgt, ti);
flush("arrays");

// Nested defaults with side effects.
interface N {
    inner?: O;
}
const nn: N = {};
const { inner: { x: ix, y: iy } = { x: num("ix", 4), y: num("iy", 5) } } = nn;
console.log(ix, iy);
flush("nested");

// In expressions, a destructuring assignment is evaluated in place.
const point: O = { x: 1, y: 2 };
let px = 0;
console.log(px, ({ x: px } = point), px);
const seven: O = { x: 0, y: 7 };
console.log(point.x, ({ y: point.x } = seven), point.x);

// A default that makes the array longer after the iterator reached its end.
const short: number[] = [];
const [grown = short.push(1, 2), after] = short;
console.log(grown, after, short);
const single = [1];
const [only, more = single.push(5, 6), ...others] = single;
console.log(only, more, others, single);

// So does a default or a target that makes it longer by assigning an
// element, which is neither a call nor a write of a variable (WSL-T-0055).
const byElem: number[] = [];
const [e0 = [byElem[0] = 1, byElem[1] = 2].length, e1] = byElem;
console.log(e0, e1, byElem);
const byAlias: number[] = [1];
const alias = byAlias;
const [f0, f1 = (alias[1] = 5), f2 = [(alias[2] = 6), (alias[3] = 7)].length, ...fr] = byAlias;
console.log(f0, f1, f2, fr, byAlias);
const [, , , , f3 = (alias[4] = 8), ...fs] = byAlias;
console.log(f3, fs, byAlias.length);
// Compound assignment, ++ and -- (of an element that exists: the subset has
// none of one that may be undefined).
const byOp: number[] = [];
const [h0 = [(byOp[0] = 1), (byOp[0] += 2), (byOp[1] = 3), (byOp[1] *= 4)].length, h1 = 5] = byOp;
console.log(h0, h1, byOp);
const byInc: number[] = [];
const [i0 = [(byInc[0] = 1), byInc[0]++, ++byInc[0], (byInc[1] = 4), byInc[1]--].length, i1 = 5, ...ir] = byInc;
console.log(i0, i1, ir, byInc);
const steps: number[] = [1, 2, 3];
if (steps[1] !== undefined && steps[2] !== undefined) {
    const more: (number | undefined)[] = [undefined, 1];
    const [q0 = steps[1]++, q1, q2 = --steps[2], q3 = (steps[1] *= 5)] = more;
    console.log(q0, q1, q2, q3, steps);
}
// Assignment patterns: a default assigns the element, or it is itself a
// target.
const byStore: number[] = [];
const box: number[] = [0, 0];
[box[0] = [(byStore[0] = 3), (byStore[1] = 4)].length, box[1] = 8] = byStore;
console.log(box, byStore);
const own: number[] = [];
[own[0] = 5, own[1] = 7, own[0] = 9] = own;
console.log(own);
const inIndex: number[] = [];
[inIndex[0] = 5, inIndex[[(inIndex[1] = 6), (inIndex[2] = 7)].length] = 8, inIndex[0] = 9] = inIndex;
console.log(inIndex);
const twice: number[] = [];
[twice[0] = 1, twice[1] = 2] = twice;
const mirror = twice;
[, , mirror[2] = 3, mirror[3] = 4, mirror[1] = 5] = twice;
console.log(twice);
// An element that a target wrote before the pattern reaches it is read.
const ahead: number[] = [1, 2, 3];
[ahead[1] = 0, ahead[2] = 0, ahead[0] = 0] = ahead;
console.log(ahead);
// Nested: a destructuring assignment inside a default, an array pattern in
// an object pattern, and the reverse.
const inDefault: number[] = [];
const eight = [8];
const [l0 = ([inDefault[0] = 0, inDefault[1] = 9] = eight).length, l1 = 10] = inDefault;
console.log(l0, l1, inDefault);
interface Lists {
    list: number[];
    n?: number;
}
const lists: Lists = { list: [] };
const {
    list: [m0 = [(lists.list[0] = 10), (lists.list[1] = 11)].length, m1 = 12],
    n: m2 = 13,
} = lists;
console.log(m0, m1, m2, lists.list);
const objs: Lists[] = [];
const [{ n: o0 = [(objs[0] = lists), (objs[1] = lists)].length } = lists, o1] = objs;
console.log(o0, o1, objs.length);
const none: number[] = [];
const rows: number[][] = [];
const [[r0 = [(rows[0] = eight), (rows[1] = eight)].length, r1] = none, r2 = box] = rows;
console.log(r0, r1, r2, rows);
const pair: [number[], number[]] = [[], box];
[[pair[0][0] = 1, pair[0][1] = 2, pair[0][0] = 3], [, pair[1][2] = 4, box[3] = 5, box[2] = 6]] = pair;
console.log(pair);
({ list: [lists.list[2] = 1, lists.list[0] = 2, lists.list[3] = 3, lists.list[4] = 4] } = lists);
console.log(lists.list);
