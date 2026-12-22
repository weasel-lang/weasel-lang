// The order of evaluation with tuples (WSL-T-0045), as in JavaScript.
const log: string[] = [];
function num(s: string, v: number): number {
    log.push(s);
    return v;
}
function flush(label: string): void {
    console.log(label + ": " + log.join(" "));
    log.splice(0);
}
const t: [number, number] = [num("a", 1), num("b", 2)];
flush("literal");
function tup(): [number, number] {
    log.push("tup");
    return t;
}
tup()[0] = num("v", 3);
tup()[1] += num("w", 4);
tup()[0]++;
console.log(t, tup()[1]--, --tup()[0], tup().length, t);
flush("assign");

// Elements read before a call that writes them keep the value read.
function bump(): number {
    t[0] += 10;
    return t[0];
}
console.log(t[0] + bump(), t[0] + bump() + t[0], [t[0], bump(), t[0]]);
const snap: [number, number, number] = [t[0], bump(), t[0]];
console.log(snap);
t[0] += bump();
console.log(t);
t[1] = t[0] + (t[0] = 1) + t[0];
console.log(t);

// The receiver is evaluated before the value that reassigns it.
let cur: [number, number] = [1, 1];
const old = cur;
function next(): number {
    cur = [100, 100];
    return 5;
}
cur[0] = next();
console.log(old, cur);
cur = old;
cur[1] += next();
console.log(old, cur);
let s: [string, number] = ["s", 0];
const s0 = s;
function other(): string {
    s = ["o", 1];
    return "x";
}
s[0] += other();
console.log(s0, s);

// Destructuring targets: the target first, then the value, then its default.
const u: [number | undefined, number | undefined] = [undefined, 2];
function target(l: string): [number, number] {
    log.push(l);
    return t;
}
[target("t0")[0] = num("d0", 7), target("t1")[1] = num("d1", 8)] = u;
console.log(t);
flush("destructure");
const [p = num("p", 1), q = num("q", p + 1)] = u;
console.log(p, q);
flush("defaults");

// A default that changes the tuple, or the variable that holds it.
let v: [number | undefined, number] = [undefined, 1];
const [r0 = (v[1] = 50), r1] = v;
v = [undefined, 2];
const w = v;
const [z0 = (v = [3, 3])[0], z1] = v;
console.log(r0, r1, z0, z1, w === v);

// Swaps, also of the tuples themselves in an array.
const rows: [number, string][] = [[1, "a"], [2, "b"]];
const [ra, rb] = rows;
if (ra !== undefined && rb !== undefined) {
    [rows[0], rows[1]] = [rb, ra];
    [ra[0], rb[0]] = [rb[0], ra[0]];
}
console.log(rows, rows[0] === rb);

// In conditions, chains and nested literals.
const grid: [[number, number], [number, number]] = [[num("1", 1), num("2", 2)], [num("3", 3), num("4", 4)]];
grid[0][1] = grid[1][0] + (grid[1][0] = 9);
console.log(grid, grid[0][1] > 5 && grid[1][1] === 4);
flush("nested");
