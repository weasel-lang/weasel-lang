// Conversions between numbers and strings: String(x), toString(), Number(x),
// parseInt and parseFloat, as the specification defines them, and the
// globals NaN and Infinity.

// String(x) and toString() of numbers, strings and booleans.
const nums: number[] = [0, -0, 1, -1, 0.1 + 0.2, 1 / 3, 1e21, 1e-7, 123456789012345680000, 2 ** 53, -1.5e-10, NaN, Infinity, -Infinity, 5e-324];
for (const x of nums) {
    console.log(String(x), x.toString(), `${x}`, String(x) === x.toString());
}
const yes = 1 < 2;
const word: string = "word";
console.log(String(yes), String(!yes), yes.toString(), (!yes).toString(), String(word), word.toString(), String(), `[${String("")}]`);
console.log(String(42), (42).toString(), (2.5).toString(), String(-0) === "0", String(0.000001), String(0.0000001));
console.log(String(1 / 0) + String(-1 / 0), String(String(7)));

// Number(x) of strings: white space and line terminators trimmed, prefixes,
// signs, Infinity, empty strings and anything else.
const numberInputs: string[] = [
    "", " ", "\t\n\r\v\f", "\u00A0\u1680\u2000\u200A\u2028\u2029\u202F\u205F\u3000\uFEFF42\u3000", "\u180E", "\u200B1",
    "0", "-0", "+0", "00012", "1", "-1", "+1", " 12 ", "12abc", "abc", "1_000", "1,000", "1e3", "1E-3", "1e+3", "1e", "e1",
    ".5", "5.", "-.5", "+.5", ".", "-", "+", "+-1", "0x1F", "0X1f", "-0x1F", "+0x1F", "0x", "0xg", "0b101", "0B2", "0o17",
    "0o8", "-0b1", "017", "08", "Infinity", "-Infinity", "+Infinity", "infinity", "Infinityx", "NaN", "1e400", "-1e400",
    "1e-400", "5e-324", "2.4703282292062328e-324", "9007199254740993", "0.1", "0.30000000000000004", "123456789012345678901234567890",
    "0x20000000000001", "0x" + "f".repeat(300), "1".repeat(400), "１", "true", "null",
];
for (const s of numberInputs) {
    console.log(JSON_ish(s), Number(s), Object_is_negative_zero(Number(s)));
}
console.log(Number(true), Number(false), Number(), Number(42), Number(-0), Number(NaN), Number(Number("7")) + 1);

// parseFloat: the longest decimal prefix, no hexadecimal, Infinity with a sign.
for (const s of numberInputs) {
    console.log(JSON_ish(s), parseFloat(s), Object_is_negative_zero(parseFloat(s)));
}
console.log(parseFloat("3.14abc"), parseFloat("  -2.5e3x"), parseFloat("1e"), parseFloat("1e+"), parseFloat(".e1"), parseFloat("-.1e-1z"));
console.log(parseFloat("Infinityx"), parseFloat("-Infinity!"), parseFloat("Inf"), parseFloat("0x10"), parseFloat("1_5"), parseFloat("--1"));

// parseInt: white space, a sign, 0x for radix 0 or 16, digits up to the
// first character that is not one.
for (const s of numberInputs) {
    console.log(JSON_ish(s), parseInt(s), Object_is_negative_zero(parseInt(s)));
}
const radixInputs: string[] = ["", "0", "-0", "10", "-10", "0x1f", "0X1F", "-0x1f", "0b11", "zz", "Zz", "12.5", "  777", "1e3", "19", "-", "0x", "z1"];
const radixes: number[] = [0, -0, 2, 3, 8, 10, 16, 36, 1, 37, -1, NaN, Infinity, 2.9, 16.5, -16, 4294967306, 2 ** 32 + 16];
for (const s of radixInputs) {
    const row: string[] = [];
    for (const r of radixes) {
        row.push(String(parseInt(s, r)));
    }
    console.log(JSON_ish(s), row.join(" "));
}
let noRadix: number | undefined;
console.log(parseInt("0x10", noRadix), parseInt("10", undefined), Number.parseInt("077", 8), Number.parseFloat("2.5e-1x"));
noRadix = 2;
console.log(parseInt("101", noRadix));

// Large values: radix 10 and the powers of two round to the nearest number;
// the other radixes accumulate as V8 does.
const longDigits = "1234567890123456789012345678901234567890";
console.log(parseInt(longDigits), parseInt("9007199254740993"), parseInt("9".repeat(400)), parseInt("0".repeat(400) + "5"));
console.log(parseInt("1".repeat(60), 2), parseInt("1" + "0".repeat(52) + "1", 2), parseInt("f".repeat(20), 16), parseInt("v".repeat(15), 32));
console.log(parseInt("2".repeat(40), 3), parseInt("6".repeat(30), 7), parseInt("z".repeat(14), 36), parseInt("Z".repeat(20), 36));
console.log(parseInt("1234567", 36), parseInt("abcdefghijklmnop", 26), parseInt("12021012201", 3), parseInt("1".repeat(300), 3));

// NaN and Infinity.
const nan = NaN;
console.log(NaN, Infinity, -Infinity, nan !== nan, Infinity > 1e308, -Infinity < -1e308, 1 / Infinity, -1 / Infinity, Infinity - Infinity);
console.log(isNaN(nan), isNaN(Infinity), isFinite(Infinity), isFinite(-0), isFinite(NaN), isFinite(1e308 * 10));

// Order of evaluation: arguments left to right, conversions of values that
// a later argument changes.
let counter = 0;
function bump(): string {
    counter += 1;
    return String(counter);
}
let s = "5";
let v = 1;
console.log(Number(s) + Number((s = "7")), String(v) + String((v = 2)), Number(v) + (v = 3), String(s) + bump() + parseInt(bump()) + parseFloat(bump()));

function JSON_ish(s: string): string {
    return "[" + s.replaceAll("\u00A0", "<nbsp>").replaceAll("\n", "<lf>").replaceAll("\t", "<tab>") + "]";
}
function Object_is_negative_zero(x: number): boolean {
    return x === 0 && 1 / x < 0;
}
