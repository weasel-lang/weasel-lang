// Number.prototype.toFixed: the digits are rounded from the exact binary
// value of the number, the larger candidate at an exact tie, and numbers of
// 1e21 and more are written as String(x).

const values: number[] = [
    0, -0, 1, -1, 0.5, -0.5, 1.5, -1.5, 2.5, -2.5, 3.5, 0.125, 0.375, -0.375, 1.005, 1.045, 1.255, 8.345, 10.235,
    0.1, 0.2, 0.1 + 0.2, 1 / 3, 2 / 3, -0.0001, 0.0005, 0.00049999999999999999, 123.456, -123.456, 1e-7, 5e-324, -5e-324,
    2 ** 52 + 0.5, 2 ** 53, 2 ** 53 + 2, 1e20, 1e20 + 0.5, 999999999999999900000, 1e21, -1e21, 1.7976931348623157e308,
    NaN, Infinity, -Infinity, 4.35, 0.000001, 1234.5678, 0.49999999999999994, 2.4999999999999996,
];
for (const x of values) {
    console.log(String(x), x.toFixed(), x.toFixed(0), x.toFixed(1), x.toFixed(2), x.toFixed(3), x.toFixed(10), x.toFixed(20));
}

// Up to 100 digits, the exact binary value.
console.log((0.1).toFixed(100));
console.log((5e-324).toFixed(100));
console.log((123.456).toFixed(55), (-1.25).toFixed(99));

// The digits argument is truncated: -0.9 is 0 and 100.9 is 100; NaN and
// undefined are 0.
let none: number | undefined;
console.log((2.5).toFixed(-0.9), (1.25).toFixed(1.9), (1.25).toFixed(NaN), (1.25).toFixed(undefined), (1.25).toFixed(none), (1e-10).toFixed(99.5));
none = 3;
console.log(Math.PI.toFixed(none), (-Math.PI).toFixed(none));

// Exact ties at many places: (2k + 1) / 2^m.
for (let m = 1; m <= 12; m++) {
    const row: string[] = [];
    for (let k = 0; k < 6; k++) {
        const x = (2 * k + 1) / 2 ** m;
        row.push(x.toFixed(m - 1), (-x).toFixed(m - 1));
    }
    console.log(row.join(" "));
}

// In expressions, on any receiver.
let price = 19.995;
const qty = 3;
console.log(`total ${(price * qty).toFixed(2)}`, (price + 0.005).toFixed(2), Number((price * qty).toFixed(1)) + 1);
console.log(String(price.toFixed(2) === "20.00"), [1.005, 2.675, 1.45].map((p) => p.toFixed(1)).join(" "));
let calls = 0;
function digits(): number {
    calls++;
    price = 1.5;
    return calls;
}
console.log(price.toFixed(digits()), price.toFixed(digits()), calls);
