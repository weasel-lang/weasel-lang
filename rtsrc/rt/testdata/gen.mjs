// Generates the Node.js reference tables that the tests of package rt read:
//
//   numbers.json  String(x), util.inspect(x), x | 0 and x >>> 0 for numbers
//   strings.json  length and s[i] of strings, as UTF-16 code units
//   console.json  what console.log and console.error write for argument lists
//   pow.json      x ** y
//
// Run it with the pinned Node.js (see README.md) from the repository root:
//
//   make rt-tables        or        node rtsrc/rt/testdata/gen.mjs
//
// The tests themselves do not need Node.js. The output is deterministic: the
// pseudo-random cases come from a fixed seed.
//
// Encodings: a number is the 16 hex digits of its IEEE 754 bits, so that -0,
// NaN and the infinities survive JSON. A string argument is {"s": string} if
// it is well-formed UTF-16 and {"u": [code units]} otherwise, because JSON
// decoders replace lone surrogates.

import { writeFileSync } from 'node:fs';
import { spawnSync } from 'node:child_process';
import { format, inspect } from 'node:util';

const dir = new URL('.', import.meta.url);

// ---- helpers ---------------------------------------------------------------

const view = new DataView(new ArrayBuffer(8));

function bits(x) {
  view.setFloat64(0, x);
  return view.getBigUint64(0).toString(16).padStart(16, '0');
}

function fromBits(b) {
  view.setBigUint64(0, b);
  return view.getFloat64(0);
}

// splitmix64: a small deterministic generator of 64-bit values.
let seed = 0x5eed0fdec0debeefn;
const mask = (1n << 64n) - 1n;
function next64() {
  seed = (seed + 0x9e3779b97f4a7c15n) & mask;
  let z = seed;
  z = ((z ^ (z >> 30n)) * 0xbf58476d1ce4e5b9n) & mask;
  z = ((z ^ (z >> 27n)) * 0x94d049bb133111ebn) & mask;
  return z ^ (z >> 31n);
}
function nextInt(n) { // uniform enough in [0, n)
  return Number(next64() % BigInt(n));
}
function nextFloat() { // in [0, 1)
  return Number(next64() >> 11n) / 2 ** 53;
}

function units(s) {
  const u = [];
  for (let i = 0; i < s.length; i++) u.push(s.charCodeAt(i));
  return u;
}

function isWellFormed(s) {
  return s.isWellFormed();
}

function encodeArg(v) {
  switch (typeof v) {
    case 'number': return { n: bits(v) };
    case 'string': return isWellFormed(v) ? { s: v } : { u: units(v) };
    case 'boolean': return { b: v };
    case 'undefined': return { undefined: true };
  }
  throw new Error(`unsupported argument ${v}`);
}

// write writes a table as JSON, one case per line.
function write(name, cases) {
  const lines = cases.map((c) => JSON.stringify(c));
  const text = `{"node": ${JSON.stringify(process.version)}, "cases": [\n${lines.join(',\n')}\n]}\n`;
  writeFileSync(new URL(name, dir), text);
}

// ---- numbers ---------------------------------------------------------------

const namedNumbers = [
  0, -0, NaN, Infinity, -Infinity, 1, -1, 0.1, 0.2, 0.1 + 0.2, 1 / 3, 2 / 3,
  123456789, 2 ** 31 - 1, 2 ** 31, -(2 ** 31), -(2 ** 31) - 1, 2 ** 32 - 1,
  2 ** 32, 2 ** 32 + 1, -(2 ** 32), 2 ** 53 - 1, 2 ** 53, 2 ** 53 + 2,
  -(2 ** 53), 2 ** 63, 2 ** 64, 2 ** 64 + 2 ** 12, 1e21, 1e21 - 2 ** 17,
  999999999999999900000, 1e20, 123456789012345680000, 1e-6, 1e-7, 1.5e-7,
  -1e-7, 0.000001, 0.0000012345, 123e-20, 1e300, -1e300, 1e308, 5e-324,
  -5e-324, Number.MAX_VALUE, Number.MIN_VALUE, Number.EPSILON,
  Number.MAX_SAFE_INTEGER, Number.MIN_SAFE_INTEGER, 2.2250738585072014e-308,
  100, 1000, 1e10, 1.5, -1.5, 2.5, 0.5, -0.5, 1.9, -1.9, 4294967295.5,
  -4294967296.5, 3.14159, 1.7976931348623157e308, 9.007199254740993e15,
  4.35, 0.000123, 1234.5678, 1e-5, 12345678901234567890,
];
for (let e = -12; e <= 25; e++) namedNumbers.push(10 ** e, -(10 ** e), 1.25 * 10 ** e);

const numbers = [...namedNumbers];
for (let i = 0; i < 300; i++) numbers.push(fromBits(next64())); // any bit pattern
for (let i = 0; i < 200; i++) { // decimal-looking values of every magnitude
  const digits = nextInt(10 ** (1 + nextInt(15)));
  const exp = nextInt(60) - 30;
  numbers.push((nextInt(2) ? -1 : 1) * digits * 10 ** exp);
}
for (let i = 0; i < 100; i++) numbers.push(nextFloat() * 2 ** (nextInt(80) - 10));
for (let i = 0; i < 50; i++) numbers.push(Math.floor(nextFloat() * 2 ** 40) - 2 ** 39);

write('numbers.json', numbers.map((x) => ({
  bits: bits(x),
  string: String(x),
  inspect: inspect(x),
  int32: x | 0,
  uint32: x >>> 0,
})));

// ---- strings ---------------------------------------------------------------

const namedStrings = [
  '', 'a', 'hello, world', '\0', '\x7f', '\x80', '\u00e9', 'a\u00e9', '\u07ff',
  '\u0800', '\u65e5\u672c\u8a9e', '\uffff', '\ufffd', '\u{10000}', '\u{1F600}',
  'a\u{1F600}b', '\u{1F600}\u{1F600}', '\u{10FFFF}', 'abc\u{1F600}',
  '\uD800', '\uDBFF', '\uDC00', '\uDFFF', 'a\uD800b', '\uDC00\uD800',
  'x\u{1F600}\uD83D', '\uD83D\uD83D\uDE00', '\uD83D\uDE00\uDE00',
];
const pieces = ['a', 'Z', ' ', '\u00e9', '\u20ac', '\u{1F600}', '\u{10FFFF}', '\uD83D', '\uDE00', '\uDBFF', '\uDC00'];
const strings = [...namedStrings];
for (let i = 0; i < 60; i++) {
  let s = '';
  for (let n = nextInt(12); n > 0; n--) s += pieces[nextInt(pieces.length)];
  strings.push(s);
}

write('strings.json', strings.map((s) => {
  const indexes = [-1, -0, 0.5, NaN, Infinity, s.length, s.length + 1];
  for (let i = 0; i < s.length; i++) indexes.push(i);
  return {
    units: units(s),
    length: s.length,
    at: indexes.map((i) => {
      const c = s[i];
      return { index: bits(i), unit: c === undefined ? null : c.charCodeAt(0) };
    }),
  };
}));

// ---- console ---------------------------------------------------------------

const numericStrings = [
  'abc', '12', ' 12 ', '0x10', '0X1f', '0o17', '0b101', '-0x10', '+0x10', '0x',
  '1e3', '1e', '1e+', '1e-2x', '.5', '-.5e-3x', '5.', '.', 'Infinity',
  '-Infinity', '+Infinity', 'infinity', 'Infinityx', '\t\n 42\u00a0',
  '\u2028 7 \u3000', '\ufeff8', '1_000', '', '  ', '+', '-', '00012', '0012.5',
  '1e400', '-1e400', '1e-400', '123456789012345678901234567890',
  '0x20000000000001', '0x20000000000003', '0x200000000000011',
  '0xFFFFFFFFFFFFFFFFFFFF', '9007199254740993', '-0', '+0', '0.0000001',
  '1.7976931348623157e309', '3.7x', '0b', '0o8', 'NaN', 'true',
];
const quoteStrings = [
  's', '', "it's", 'it\'s "q"', 'it\'s "q" `b`', 'it\'s "q" ${x}', '"',
  'a\\b\x7f\x85\x00\x1b\u00a0\u00e9', '\x07\b\t\n\v\f\r\x1f', '\uD800x\uDC00\u{1F600}',
  '\uD83D', 'tab\there', '\u2028\u0085\u009f\u00a0',
  'line one\nline two\n'.repeat(5), 'x'.repeat(76) + '\n', 'x'.repeat(77) + '\n',
  'x'.repeat(75), 'x'.repeat(200), '\n'.repeat(80), 'ab\n'.repeat(50) + 'tail',
  "it's\n".repeat(20) + 'x"y', 'a'.repeat(10000), 'b'.repeat(10001),
  'c'.repeat(10005), 'd'.repeat(9999) + '\u{1F600}e', 'e'.repeat(10000) + '\u{1F600}',
  'q\n'.repeat(5001),
];

const consoleCases = [
  [], ['hello'], [''], ['%s'], ['%d'], ['%c'], ['100%%'], ['\uD800'], ['a\uD83D\uDE00b\uDC00'],
  [true], [false], [undefined], [1, 2], [1, 'a'], ['a', 'b'], ['', 1], ['', ''],
  ['a', 1, true, undefined, -0], [1, '%s', 2], [undefined, '%d', 5],
  ['%d%%', 5], ['%%', 1], ['%s %s', 'a'], ['%x', 1], ['%', 1], ['%s%', 1],
  ['%-0', 1], ['x%%', 1, 2], ['%c', 'css'], ['a%cb', 'x', 'y'], ['%%%s', 'q'],
  ['%s%s%s', 1, 2], ['%%s', 1], ['%5d', 1], ['%\u00e9', 1], ['\u00e9%s', 1],
  ['%\u{1F600}', 1], ['\uD800%s', 1], ['%s', '%s'], ['%s:%s', 'a', '%d'],
  ['%c%c', 1], ['abc%', 1], ['%s', 'a', 'b', 'c'], ['%%', '%%'], ['%%%', 1],
  ['%s', true], ['%s', false], ['%s', undefined], ['%d', true], ['%d', false],
  ['%d', undefined], ['%i', true], ['%i', undefined], ['%f', false], ['%f', undefined],
  ['%j', true], ['%j', undefined], ['%o', true], ['%O', undefined], ['%o', -0],
  ['%s and %s', 'x', 3, 'rest', -0, true], ['%j %j', '\uD800', 'a"b\\c'],
  ['%s', 'x', -0], ['a', -0], ['%i %f %d %s %j %o %O %c|', 1.5, 1.5, 1.5, 1.5, 1.5, 1.5, 1.5, 1.5],
  ['%s', '\u{1F600}'],
];
for (const x of namedNumbers) {
  consoleCases.push([x]);
  for (const spec of ['%s', '%d', '%i', '%f', '%j', '%o']) consoleCases.push([spec, x]);
}
for (const s of numericStrings) {
  for (const spec of ['%d', '%i', '%f', '%s']) consoleCases.push([spec, s]);
}
for (const s of quoteStrings) {
  // %O and %o format primitives alike; long strings only need inspect's rules.
  const specs = s.length > 200 ? ['%o'] : ['%o', '%O', '%j'];
  for (const spec of specs) consoleCases.push([spec, s]);
  if (s.length <= 200) consoleCases.push([s, s]);
}

// The expected output of each case is util.format's result and a newline,
// encoded as UTF-8. Check that this is what console.log and console.error
// really write, by running all cases through them in a child process.
const expected = consoleCases.map((args) => Buffer.from(format(...args) + '\n', 'utf8'));
const child = `
const cases = JSON.parse(require('node:fs').readFileSync(0, 'utf8'));
const decode = (a) => 'n' in a ? (() => { const v = new DataView(new ArrayBuffer(8)); v.setBigUint64(0, BigInt('0x' + a.n)); return v.getFloat64(0); })()
  : 's' in a ? a.s : 'u' in a ? String.fromCharCode(...a.u) : 'b' in a ? a.b : undefined;
for (const c of cases) console.log(...c.map(decode));
for (const c of cases) console.error(...c.map(decode));
`;
const encodedCases = consoleCases.map((args) => args.map(encodeArg));
const run = spawnSync(process.execPath, ['-e', child], {
  input: JSON.stringify(encodedCases),
  maxBuffer: 1 << 30,
});
if (run.status !== 0) throw new Error(`child failed: ${run.stderr}`);
const all = Buffer.concat(expected);
if (!run.stdout.equals(all)) throw new Error('console.log output differs from util.format');
if (!run.stderr.equals(all)) throw new Error('console.error output differs from util.format');

write('console.json', encodedCases.map((args, i) => ({ args, out: expected[i].toString('utf8') })));

// ---- exponentiation ----------------------------------------------------------
//
// pow.json: x ** y. V8 computes it with the platform's C library (std::pow),
// which rounds correctly in all but a few cases; the special cases are
// JavaScript's own.

const powSpecial = [
  0, -0, 1, -1, 2, -2, 0.5, -0.5, 1.5, 3, -3, 10, 0.1, 1 / 3, 7, 1e10, 1e-10,
  2.5, -2.5, 123.456, 1e300, 5e-324, Infinity, -Infinity, NaN, 1.0000001,
  0.9999999, 2 ** 53, 2 ** 53 + 2, -(2 ** 53) - 2,
];
const pows = [];
for (const x of powSpecial) for (const y of powSpecial) pows.push([x, y]);
for (let i = 0; i < 2000; i++) pows.push([nextFloat() * 100 - 50, Math.floor(nextFloat() * 60) - 30]);
for (let i = 0; i < 2000; i++) pows.push([nextFloat() * 100, nextFloat() * 20 - 10]);
for (let i = 0; i < 500; i++) pows.push([nextFloat() * 2, nextFloat() * 2000 - 1000]);
for (let i = 0; i < 500; i++) pows.push([fromBits(next64()), nextFloat() * 4 - 2]);
write('pow.json', pows.map(([x, y]) => ({ x: bits(x), y: bits(y), pow: bits(x ** y) })));
