// A let without an initializer is undefined until it is assigned, whatever its type
// says (WSL-T-0027).

function attempt(name: string, f: () => void): void {
    try { f(); console.log(name, "no error"); }
    catch (e) {
        if (e instanceof Error) console.log(name, e.name, e.message, e instanceof TypeError, e instanceof RangeError);
        else console.log(name, "not an error");
    } finally { console.log(name, "finally"); }
}
function side(s: string, v: number): number { console.log("side", s); return v; }
// let without an initializer
let y: number;
let nn: number | null;
let u: number | undefined;
let str: string;
let bool: boolean;
let mix: string | number;
let arr: number[];
let arrn: number[] | null;
let obj: { v: number };
let fn: () => number;
let lit: "a" | "b";
let map: Map<string, number>;
function show(): void { console.log(y, nn, u, str, bool, mix, arr, arrn, obj, lit, map); }
function ops(): void {
    console.log(y + 1, y * 2, -y, y > 1, y === 1, !y, typeof y, `${y}`, y ? "t" : "f");
    console.log(typeof nn, nn === null, nn === undefined, nn ?? "d", typeof str, str === "x", `${str}`, "p" + str);
    console.log(typeof bool, !bool, bool ? 1 : 2, typeof mix, mix === 1, typeof arr, typeof obj, typeof fn, lit === "a");
    console.log(arr === undefined, obj === undefined, y === undefined);
}
show(); ops();
attempt("arr.length", () => { console.log(arr.length); });
attempt("arr[0]", () => { console.log(arr[0]); });
attempt("arr push", () => { arr.push(side("p", 1)); });
attempt("obj.v", () => { console.log(obj.v); });
attempt("obj.v=", () => { obj.v = side("v", 1); });
attempt("fn()", () => { console.log(fn()); });
attempt("str.m", () => { console.log(str.trim()); });
attempt("map.get", () => { console.log(map.get("a")); });
attempt("for of", () => { for (const x of arr) console.log(x); });
attempt("dest", () => { const { v } = obj; console.log(v); });
attempt("spread", () => { console.log([...arr]); });
function sws(): void { switch (lit) { case "a": console.log("A"); break; case "b": console.log("B"); break; default: console.log("neither"); } }
sws();
function bump(): void { y += 1; }
attempt("bump", bump); show();
y = 1; nn = 2; u = 3; str = "s"; bool = true; mix = "m"; arr = [1]; arrn = [2]; obj = { v: 9 }; fn = () => 5; lit = "b"; map = new Map([["a", 1]]);
show(); ops(); bump(); show(); sws();
attempt("fn()", () => { console.log(fn(), arr[0], obj.v, map.get("a")); });
nn = null; arrn = null; show();
// in a function
function counter(): () => number {
    let c: number;
    const next = (): number => { c++; return c; };
    console.log(next());
    c = 5;
    return next;
}
const cc = counter(); console.log(cc(), cc());
function branches(k: boolean): number { let v: number; if (k) { v = 1; } else { v = 2; } const g = (): number => v * 2; v++; return g(); }
console.log(branches(true), branches(false));
for (let i = 0; i < 2; i++) { let q: number; const g = (): void => { console.log("q", q); }; g(); q = i; g(); }
function mixed(): void { if (typeof mix === "string") console.log("S", mix.trim()); else if (typeof mix === "number") console.log("N", mix + 1); else console.log("other"); }
mixed();
