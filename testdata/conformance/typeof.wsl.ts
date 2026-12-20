// typeof as a value (WSL-T-0039), for every representation: numbers,
// strings, booleans, undefined, null ("object"), functions, arrays, data
// shapes, class instances, behavioural interfaces, unions of objects,
// errors and caught values; values that may be null or undefined, decided
// at run time; and typeof as a condition that narrows, compared with ===,
// !== and in a switch.

interface Pt {
    x: number;
}
interface Speaker {
    speak(): string;
}
class Dog implements Speaker {
    speak(): string {
        return "woof";
    }
}
class Cat {
    meow(): string {
        return "meow";
    }
}
type Pet = Dog | Cat;
type Shape = { kind: "c"; r: number } | { kind: "s"; a: number };

const fn = (a: number): number => a + 1;
console.log(typeof 1, typeof -0, typeof (0 / 0), typeof "s", typeof `t${1}`, typeof true, typeof !1);
console.log(typeof undefined, typeof null, typeof fn, typeof [1, 2], typeof { a: 1 }, typeof new Dog(), typeof new Error("e"));
console.log(typeof typeof 1, typeof fn(1), typeof (fn(1) > 1));

function kinds(i: number): void {
    const p: Pt | undefined = i === 0 ? { x: 1 } : undefined;
    const pn: Pt | null = i === 0 ? { x: 1 } : null;
    const pnu: Pt | null | undefined = i === 0 ? { x: 1 } : i === 1 ? null : undefined;
    const sp: Speaker | undefined = i === 0 ? new Dog() : undefined;
    const pet: Pet | null = i === 0 ? new Cat() : null;
    const sh: Shape | undefined = i === 0 ? { kind: "c", r: 1 } : undefined;
    const er: Error | null = i === 0 ? new RangeError("r") : null;
    const xs: number[] | null | undefined = i === 0 ? [1] : i === 1 ? null : undefined;
    const f: (() => number) | null | undefined = i === 0 ? () => 1 : i === 1 ? null : undefined;
    const n: number | undefined = i === 0 ? 1 : undefined;
    const s: string | null = i === 0 ? "s" : null;
    const b: boolean | null | undefined = i === 0 ? true : i === 1 ? null : undefined;
    console.log(i, typeof p, typeof pn, typeof pnu, typeof sp, typeof pet, typeof sh, typeof er, typeof xs, typeof f);
    console.log(i, typeof n, typeof s, typeof b);
    if (typeof pnu === "object" && pnu !== null) console.log("x", pnu.x);
    if (typeof f === "function") console.log("f()", f());
    if (typeof n === "number") console.log("n + 1", n + 1);
    if (typeof s !== "string") console.log("s is", s);
    if (typeof b === "boolean") console.log("!b", !b);
}
kinds(0);
kinds(1);
kinds(2);

// A caught value is an object (the subset throws errors only).
try {
    throw new TypeError("bad");
} catch (e) {
    console.log(typeof e, typeof e === "object", typeof e === "string");
    if (e instanceof Error) console.log(e.message);
}

// typeof as a value: stored, compared and switched on.
function describe(x: string | number | boolean | null | undefined): string {
    const t = typeof x;
    switch (t) {
        case "string":
        case "number":
            return t + "-like";
        case "boolean":
            return t;
        default:
            return t === "object" ? "null" : "undefined";
    }
}
console.log(describe("a"), describe(1), describe(false), describe(null), describe(undefined));

// switch (typeof x) narrows each case, with fallthrough and default.
function show(x: string | number | boolean | null | undefined): string {
    let out = "";
    switch (typeof x) {
        case "string":
            out += "string " + x.trim() + "; ";
        case "number":
            out += "string or number " + x + "; ";
            break;
        case "boolean":
            return "boolean " + (x ? "yes" : "no");
        case "undefined":
            return "undefined";
        default:
            return "null " + (x === null);
    }
    return out;
}
console.log(show(" a "), show(2), show(true), show(undefined), show(null));
