// Functions that never return (WSL-T-0015): the result type never, written
// (function fail(…): never) or inferred (an arrow function that only
// throws), has no Go result. A call of one is a statement that does not
// complete, and where a value is expected (a '??' or '?:' operand, a
// returned value, an argument) it delivers nothing. The program ends with
// an uncaught exception thrown through such a call.

function fail(message: string): never {
    throw new Error(message);
}
const reject = (what: string) => {
    throw new TypeError(`rejected: ${what}`);
};
const parse = (s: string): number => {
    const n = Number(s);
    return Number.isNaN(n) ? fail(`not a number: ${s}`) : n;
};

function lookup(table: (number | undefined)[], i: number): number {
    const found = table[i] ?? fail(`no entry ${i}`);
    return found * 10;
}
function sign(n: number): string {
    switch (true) {
        case n > 0:
            return "+";
        case n < 0:
            return "-";
        case n === 0:
            return "0";
        case Number.isNaN(n):
            // A call of an inferred never function does not end the clause
            // for tsc, but it never returns: no fall-through.
            reject("NaN");
        default:
            fail("unreachable");
    }
}
function half(n: number): number {
    if (n % 2 === 0) {
        return n / 2;
    }
    return fail(`odd: ${n}`);
}
function twice(n: number): number {
    return n * 2;
}
function checked(n: number, max: number): number {
    if (n > max) {
        fail(`${n} > ${max}`);
    }
    return n;
}
const onFailure: (m: string) => never = fail;

const table: (number | undefined)[] = [1, undefined, 3];
console.log(parse("12"), lookup(table, 2), sign(-4), sign(0), half(8), checked(3, 5));
console.log(twice(table[0] ?? fail("empty")), [table[2] ?? onFailure("x"), parse("1.5")]);
let count = 0;
const counted = count > 0 ? count : reject !== undefined ? 7 : fail("unreachable");
console.log(counted);
for (const s of ["1", "2", "three", "4"]) {
    count += parse(s);
    console.log("count", count);
}

// WSL-T-0038: a variable of type never initialized by a call that never
// returns, and an exhaustiveness check over a literal union after a switch.
function failWith(m: string): never { throw new Error(m); }
function checkSign(n: number): number {
    if (n > 0) return n;
    const v = failWith("negative " + n);
    return v;
}
try { console.log(checkSign(2)); checkSign(-1); } catch (e) { if (e instanceof Error) console.log(e.message); }
type Letter = "a" | "b";
function letterName(k: Letter): string {
    switch (k) {
        case "a": return "A";
        case "b": return "B";
    }
    const rest: never = k;
    return `impossible ${rest}`;
}
console.log(letterName("a"), letterName("b"));
