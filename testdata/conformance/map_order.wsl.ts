// Evaluation order around maps and sets (WSL-T-0046): the receiver, then the
// arguments left to right, then the call.
let m = new Map<string, number>([["a", 1]]);
const first = m;
function swap(k: string): string {
    console.log("swap", k);
    m = new Map([["a", 100], ["b", 200]]);
    return k;
}
console.log(m.get(swap("a")), m.get("a"));
m = first;
const returned = m.set(swap("n"), m.size);
console.log(returned === first, first, m);
m = first;
console.log(m.has(swap("b")), m.delete(swap("a")), first, m);

let k = "x";
function next(): number {
    k += "'";
    return 7;
}
const n = new Map<string, number>();
n.set(k, next()).set(k, next());
console.log(n, new Map([[k, next()], [k, next()]]), new Set([k, k + next(), k]));

function log(s: string): string {
    console.log("eval", s);
    return s;
}
new Map([[log("k1"), log("v1")], [log("k2"), log("v2")]]).set(log("k3"), log("v3")).delete(log("k4"));
new Set([log("a"), log("b")]).add(log("c")).has(log("d"));
function set(s: Set<number>): Set<number> {
    console.log("set", s.size);
    return s;
}
set(new Set([1])).union(set(new Set([1, 2]))).difference(set(new Set())).forEach((x) => { console.log(x); });

// size is read where it stands.
const grow = new Set([1]);
function add(x: number): number {
    return grow.add(x).size;
}
console.log(grow.size + add(2) * 10 + grow.size * 100, [grow.size, add(3), grow.size], `${grow.size}${add(4)}${grow.size}`);
let z = grow;
function reset(): number {
    z = new Set([5]);
    return 5;
}
console.log(z.has(reset()), z.has(reset()), z.size + reset(), z.add(reset()) === z);
