// 'in' (WSL-T-0038): narrowing a union of data shapes without a
// discriminant, and testing whether an optional property is present on a
// single data shape (which exactOptionalPropertyTypes makes exact: a missing
// property is not one holding undefined).

// in
interface Fish { swim: number; name: string }
interface Bird { fly: number; name: string; wings?: number }
type Pet = Fish | Bird;
function move(p: Pet): string {
    if ("swim" in p) return p.name + " swims " + p.swim;
    return p.name + " flies " + p.fly + ("wings" in p ? " with " + p.wings : "");
}
const pets: Pet[] = [{ swim: 3, name: "nemo" }, { fly: 5, name: "tweety" }, { name: "polly", fly: 1, wings: 2 }];
for (const p of pets) console.log(move(p), "wings" in p, "name" in p, "fly" in p);
interface Opt { a: number; b?: string; c?: number[] }
const o1: Opt = { a: 1 };
const o2: Opt = { a: 1, b: "x", c: [1] };
console.log("b" in o1, "b" in o2, "c" in o1, "c" in o2, "a" in o1);
o1.b = "late";
console.log("b" in o1, o1);


type Shape3 = { r: number } | { w: number; h: number } | { side: number; label?: string };
function size(s: Shape3): number {
    if ("r" in s) return Math.PI * s.r * s.r;
    if ("w" in s) return s.w * s.h;
    return "label" in s ? s.side * 2 : s.side;
}
const s3: Shape3[] = [{ r: 1 }, { w: 2, h: 3 }, { side: 4 }, { side: 5, label: "five" }];
console.log(s3.map(size).map((n) => n.toFixed(2)).join(" "));
let calls = 0;
function pick(): Opt {
    calls++;
    return calls > 1 ? o2 : o1;
}
console.log("a" in pick(), "b" in pick(), calls);
const absent: Opt = { a: 2 };
const label3 = "c" in absent ? "has c" : "no c";
console.log(label3, !("c" in absent) && absent.a > 1);
