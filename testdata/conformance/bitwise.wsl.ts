// The bitwise operators &, |, ^, ~ and the shifts <<, >> and >>> on numbers,
// and their compound assignments. The operands convert to 32-bit integers
// (ToInt32, or ToUint32 for the left operand of >>>), shift counts are taken
// modulo 32, and the result is a number.

const inf = 1 / 0;
const nan = 0 / 0;
const negZero = -0;
const values: number[] = [
    0, negZero, 1, -1, 5, -5, 5.7, -5.7, 0.5, -0.5, 255, 256,
    2147483647, 2147483648, -2147483648, -2147483649, 4294967295, 4294967296,
    4294967301, -4294967301, 2 ** 53, 2 ** 53 + 2, -(2 ** 53), 1e21, -1e21, 1.5e300,
    inf, -inf, nan,
];

for (const x of values) {
    console.log(x, "|0", x | 0, "~", ~x, "&", x & 0xff, x & -1, "|", x | 1, "^", x ^ -1, x ^ 0x55);
    console.log(x, "<<", x << 0, x << 1, x << 31, ">>", x >> 0, x >> 1, x >> 31, ">>>", x >>> 0, x >>> 1, x >>> 31);
}

// Shift counts: masked to 0…31 after ToUint32, so 32 is 0, 33 is 1, -1 is
// 31, and fractions, NaN and Infinity count as their ToUint32.
const counts: number[] = [0, 1, 31, 32, 33, 63, 64, -1, -31, -32, 1.9, -1.9, 4294967297, inf, nan];
for (const c of counts) {
    console.log("count", c, 1 << c, -1 << c, 0x40000000 >> c, -0x40000000 >> c, -1 >>> c, 0x80000000 >>> c);
}

// The results are numbers: negative zero never comes out, and >>> gives
// unsigned values.
console.log(-0 | 0, -0 & -1, -0 >>> 0, -0 << 3, 0 * -1 >> 1, -1 >>> 0, -1 >> 0, -2 >>> 1);

// Operations on constants (which weasel-ts computes at compile time).
console.log(4294967301 | 0, -1e21 | 0, 5.7 >>> 0, -5.7 >>> 0, 1 << 31, 1 << 32, -1 >>> 31, 2147483648 >> 0);
console.log(1e21 >>> 3, 0x80000000 & -1, 1.5e300 ^ 7, -1 << 33, 7 >> -1, 2 ** 32 + 2 >>> 1, -0.9 | 0, 0.9 | 0);

// Precedence: shifts bind tighter than comparisons and looser than '+';
// & binds tighter than ^, which binds tighter than |.
console.log(1 + 2 << 3, 1 << 2 + 3, 6 & 3 ^ 5 | 8, 6 | 3 ^ 5 & 8, (1 << 4) > 15, ~5 & 0xf);

// Compound assignments on variables.
let f = 0xf0;
f &= 0x3c;
console.log(f);
f |= 0x101;
console.log(f);
f ^= 0xff;
console.log(f);
f <<= 28;
console.log(f);
f >>= 4;
console.log(f);
f >>>= 1;
console.log(f);
let big = 4294967296 + 7;
big |= 0;
console.log(big);
let frac = -7.9;
frac >>>= 0;
console.log(frac);

// Compound assignments on array elements (which the checker must know to be
// numbers, under noUncheckedIndexedAccess).
const xs: number[] = [];
xs[0] = 1;
xs[0] |= 8;
xs[1] = 2;
xs[1] &= 3;
xs[2] = 3;
xs[2] ^= 1;
xs[3] = -4;
xs[3] <<= 2;
xs[4] = -5;
xs[4] >>= 1;
xs[5] = -6;
xs[5] >>>= 1;
console.log(xs[0], xs[1], xs[2], xs[3], xs[4], xs[5], (xs[5] >>>= 30), xs[5]);

// Compound assignments as values.
let v = 6;
console.log((v &= 3), (v |= 8), (v ^= 1), (v <<= 1), (v >>= 2), (v >>>= 1), v);

// Evaluation order: operands left to right.
let k = 12;
function setK(): number {
    k = 1;
    return 2;
}
console.log(k | setK(), k);
k = 12;
console.log(k & (k = 4), k);
k = 3;
k |= setK();
console.log(k);

// Typical uses: flags, masks and hashing.
const READ = 1 << 0, WRITE = 1 << 1, EXEC = 1 << 2;
let perms = READ | EXEC;
console.log((perms & WRITE) !== 0, (perms & EXEC) !== 0);
perms &= ~EXEC;
console.log(perms);
let hash = 0;
for (const code of [104, 101, 108, 108, 111]) {
    hash = (hash << 5) - hash + code;
    hash |= 0;
}
console.log(hash, hash >>> 0, (hash >>> 0) % 1000);
