// Optional chaining (WSL-T-0033): a chain stops at the first receiver that
// is null or undefined and gives undefined; nothing after it is evaluated,
// arguments of a skipped call included.
interface Inner {
    c: number;
    s: string;
    xs: number[];
}
interface P {
    b: Inner;
    o?: Inner;
    f?: (x: number) => number;
    g: (x: number) => string;
    xs?: number[];
    n?: number | null;
}
const log: string[] = [];
function arg(v: number): number {
    log.push("arg" + v);
    return v;
}
function make(k: number): P | undefined {
    if (k === 0) {
        return undefined;
    }
    const p: P = { b: { c: k, s: "s" + k, xs: [k, k] }, g: (x) => "g" + x };
    if (k > 1) {
        p.f = (x) => x * k;
        p.xs = [1, 2, 3];
        p.o = { c: 9, s: "o", xs: [] };
        p.n = null;
    }
    if (k > 2) {
        p.n = 5;
    }
    return p;
}
for (const k of [0, 1, 2, 3]) {
    const a = make(k);
    console.log(a?.b.c, a?.o?.c, a?.b.s.repeat(2), a?.f?.(arg(1)), a?.g(arg(2)), a?.xs?.length, a?.xs?.[1], a?.b.xs.map((x) => x + 1), a?.n);
    console.log(log.join(","));
    log.splice(0);
    const r = a?.o?.s;
    let s2: string | undefined = "init";
    s2 = a?.b.s;
    console.log(r, s2, a?.b.c ?? -1, (a?.b.c ?? 0) + 1, a?.xs?.reduce((x, y) => x + y, 0), a?.xs?.indexOf(2));
    if (a?.o) {
        console.log("has o", a.o.c);
    }
    a?.f?.(arg(3));
    console.log(log.join(","));
    log.splice(0);
}

function deepest(p: P | undefined): number | undefined {
    return p?.o?.c;
}
console.log(deepest(make(0)), deepest(make(1)), deepest(make(2)));

// Chains through lists, with a receiver evaluated once.
interface Cell {
    v: number;
    next: Cell | null;
}
function list(n: number): Cell | null {
    log.push("list" + n);
    return n > 0 ? { v: n, next: list(n - 1) } : null;
}
const three = list(3);
log.splice(0);
console.log(three?.next?.next?.v, three?.next?.next?.next?.v, three?.next?.next?.next?.next?.v);
console.log(list(2)?.next?.v, log.join(","));
log.splice(0);

// Parentheses end a chain.
const deep: { a?: { b?: { c?: number } } } = { a: { b: {} } };
console.log(deep.a?.b?.c, deep.a?.b, (deep.a?.b)?.c);

// Optional calls, of functions that may be absent.
let cb: ((s: string) => void) | undefined;
cb?.("not called");
cb = (s) => console.log("called", s);
cb?.("yes");
interface Handlers {
    onDone?: () => void;
    format?: (s: string) => string;
}
const handlers: Handlers = { format: (s) => s + "!" };
handlers.onDone?.();
console.log(handlers.format?.("hi"));
function fnOrNull(k: number): ((x: number) => number) | null {
    return k > 0 ? (x) => x * 2 : null;
}
console.log(fnOrNull(0)?.(arg(4)), fnOrNull(1)?.(arg(5)), log.join(","));

// Members of strings, numbers, arrays and errors that may be absent.
function str(k: number): string | null {
    return k > 0 ? " padded " : null;
}
function num(k: number): number | undefined {
    return k > 0 ? k / 3 : undefined;
}
console.log(str(0)?.trim(), str(1)?.trim(), str(1)?.repeat(2).trim(), num(0)?.toFixed(2), num(1)?.toFixed(2));
const maybeList: number[] | null = [3, 1, 2];
maybeList?.push(4);
console.log(maybeList?.slice(1), maybeList?.find((x) => x > 2), maybeList?.join("-"));
function err(k: number): Error | undefined {
    return k > 0 ? new RangeError("boom") : undefined;
}
console.log(err(0)?.message, err(1)?.message, err(1)?.name);

// A variable that the checker has narrowed to a function by an assignment
// is still tested: a call may have reset it, which the checker does not see.
let handler: ((s: string) => void) | undefined;
function dropHandler(): void {
    handler = undefined;
}
handler = (s) => console.log("handled", s);
handler?.("first");
dropHandler();
handler?.("second");
