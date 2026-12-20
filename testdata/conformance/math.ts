// The Math functions whose results Go reproduces exactly, the Math
// constants, and the predicates and constants of Number.

const edges: number[] = [
    0, -0, NaN, Infinity, -Infinity, 0.5, -0.5, 0.49999999999999994, -0.49999999999999994, 0.4, -0.4, 0.6, -0.6,
    1.5, -1.5, 2.5, -2.5, 3.7, -3.7, 1 - 2 ** -53, 2 ** 52 - 0.5, 2 ** 52 + 1, -(2 ** 52) - 1, 2 ** 53 - 1, 2 ** 53, 2 ** 53 + 2,
    4294967295.5, -2147483648.5, 5e-324, -5e-324, 2.2250738585072014e-308, 1.7976931348623157e308, -1.7976931348623157e308,
    1e21, 123.456, 2, 4, 9, 0.25, 1e-300,
];
function sign0(x: number): string {
    return x === 0 && 1 / x < 0 ? "-0" : String(x);
}
for (const x of edges) {
    console.log(sign0(x), sign0(Math.floor(x)), sign0(Math.ceil(x)), sign0(Math.trunc(x)), sign0(Math.round(x)), sign0(Math.abs(x)), sign0(Math.sign(x)), sign0(Math.sqrt(x)));
}

// min and max: NaN wins, -0 is less than +0, variadic, with spread.
const pairs: number[] = [0, -0, NaN, 1, -1, Infinity, -Infinity];
for (const a of pairs) {
    const row: string[] = [];
    for (const b of pairs) {
        row.push(sign0(Math.min(a, b)), sign0(Math.max(a, b)));
    }
    console.log(sign0(a), row.join(" "));
}
const xs: number[] = [3, -0, 7, 0, -2.5];
const none: number[] = [];
console.log(Math.min(), Math.max(), Math.min(...none), Math.max(...none), Math.min(...xs), Math.max(...xs), Math.max(1, ...xs, 9), Math.min(4, ...xs, -7, ...xs));
console.log(Math.max(5), sign0(Math.min(-0)), Math.max(1, 2, 3, 4, 5, 6), Math.min(1, NaN, 3), Math.max(...xs, NaN), sign0(Math.max(-0, 0, -0)), sign0(Math.min(0, -0, 0)));

// hypot, computed as V8 computes it.
console.log(Math.hypot(), Math.hypot(3, 4), Math.hypot(-3), Math.hypot(1, 1), Math.hypot(1, 2, 3), Math.hypot(...xs), Math.hypot(NaN, Infinity), Math.hypot(NaN, 1));
console.log(Math.hypot(1e300, 1e300), Math.hypot(1e-300, 1e-300), Math.hypot(0, -0), Math.hypot(653.870402494478, -0.02832378706635085, 653.1242915038174));
console.log(Math.hypot(167496.6712641501, 0.025684875567888114, 165248.71146524628, 0.41541067691800293), Math.hypot(0.1, 0.2, 0.3, 0.4, 0.5));

// pow, the same operation as **.
console.log(Math.pow(2, 10), Math.pow(2, 0.5), Math.pow(-8, 1 / 3), Math.pow(NaN, 0), Math.pow(1, Infinity), Math.pow(-0, -1), Math.pow(10, -5) === 10 ** -5);

// The constants.
console.log(Math.PI, Math.E, Math.LN2, Math.LN10, Math.LOG2E, Math.LOG10E, Math.SQRT2, Math.SQRT1_2);
console.log(2 * Math.PI, Math.PI / 2, -Math.PI, Math.SQRT2 * Math.SQRT2, Math.SQRT1_2 * 2 === Math.SQRT2, Math.PI === 3.141592653589793, Math.E > 2.718281828459045);
console.log(Math.LN2 * Math.LOG2E, Math.LN10 * Math.LOG10E, 1 / Math.LN2 === Math.LOG2E, Math.round(Math.PI * 1e6) / 1e6, Math.PI / 0);

// Number's constants and predicates; the global isNaN and isFinite on numbers.
console.log(Number.MAX_SAFE_INTEGER, Number.MIN_SAFE_INTEGER, Number.EPSILON, Number.MAX_VALUE, Number.MIN_VALUE);
console.log(Number.POSITIVE_INFINITY, Number.NEGATIVE_INFINITY, Number.NaN, Number.MAX_SAFE_INTEGER + 1, Number.MAX_SAFE_INTEGER + 2, Number.MAX_VALUE * 2);
console.log(1 + Number.EPSILON > 1, 1 + Number.EPSILON / 2 > 1, Number.MIN_VALUE / 2, -Number.MIN_VALUE, Number.MAX_VALUE + 1 === Number.MAX_VALUE, Number.MIN_SAFE_INTEGER - 1);
for (const x of edges) {
    console.log(sign0(x), Number.isInteger(x), Number.isSafeInteger(x), Number.isFinite(x), Number.isNaN(x), isNaN(x), isFinite(x));
}

// Math.random: in [0, 1), and not always the same.
const draws: number[] = [];
for (let i = 0; i < 1000; i++) {
    draws.push(Math.random());
}
const inRange = draws.every((r) => r >= 0 && r < 1);
const distinct = draws.filter((r, i) => draws.indexOf(r) === i).length;
const dice = draws.map((r) => Math.floor(r * 6) + 1);
console.log(inRange, distinct > 990, dice.every((d) => d >= 1 && d <= 6 && Number.isInteger(d)), Math.min(...dice) >= 1, Math.max(...dice) <= 6);

// In expressions: the order of evaluation, rounding helpers.
let v = 2.5;
function bump(): number {
    v += 1;
    return v;
}
console.log(Math.max(v, bump(), v), Math.round(v) + Math.floor(bump()), Math.min(v, (v = -1)), Math.hypot(v, bump()));
const clamp = (x: number, lo: number, hi: number): number => Math.min(Math.max(x, lo), hi);
console.log(clamp(5, 0, 3), clamp(-1, 0, 3), clamp(NaN, 0, 3), Math.round(2.675 * 100) / 100, Math.round(-1.5), Math.trunc(-1e-300), Math.abs(-0) === 0);
