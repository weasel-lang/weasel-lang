// Narrowed reads (WSL-T-0026). In fresh nothing comes between the test, or the
// assignment, and the read, or only code that cannot change the reference: no
// read is checked. In stale a call or an alias may have changed it.
interface P { n: number; v: number | undefined; next: P | undefined }

let k: number | undefined = 1;
let cur: P | undefined = { n: 1, v: 2, next: undefined };
const o: P = { n: 1, v: 2, next: { n: 3, v: 4, next: undefined } };
const alias = o;
function clear(): void {
    k = undefined;
    cur = undefined;
}
function setN(p: P): void { p.n = 5; }

function fresh(xs: number[], d: Record<string, P>): number {
    let sum = 0;
    if (k !== undefined) {
        console.log("nothing is written");
        sum += k + 1;
    }
    if (cur !== undefined) {
        setN(cur);
        sum += cur.n;
        const p: P = cur;
        const { n } = p;
        sum += n;
    }
    if (o.v !== undefined && o.next) {
        o.n = o.v;
        setN(o.next);
        sum += o.v * 2 + o.next.n;
    }
    for (let i = 0; i < 2; i++) {
        const j = i;
        if (xs[j] !== undefined) { sum += xs[j]; }
        k = i;
        sum += k;
    }
    if (d["a"]) { sum += d["a"].n; }
    const copy = cur;
    if (copy) {
        clear();
        sum += copy.n;
    }
    return sum;
}

function stale(): void {
    k = 1;
    clear();
    console.log(k + 1, k > 0, k === undefined, `${k}`);
    if (cur) {
        clear();
        console.log(cur.n);
    }
    if (o.v !== undefined && o.next) {
        alias.v = undefined;
        alias.next = undefined;
        console.log(o.v * 2);
        const v: number = o.v;
        const p: P = o.next;
        console.log(v, p.n, o.next.n);
    }
}

console.log(fresh([1, 2], { a: o }));
stale();
