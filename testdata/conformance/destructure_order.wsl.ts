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
