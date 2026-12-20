// Arithmetic follows JavaScript: IEEE 754 doubles, step by step.
let a = 7;
let b = 2;
console.log(a + b, a - b, a * b, a / b, a % b, a ** b);
console.log(-a, +a, ~a, ~-1, ~0, ~2.7, ~-2.7, ~4294967296, ~2147483648, ~(1 / 0));

// Division and remainder by zero, NaN and infinities.
const inf = 1 / 0;
const nan = 0 / 0;
console.log(1 / 0, -1 / 0, 0 / 0, 5 % 0, -5 % 2, 5 % -2, 5.5 % 2, -0 % 5, inf % 2, 5 % inf);
console.log(a / 0, -a / 0, a % 0, nan + 1, inf - inf, inf * 0);

// Constant expressions must round at every step, as JavaScript does.
console.log(0.1 + 0.2, 0.1 + 0.2 + 0.3, 0.1 + (0.2 + 0.3), 0.1 * 3, 1 - 0.9, 3 * 0.1);
console.log(1e308 * 10, -1e308 * 10, 1e308 + 1e308, 5e-324 / 2, 2 ** 1024, 2 ** -1075);
console.log(24 * 60 * 60, 7 / 2, 6 / 3, 1 / 3, 0 * -5, -0 + 0, -0 - 0, 3 - 5, (1 + 2) * 3, 1 + 2 * 3, 10 - 2 - 3);
console.log(9007199254740992 + 1, 9007199254740993 - 1, 123456789 * 987654321, 2 ** 53 + 1);
console.log(-(1 - 1), -(2 - 3), -(-0), +(-0), 0 / -3, -0 * 1);

// Exponentiation, including JavaScript's special cases.
console.log(2 ** 10, 2 ** 3 ** 2, (2 ** 3) ** 2, -(2 ** 2), (-2) ** 3, (-2) ** 2, 10 ** -2, 2 ** 0.5, 2 ** -0.5);
console.log(1 ** inf, (-1) ** inf, 1 ** -inf, 1 ** nan, nan ** 0, inf ** 0, inf ** -1, (-inf) ** 3, 0 ** -1, (-0) ** -1, (-8) ** (1 / 3));
console.log(1.5 ** 2.5, 0.5 ** 123.456, 3 ** 0.6119348903242194);

// Products are rounded before a sum (no fused multiply-add).
let p = 0.1;
let q = 10;
let r = -1;
console.log(p * q + r, r + p * q, p * q - 1, 1 - p * q);
let fused = p * q;
fused = fused + r;
console.log(fused);

// Precedence and parentheses.
console.log(a + b * 3, (a + b) * 3, a - b - 1, a - (b - 1), a / b / 2, a / (b / 2), -(a ** 2), (-a) ** 2);
