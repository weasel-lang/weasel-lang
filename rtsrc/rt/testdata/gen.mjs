// Generates the Node.js reference tables that the tests of package rt read:
//
//   numbers.json  String(x), util.inspect(x), x | 0 and x >>> 0 for numbers
//   console.json  what console.log and console.error write for argument lists
//   pow.json      x ** y
//   inspect.json  what console.log writes for arguments that are null or
//                 arrays (util.inspect's layout of arrays)
//   arrays.json   Array.prototype methods: the index arguments of at,
//                 indexOf, lastIndexOf, includes, slice, fill and splice,
//                 and join and sort without a comparator
//   sort.json     Array.prototype.sort with comparators: the sequence of
//                 comparator calls V8 makes, and the result
//   strings.json  String.prototype methods (includes, startsWith, endsWith,
//                 replace, replaceAll, split, trim, trimStart, trimEnd,
//                 repeat) and the comparison s < t
//   numconv.json  Number, parseFloat, parseInt, toFixed and Math functions
//   objects.json  what console.log writes for arguments that are or hold
//                 objects (util.inspect's layout of objects, circular
//                 references, and %s, %j, %o, %O, %d of objects)
//
// Run it with the pinned Node.js (see README.md) from the repository root:
//
//   make rt-tables        or        node rtsrc/rt/testdata/gen.mjs
//
// The tests themselves do not need Node.js. The output is deterministic: the
// pseudo-random cases come from a fixed seed.
//
// Encodings: a number is the 16 hex digits of its IEEE 754 bits, so that -0,
// NaN and the infinities survive JSON. A string argument is {"s": string}. It
// must be well-formed UTF-16: weasel-ts strings are UTF-8 and cannot hold a
// lone surrogate (WSL-A-0004). null is {"null": true} and an array
// {"a": [elements]}. In objects.json, an object is {"o": [[name, value],
// ...], "id": n}, with "name": its class name if it has one, and each array
// has an "id" too; an array or object met again (in the same argument
// list) is {"ref": n}, so that circular structures survive JSON.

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

function encodeArg(v, ids) {
  switch (typeof v) {
    case 'number': return { n: bits(v) };
    case 'string':
      if (!v.isWellFormed()) throw new Error(`string argument with a lone surrogate: ${JSON.stringify(v)}`);
      return { s: v };
    case 'boolean': return { b: v };
    case 'undefined': return { undefined: true };
    case 'object':
      if (v === null) return { null: true };
      if (ids !== undefined) {
        if (ids.has(v)) return { ref: ids.get(v) };
        const id = ids.size;
        ids.set(v, id);
        if (Array.isArray(v)) return { a: v.map((e) => encodeArg(e, ids)), id };
        const o = { o: Object.entries(v).map(([k, e]) => [k, encodeArg(e, ids)]), id };
        if (v.constructor !== Object) o.name = v.constructor.name;
        return o;
      }
      if (Array.isArray(v)) return { a: v.map((e) => encodeArg(e)) };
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

// ---- strings ----------------------------------------------------------------
//
// The table of string length and indexing is gone with those operations
// (WSL-A-0004), but its pseudo-random draws are kept, so that the tables
// generated after it (pow.json) stay the same.

for (let i = 0; i < 60; i++) {
  for (let n = nextInt(12); n > 0; n--) nextInt(11);
}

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
  'a\\b\x7f\x85\x00\x1b\u00a0\u00e9', '\x07\b\t\n\v\f\r\x1f', 'x\u{1F600}\u{10FFFF}',
  'tab\there', '\u2028\u0085\u009f\u00a0',
  'line one\nline two\n'.repeat(5), 'x'.repeat(76) + '\n', 'x'.repeat(77) + '\n',
  'x'.repeat(75), 'x'.repeat(200), '\n'.repeat(80), 'ab\n'.repeat(50) + 'tail',
  "it's\n".repeat(20) + 'x"y', 'a'.repeat(10000), 'b'.repeat(10001),
  'c'.repeat(10005), 'd'.repeat(9999) + '\u{1F600}e', 'e'.repeat(10000) + '\u{1F600}',
  'f'.repeat(9998) + '\n\u{1F600}', 'g'.repeat(9998) + "'\u{1F600}", 'q\n'.repeat(5001),
];

const consoleCases = [
  [], ['hello'], [''], ['%s'], ['%d'], ['%c'], ['100%%'], ['a\uD83D\uDE00b'],
  [true], [false], [undefined], [1, 2], [1, 'a'], ['a', 'b'], ['', 1], ['', ''],
  ['a', 1, true, undefined, -0], [1, '%s', 2], [undefined, '%d', 5],
  ['%d%%', 5], ['%%', 1], ['%s %s', 'a'], ['%x', 1], ['%', 1], ['%s%', 1],
  ['%-0', 1], ['x%%', 1, 2], ['%c', 'css'], ['a%cb', 'x', 'y'], ['%%%s', 'q'],
  ['%s%s%s', 1, 2], ['%%s', 1], ['%5d', 1], ['%\u00e9', 1], ['\u00e9%s', 1],
  ['%\u{1F600}', 1], ['\u{1F600}%s', 1], ['%s', '%s'], ['%s:%s', 'a', '%d'],
  ['%c%c', 1], ['abc%', 1], ['%s', 'a', 'b', 'c'], ['%%', '%%'], ['%%%', 1],
  ['%s', true], ['%s', false], ['%s', undefined], ['%d', true], ['%d', false],
  ['%d', undefined], ['%i', true], ['%i', undefined], ['%f', false], ['%f', undefined],
  ['%j', true], ['%j', undefined], ['%o', true], ['%O', undefined], ['%o', -0],
  ['%s and %s', 'x', 3, 'rest', -0, true], ['%j %j', '\u{1F600}', 'a"b\\c'],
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
const child = `
const cases = JSON.parse(require('node:fs').readFileSync(0, 'utf8'));
let refs;
const decode = (a) => 'n' in a ? (() => { const v = new DataView(new ArrayBuffer(8)); v.setBigUint64(0, BigInt('0x' + a.n)); return v.getFloat64(0); })()
  : 's' in a ? a.s : 'u' in a ? String.fromCharCode(...a.u) : 'b' in a ? a.b : 'null' in a ? null
  : 'ref' in a ? refs.get(a.ref)
  : 'a' in a ? (() => { const r = []; if ('id' in a) refs.set(a.id, r); for (const e of a.a) r.push(decode(e)); return r; })()
  : 'o' in a ? (() => {
    const r = a.name === undefined ? {} : new ({ [a.name]: class {} })[a.name]();
    refs.set(a.id, r);
    for (const [k, e] of a.o) r[k] = decode(e);
    return r;
  })()
  : undefined;
const args = (c) => { refs = new Map(); return c.map(decode); };
for (const c of cases) console.log(...args(c));
for (const c of cases) console.error(...args(c));
`;

// consoleTable checks that console.log and console.error write util.format's
// result for each case and writes the table.
function consoleTable(name, cases, withIds = false) {
  const expected = cases.map((args) => Buffer.from(format(...args) + '\n', 'utf8'));
  const encodedCases = cases.map((args) => {
    const ids = withIds ? new Map() : undefined;
    return args.map((a) => encodeArg(a, ids));
  });
  const run = spawnSync(process.execPath, ['-e', child], {
    input: JSON.stringify(encodedCases),
    maxBuffer: 1 << 30,
  });
  if (run.status !== 0) throw new Error(`child failed: ${run.stderr}`);
  const all = Buffer.concat(expected);
  if (!run.stdout.equals(all)) throw new Error(`${name}: console.log output differs from util.format`);
  if (!run.stderr.equals(all)) throw new Error(`${name}: console.error output differs from util.format`);
  write(name, encodedCases.map((args, i) => ({ args, out: expected[i].toString('utf8') })));
}

consoleTable('console.json', consoleCases);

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

// ---- arrays and null ---------------------------------------------------------
//
// inspect.json: console.log of null, undefined and arrays, which util.inspect
// lays out: on one line or one entry per line, grouped in columns when there
// are more than six entries, to depth 2, and 100 elements at most. Strings in
// arrays are ASCII or from U+00A0 to U+052F: the runtime does not have the
// display widths of other characters (see displayWidth).

const range = (n, f) => Array.from({ length: n }, (_, i) => f(i));
const inspectCases = [
  [null], [undefined, null], ['%s', null], ['%d', null], ['%i', null], ['%f', null],
  ['%j', null], ['%o', null], ['%O', null], ['%c|', null], ['a', null, 'b'],
  [[]], [[1, null, undefined]], [[null]], [[undefined]], [['a', "it's", '']],
  [[true, false]], [[-0, 0, NaN, Infinity, -1.5e300]], [[[]]], [[[], [[]], [[[]]], [[[[]]]]]],
  [[[[[1]]]]], [[[[[]]]]], [[1, [2, [3, [4, [5]]]]]], [[[1, 2], [3, [4]]]],
  [[[[1]], [[2]], [[3]]]], [[[[[1, 2, 3]]]]],
  [range(6, (i) => i)], [range(7, (i) => i)], [range(26, (i) => i * 7)],
  [range(100, (i) => i)], [range(101, (i) => i)], [range(102, (i) => i)], [range(250, (i) => -i)],
  [range(7, (i) => 'x'.repeat(i))], [range(30, (i) => 'w' + i)], [range(8, (i) => i % 2 ? null : i)],
  [range(10, (i) => [i, i + 1])], [range(7, (i) => (i % 3 ? undefined : 'u'))],
  [range(20, (i) => 'é' + 'x'.repeat(i % 5))], [range(9, (i) => 'Ωμέγα' + i)], [range(9, (i) => 'e\u0301' + i)],
  [range(9, (i) => 'Привет' + i)], [range(9, (i) => 'soft\u00ad' + i)], [range(9, (i) => '\u00a0' + i)],
  [['x'.repeat(80)]], [['y'.repeat(70), 'z']], [['line one\nline two\n'.repeat(4)]],
  [[['a'.repeat(60) + '\n' + 'b'.repeat(20)]]], [range(3, () => 'q'.repeat(30))],
  [range(7, () => range(7, (i) => i))], [range(3, () => range(3, () => range(3, (i) => i)))],
  ['%s', [1, [2, [3]], 'a', null, undefined]], ['%d', [5]], ['%d', []], ['%d', [1, 2]], ['%d', [null]],
  ['%d', [[' 7 ']]], ['%i', ['12.5px', 3]], ['%f', [[1.5], 2]], ['%j', [1, null, undefined, NaN, 'a"', [-0, Infinity]]],
  ['%o', [1, 2, 3]], ['%o', []], ['%o', [[1, [2, [3, [4, [5, [6]]]]]]]], ['%o', range(8, (i) => i)],
  ['%o', range(101, (i) => i)], ['%O', [[[[1]]]]], ['%c%s', [1], [2]], ['%s %s', [], [[]]],
  ['xs:', [1, null], 'n:', null], [[1], [2], null, undefined],
];

function randomString() {
  const kinds = nextInt(10);
  const alphabet = kinds < 6 ? 'abcdefghij0123456789 ' : kinds < 8 ? "AZaz'\"`\\${}\n\t" : 'éßøΩЖж\u0301\u00ad';
  let n = nextInt(10) < 8 ? nextInt(12) : 60 + nextInt(60);
  let s = '';
  while (n-- > 0) s += alphabet[nextInt(alphabet.length)];
  return s;
}
function randomElement(depth) {
  switch (nextInt(depth < 4 ? 9 : 8)) {
    case 0: return nextInt(1000);
    case 1: return (nextInt(2) ? -1 : 1) * nextFloat() * 10 ** (nextInt(30) - 10);
    case 2: return [0, -0, NaN, Infinity, -Infinity][nextInt(5)];
    case 3: case 4: return randomString();
    case 5: return nextInt(2) === 1;
    case 6: return null;
    case 7: return undefined;
    default: return randomArray(depth + 1);
  }
}
function randomArray(depth) {
  const sizes = [nextInt(4), nextInt(9), nextInt(30), 95 + nextInt(15)];
  // Large arrays only at the top: nested ones would make the table huge.
  const n = sizes[nextInt(depth === 0 ? 4 : 2)];
  // Arrays of one kind of element are common, and grouped differently.
  if (nextInt(3) === 0) {
    const make = [() => nextInt(100000), () => randomString(), () => null, () => randomArray(depth + 1)][nextInt(depth < 2 ? 4 : 3)];
    return range(n, make);
  }
  return range(n, () => randomElement(depth));
}
for (let i = 0; i < 400; i++) {
  const spec = ['', '', '', '', '%s', '%o', '%j', '%d'][nextInt(8)];
  inspectCases.push(spec === '' ? [randomArray(0)] : [spec, randomArray(0)]);
}
consoleTable('inspect.json', inspectCases);

// ---- array methods -------------------------------------------------------------
//
// arrays.json: each case applies the method op to a copy of the array a with
// the arguments args, and gives the result (out) and the array afterwards
// (after). An omitted argument is left out of args.

const indices = [0, 1, 2, 2.5, 2.9, -1, -2.5, -0.5, -0, NaN, Infinity, -Infinity, 4, 5, 6, -5, -6, 1e300, -1e300];
const arrayCases = [];
function arrayCase(op, a, ...args) {
  const b = a.slice();
  const out = b[op](...args);
  arrayCases.push({ op, a: encodeArg(a), args: args.map(encodeArg), out: encodeArg(out), after: encodeArg(b) });
}
const five = [10, 20, 30, 40, 50];
const dups = [1, NaN, -0, 'x', 1, 0, NaN, 'x'];
for (const i of indices) {
  arrayCase('at', five, i);
  for (const v of [1, NaN, 0, -0, 'x']) {
    arrayCase('indexOf', dups, v, i);
    arrayCase('lastIndexOf', dups, v, i);
    arrayCase('includes', dups, v, i);
  }
  arrayCase('slice', five, i);
  arrayCase('splice', five, i);
  arrayCase('fill', five, 0, i);
  for (const j of indices) {
    arrayCase('slice', five, i, j);
    arrayCase('fill', five, 0, i, j);
    arrayCase('splice', five, i, j);
    arrayCase('splice', five, i, j, 7, 8);
  }
}
for (const v of [1, NaN, 0, 'x', 'y']) {
  arrayCase('indexOf', dups, v);
  arrayCase('lastIndexOf', dups, v);
  arrayCase('includes', dups, v);
}
for (const a of [[], [1], [1, 2, 3, 4, 5, 6]]) {
  arrayCase('slice', a);
  arrayCase('at', a, 0);
  arrayCase('indexOf', a, 1);
  arrayCase('lastIndexOf', a, 6);
}

const joinable = [
  [], [1], [1, 2, 3], [-0, 0, NaN, Infinity, -Infinity, 1e21, 1e-7, 0.1 + 0.2],
  [true, false], ['a', '', 'b'], [null, undefined, 1, null], [[1, 2], [3, [4, [5, null]]], [], [undefined]],
  ['é', '😀', 'a,b'],
];
for (const a of joinable) {
  arrayCase('join', a);
  arrayCase('join', a, '');
  arrayCase('join', a, ' - ');
}

// Sorting without a comparator: by the string forms, in UTF-16 code-unit
// order, undefined last.
const sortable = [
  [], [10, 9, 1], [3, 20, 100, -1, -0, 0, NaN, Infinity, -Infinity, 1e21, 1e-7, 2e-7, 5, 0.5],
  [true, false, true], ['b', 'a', 'B', 'A', '', 'aa', 'a ', 'ä', 'é', 'e\u0301'],
  ['\uFF61', '😀', '\uE000', '\uFFFF', 'z', '\u{10000}', '\u{1F600}', '\u{10FFFF}', 'ö', 'ö😀', 'ö\uFF61'],
  [3, undefined, 1, null, undefined, 'null', 'nulm', 'nulk'],
  [[2, 1], [1, 10], [1, 9], [], [null], [undefined], [1, [2]]],
];
const sortAlphabet = ['a', 'b', 'A', 'é', 'ß', 'Ω', '\u0301', '\uE000', '\uFF61', '\uFFFF', '😀', '\u{10000}', '\u{1F600}', '0', ' ', '~'];
for (let i = 0; i < 200; i++) {
  sortable.push(range(nextInt(12), () => {
    if (nextInt(6) === 0) return nextInt(3) === 0 ? undefined : nextInt(1000);
    return range(nextInt(4), () => sortAlphabet[nextInt(sortAlphabet.length)]).join('');
  }));
}
for (const a of sortable) arrayCase('sort', a);

write('arrays.json', arrayCases);

// ---- sort with a comparator ----------------------------------------------------
//
// sort.json: each case sorts the integers a with the comparator named cmp
// (see comparators) and gives the number of comparator calls, the FNV-1a
// hash (32 bits, hex) of the calls written as "x,y;" each, and the hash of
// the result joined with ",". The calls are those of V8's TimSort; matching them
// exercises its binary insertion sort, runs, merges and galloping.

const comparators = {
  asc: (a, b) => a - b,
  desc: (a, b) => b - a,
  mod7: (a, b) => (a % 7) - (b % 7), // many equal keys: stability
  tens: (a, b) => Math.trunc(a / 10) - Math.trunc(b / 10),
  neg1: () => -1, // inconsistent
  pos1: () => 1,
  gt: (a, b) => (a > b ? 1 : -1), // inconsistent for equal elements
  nan: (a, b) => (a % 3 === 0 ? NaN : a - b),
  mix: (a, b) => ((a * 31 + b * 17) % 5) - 2, // inconsistent, deterministic
};
function fnv1a(text) {
  let h = 0x811c9dc5;
  for (let i = 0; i < text.length; i++) {
    h ^= text.charCodeAt(i);
    h = Math.imul(h, 0x01000193);
  }
  return (h >>> 0).toString(16).padStart(8, '0');
}
const sortCases = [];
function sortCase(cmp, a) {
  let calls = '';
  let n = 0;
  const f = comparators[cmp];
  const sorted = a.slice().sort((x, y) => {
    calls += `${x},${y};`;
    n++;
    return f(x, y);
  });
  sortCases.push({ cmp, a: a.join(','), calls: n, hash: fnv1a(calls), out: fnv1a(sorted.join(',')) });
}
const names = Object.keys(comparators);
function shapedArray(n) {
  switch (nextInt(6)) {
    case 0: return range(n, () => nextInt(1000));
    case 1: return range(n, () => nextInt(8)); // many equal keys
    case 2: return range(n, (i) => i + (nextInt(10) === 0 ? nextInt(50) : 0)); // nearly ascending
    case 3: return range(n, (i) => n - i + (nextInt(10) === 0 ? nextInt(50) : 0)); // nearly descending
    case 4: { // runs, ascending and descending
      const out = [];
      while (out.length < n) {
        const len = 1 + nextInt(80);
        const start = nextInt(1000);
        const down = nextInt(2) === 0;
        for (let i = 0; i < len && out.length < n; i++) out.push(down ? start - i : start + i);
      }
      return out;
    }
    default: return range(n, (i) => (i % 2 ? i : 1000 - i)); // interleaved
  }
}
for (const n of [0, 1, 2, 3, 5, 7, 8, 9, 31, 32, 33, 63, 64, 65]) {
  for (const cmp of names) sortCase(cmp, shapedArray(n));
}
for (let i = 0; i < 120; i++) {
  sortCase(names[nextInt(names.length)], shapedArray(nextInt(301)));
}
for (const n of [1000, 2000]) {
  for (const cmp of ['asc', 'mod7', 'gt', 'mix']) {
    // Long ascending and descending runs, and many equal keys, so that the
    // merges gallop.
    const a = [];
    while (a.length < n) {
      const len = 50 + nextInt(400);
      const start = nextInt(5000);
      const down = nextInt(3) === 0;
      for (let i = 0; i < len && a.length < n; i++) a.push(down ? start - i : start + (nextInt(4) === 0 ? 0 : i));
    }
    sortCase(cmp, a);
  }
}
write('sort.json', sortCases);

// ---- string methods ------------------------------------------------------------
//
// strings.json: each case applies the method op to the string s with the
// arguments args (strings, or a number for repeat) and gives the result out
// (a string, a boolean, an array of strings, or -1, 0 or 1 for compare,
// which is s < t), or error, the message of the RangeError it throws, or
// lone: true where the result holds a lone surrogate, which weasel-ts cannot
// represent and traps on.

const stringCases = [];
function stringCase(op, s, ...args) {
  let out;
  try {
    switch (op) {
      case 'compare': out = s < args[0] ? -1 : s > args[0] ? 1 : 0; break;
      default: out = s[op](...args);
    }
  } catch (e) {
    stringCases.push({ op, s, args, error: String(e) });
    return;
  }
  const strs = Array.isArray(out) ? out : typeof out === 'string' ? [out] : [];
  if (strs.some((x) => !x.isWellFormed())) {
    stringCases.push({ op, s, args, lone: true });
    return;
  }
  stringCases.push({ op, s, args, out });
}
const texts = [
  '', 'a', 'b', 'ab', 'aa', 'aaa', 'abcabc', 'A', 'é', 'e\u0301', '\u0301', 'héllo wörld', 'ß',
  '😀', 'a😀b😀', '😀😀', '\u{10000}', '\u{10FFFF}', '\uE000', '\uFF61', '\uFFFF', '\uFFFD', '\u07FF', '\u0800',
  ',', ',a,,b,', 'a, b, c', '$', 'x$&y', '$$', "$'", '$`', '$1', '$<n>', 'a$', ' \t a b \n', '\u00A0x\u3000',
  '\uFEFFx\u2028', '\u200Bx\u180E', '\u0085x',
];
const pairTexts = [
  '', 'a', 'ab', 'aa', 'abcabc', 'A', 'é', 'e\u0301', '\u0301', 'héllo wörld', '😀', 'a😀b😀', '😀😀',
  '\u{10000}', '\u{10FFFF}', '\uE000', '\uFF61', '\uFFFF', '\u07FF', '\u0800', ',a,,b,', '$',
];
for (const s of pairTexts) {
  for (const t of pairTexts) {
    for (const op of ['includes', 'startsWith', 'endsWith', 'compare']) stringCase(op, s, t);
  }
}
const patterns = ['', 'a', 'ab', 'aa', 'b', 'é', '😀', '\u0301', ',', '$', 'zz'];
const replacements = ['', '-', '[$`|$&|$\']', '$1$0$<n>$$$a$', '$$$&$', '😀', '$&', "$'$`", "$'-$&$`"];
for (const s of ['', 'aaa', 'abcabc', 'e\u0301e', 'a😀b😀', ',a,,b,', 'x$y', 'aé\uFF61']) {
  for (const p of patterns) {
    for (const r of replacements) {
      stringCase('replace', s, p, r);
      stringCase('replaceAll', s, p, r);
    }
  }
}
for (const s of texts) {
  for (const sep of ['', ',', 'a', 'aa', ', ', 'é', '😀', '\u0301', '$', 'zz', s]) stringCase('split', s, sep);
}
const spaces = [];
for (let c = 0; c <= 0x3000; c++) {
  if (/\s/.test(String.fromCodePoint(c)) || c === 0x180E || c === 0x200B || c === 0x85) spaces.push(String.fromCodePoint(c));
}
spaces.push('\uFEFF');
for (const s of [...texts, spaces.join(''), `${spaces.join('')}x y${spaces.join('')}`, ...spaces.map((w) => `${w}x${w}`)]) {
  for (const op of ['trim', 'trimStart', 'trimEnd']) stringCase(op, s);
}
for (const s of ['', 'ab', 'é😀']) {
  for (const n of [0, -0, 1, 2, 3, 2.9, -0.5, -1e-7, NaN, -1, -1.5, -1e21, Infinity, -Infinity, 1e10, 2 ** 28, 1e300]) {
    stringCase('repeat', s, n);
  }
}
write('strings.json', stringCases.map((c) => ({
  ...c,
  args: c.args.map(encodeArg),
  ...(typeof c.out === 'string' || Array.isArray(c.out) ? { out: encodeArg(c.out) } : {}),
})));

// ---- number conversions and Math ------------------------------------------------
//
// numconv.json: each case applies op to the arguments args and gives the
// result out (a number, or a string for toFixed), or error, the message of
// the RangeError it throws. The ops: Number(s), parseFloat(s), parseInt(s)
// and parseInt(s, radix) (args [s] or [s, radix]), x.toFixed(digits) (args
// [x, digits]), and Math.round, floor, ceil, trunc, abs, sign, sqrt, min,
// max and hypot. A parseInt case whose radix is neither 10 nor a power of
// two and whose result is 2^53 or more records process.arch: V8 rounds such
// results differently on arm64 and on x64 (see fusedParseInt in number.go).

const numCases = [];
function numCase(op, args, f) {
  let out;
  try {
    out = f();
  } catch (e) {
    numCases.push({ op, args: args.map(encodeArg), error: String(e) });
    return;
  }
  const c = { op, args: args.map(encodeArg), out: encodeArg(out) };
  if (op === 'parseInt' && args.length > 1 && ![2, 4, 8, 10, 16, 32].includes(args[1] | 0) && Math.abs(out) >= 2 ** 53) {
    c.arch = process.arch;
  }
  numCases.push(c);
}

const parseStrings = [
  '', ' ', '\t\n\v\f\r \u00A0\u1680\u2000\u200A\u2028\u2029\u202F\u205F\u3000\uFEFF', '\u180E', '\u200B1', '\u00851',
  '0', '-0', '+0', '00', '-00', '0.0', '-0.0', '.0', '0.', '.', '-', '+', '+-1', '--1', '1', '-1', '+1', ' 12 ', '12abc', 'abc12',
  '1_000', '1,000', '1e3', '1E3', '1e+3', '1e-3', '1e', '1e+', '1ex', '.5', '5.', '-.5', '+.5', '.e1', '5.e1', '1.5e', '0.1', '-0.1',
  '0x10', '0X10', '-0x10', '+0x10', '0x', '0xg', '0x1g', ' 0x1F ', '0b101', '0B101', '0b2', '-0b1', '0o17', '0O17', '0o8', '-0o7', '0x1.5',
  '017', '08', '0.5e1', 'Infinity', '-Infinity', '+Infinity', 'infinity', 'INFINITY', 'Infinityx', 'Inf', ' -Infinity ', '1Infinity',
  'NaN', '-NaN', 'null', 'true', '1e400', '-1e400', '1e-400', '-1e-400', '5e-324', '2.4703282292062327e-324', '2.4703282292062328e-324',
  '1.7976931348623157e308', '1.7976931348623158e308', '1.7976931348623159e308', '9007199254740991', '9007199254740992', '9007199254740993',
  '9007199254740995', '18014398509481985', '123456789012345678901234567890', '0.30000000000000004', '1e21', '1e-7', '٣', '１', 'z', 'Z',
  '0x1fffffffffffff', '0x20000000000001', '0x20000000000003', '0x20000000000005', '0x40000000000002', '0x40000000000006', '0x400000000000021',
  '0b' + '1'.repeat(54), '0b1' + '0'.repeat(52) + '1', '0o' + '7'.repeat(20), '0x' + 'f'.repeat(256), '0x' + 'f'.repeat(300),
  '1' + '0'.repeat(308), '1' + '0'.repeat(309), '0.' + '0'.repeat(400) + '1', '0'.repeat(400) + '1', '1'.repeat(400), '-' + '9'.repeat(30),
  '9'.repeat(17) + 'x', '12 34', '1 ', ' 1', '\u20281\u2029', '0.0000001', '123.456e-2', '1e0001', '1e-0', '.1e1',
];
for (let i = 0; i < 400; i++) { // strings made of number-like pieces
  const pieces = ['0', '1', '7', '9', 'a', 'f', 'z', 'x', 'X', 'b', 'o', '.', 'e', 'E', '+', '-', ' ', '\u00A0', '_', 'Infinity', '0x', '00', '5'];
  let s = '';
  for (let n = 1 + nextInt(8); n > 0; n--) s += pieces[nextInt(pieces.length)];
  parseStrings.push(s);
}
for (let i = 0; i < 100; i++) { // decimal literals of every magnitude
  let s = String(nextInt(10 ** (1 + nextInt(15))));
  if (nextInt(2)) s = `${s.slice(0, 1)}.${s.slice(1)}`;
  if (nextInt(2)) s += `e${nextInt(700) - 350}`;
  parseStrings.push(nextInt(2) ? `-${s}` : s);
}
for (const s of parseStrings) {
  numCase('Number', [s], () => Number(s));
  numCase('parseFloat', [s], () => parseFloat(s));
  numCase('parseInt', [s], () => parseInt(s));
}
const radixes = [0, -0, 2, 3, 4, 7, 8, 10, 16, 32, 36, 1, 37, -1, NaN, Infinity, 2.9, 16.5, -16, 4294967306, 2 ** 32 + 16];
for (const s of ['', '0', '-0', '10', '-10', '0x1f', '0X1F', '-0x1f', '0b11', 'zz', 'Zz', '12.5', '  777', '1e3', '19', '-', '0x']) {
  for (const r of radixes) numCase('parseInt', [s, r], () => parseInt(s, r));
}
const digitChars = '0123456789abcdefghijklmnopqrstuvwxyz';
for (const r of [2, 3, 5, 6, 7, 8, 9, 10, 11, 12, 13, 16, 17, 20, 23, 31, 32, 35, 36]) {
  for (const len of [5, 12, 15, 16, 17, 20, 30, 60, 300]) {
    for (let k = 0; k < 3; k++) {
      let s = digitChars[1 + nextInt(r - 1)];
      for (let j = 1; j < len; j++) s += digitChars[nextInt(r)];
      if (k === 2) s = s.toUpperCase();
      numCase('parseInt', [s, r], () => parseInt(s, r));
    }
  }
}

const roundingEdges = [
  0, -0, NaN, Infinity, -Infinity, 0.5, -0.5, 0.49999999999999994, -0.49999999999999994, 0.5000000000000001,
  -0.5000000000000001, 0.4, -0.4, 0.6, -0.6, 1, -1, 1.5, -1.5, 2.5, -2.5, 3.5, -3.5, 1 - 2 ** -53, -(1 - 2 ** -53),
  2 ** 52 - 0.5, -(2 ** 52) + 0.5, 2 ** 52 + 1, -(2 ** 52) - 1, 2 ** 52 - 1.5, 2 ** 53 - 1, 2 ** 53, 2 ** 53 + 2, -(2 ** 53) - 2,
  2 ** 31 - 0.5, -(2 ** 31) - 0.5, 4294967295.5, 5e-324, -5e-324, 2.2250738585072014e-308, -2.2250738585072014e-308,
  1.7976931348623157e308, -1.7976931348623157e308, 1e21, -1e21, 1e300, 123.456, -123.456, 2, 4, 9, 0.25, 1e-300,
];
const mathValues = [...roundingEdges];
for (let i = 0; i < 60; i++) mathValues.push(fromBits(next64()));
for (const x of mathValues) {
  for (const op of ['floor', 'ceil', 'trunc', 'abs', 'sign', 'sqrt']) numCase(op, [x], () => Math[op](x));
}
const roundValues = [...mathValues, ...namedNumbers];
for (let i = 0; i < 100; i++) roundValues.push((nextInt(2) ? -1 : 1) * (nextInt(2 ** 20) + [0.5, 0.25, 0.75, 0.4999, 0.5001][nextInt(5)]));
for (const x of roundValues) numCase('round', [x], () => Math.round(x));
const pairEdges = [0, -0, NaN, Infinity, -Infinity, 0.5, -0.5, 1, -1, 2.5, -2.5, 2 ** 53, -(2 ** 53) - 2, 5e-324, -5e-324,
  2.2250738585072014e-308, 1.7976931348623157e308, -1.7976931348623157e308, 1e300, 1e-300, 3, 4, 123.456, 1 - 2 ** -53];
for (const op of ['min', 'max', 'hypot']) {
  numCase(op, [], () => Math[op]());
  for (const x of roundingEdges) numCase(op, [x], () => Math[op](x));
  for (const x of pairEdges) {
    for (const y of pairEdges) numCase(op, [x, y], () => Math[op](x, y));
  }
}
// Arguments for which Go's fused multiply-add would change hypot's result.
for (const args of [
  [653.870402494478, -0.02832378706635085, 653.1242915038174],
  [0.0056875161280708735, 2199.5801564410995, -0.0028017238340392113, 1545.079436797095],
  [167496.6712641501, 0.025684875567888114, 165248.71146524628, 0.41541067691800293],
]) numCase('hypot', args, () => Math.hypot(...args));
for (let i = 0; i < 300; i++) {
  const args = [];
  for (let n = 2 + nextInt(5); n > 0; n--) {
    args.push(nextInt(10) === 0 ? roundingEdges[nextInt(roundingEdges.length)] : (nextFloat() - 0.5) * 2 ** (nextInt(80) - 40));
  }
  for (const op of ['min', 'max', 'hypot']) numCase(op, args, () => Math[op](...args));
}

const fixedValues = [...roundingEdges, ...namedNumbers, 1.005, 1.045, 0.125, 0.375, 0.625, 10.5, 1e20 + 0.5, 0.000001, 1.45, -1.45, 8.345, 1.255];
for (let i = 0; i < 60; i++) fixedValues.push((nextInt(2) ? -1 : 1) * (2 * nextInt(2 ** 20) + 1) / 2 ** (1 + nextInt(30))); // exact ties
for (let i = 0; i < 60; i++) fixedValues.push(fromBits(next64()));
for (const x of fixedValues) {
  for (const d of [0, 2, 7, 20]) numCase('toFixed', [x, d], () => x.toFixed(d));
}
for (const x of [0, -0, 1.25, -1.25, 5e-324, 123.456, 1e20, 0.1, NaN, -Infinity]) {
  for (const d of [100, 99, 50, 100.9, -0.9, -0, NaN, 0.5, 101, -1, Infinity, -Infinity, 1e10]) {
    numCase('toFixed', [x, d], () => x.toFixed(d));
  }
}
write('numconv.json', numCases);

// ---- objects -------------------------------------------------------------------
//
// objects.json: console.log of objects, which util.inspect lays out as it
// does arrays, with each property's name (quoted where it is not an ASCII
// identifier) and the class name, if any; [Object] beyond depth 2; and
// circular references as <ref *n> and [Circular *n]. The property names
// include some that the subset cannot write (quoted ones), as the runtime
// prints any name. Strings are ASCII or from U+00A0 to U+052F, as in
// inspect.json.

function named(name, props) {
  const o = new ({ [name]: class {} })[name]();
  return Object.assign(o, props);
}
const circular = () => { const o = { a: 1, self: null }; o.self = o; return o; };
const mutual = () => {
  const a = { name: 'a', other: null };
  const b = { name: 'b', other: a, again: a };
  a.other = b;
  return a;
};
const through = () => { const n = { kids: [] }; n.kids.push(n, { up: n }, n); return n; };
const sharedArray = () => {
  const xs = [1];
  const o = { xs, inner: { xs, deep: { xs } } };
  xs.push(o);
  return o;
};
const objectCases = [
  [{}], [{ a: 1 }], [{ a: 1, b: 'x' }], [{ b: 'x', a: 1 }], [{ u: undefined, n: null, z: -0, nan: NaN, inf: -Infinity }],
  [{ t: true, f: false }], [{ s: "it's", q: '"\'`', nl: 'a\nb', tab: '\t', bs: '\\' }],
  [{ 'a-b': 1, $x: 2, café: 3, _: 4, A1: 5, '1a': 6, '': 7, "it's": 8, 'sp ace': 9, 'Ωμέγα': 10, __proto__x: 11 }],
  [{ a: { b: { c: { d: { e: 1 } } } } }], [{ a: { b: { c: {} } } }], [{ a: { b: { c: [] } } }], [{ a: { b: { c: [1] } } }],
  [{ a: [[[1]]] }], [{ a: [[[[1]]]] }], [[{ a: { b: { c: 1 } } }]], [[[{ a: 1 }]]], [[[[{ a: 1 }]]]], [[[[{}]]]],
  [{ xs: [1, 2, 3], ys: [], o: {} }], [[{}, {}, { a: 1 }]], [[{ a: 1 }, 2, 'x', null, undefined, [3]]],
  [{ long: 'x'.repeat(100) }], [{ long: 'y'.repeat(60) }], [{ a: { long: 'z'.repeat(70) } }], [{ lines: 'line one\nline two\n'.repeat(3) }],
  [{ alpha: 'aaaaaaaaaaaaaaaaaaaa', beta: 'bbbbbbbbbbbbbbbbbbbb', gamma: 'cccccccccccccccccccc', d: 1 }],
  [{ alpha: 'aaaaaaaaaaaaaaaaaaaa', beta: 'bbbbbbbbbbbbbbbbbbbb', gamma: 'ccccccccccccccccc', d: 1 }],
  [{ alpha: 'aaaaaaaaaaaaaaaaaaaa', beta: 'bbbbbbbbbbbbbbbbbbbb', gamma: 'cccccccccccccccc', d: 1 }],
  [range(30, (i) => ({ id: i }))], [range(7, (i) => ({ i }))], [range(8, (i) => ({ name: 'n' + i, v: i * 1.5 }))],
  [range(101, (i) => ({ i }))], [Object.fromEntries(range(30, (i) => ['k' + i, i]))], [Object.fromEntries(range(5, (i) => ['k' + i, range(i, (j) => j)]))],
  [{ a: 1, b: { c: 2, d: { e: 3, f: { g: 4 } } }, h: [{ i: 5 }] }],
  [named('P', { x: 1, y: 2 })], [named('P', {})], [{ p: named('P', { x: 1 }) }], [{ a: { b: { p: named('Point', { x: 1 }) } } }],
  [[named('Q', { v: [1, 2] }), named('Q', { v: [] })]], [named('Ωmega', { a: 1 })],
  [circular()], [mutual()], [through()], [sharedArray()], [[circular(), circular()]], [{ c: circular(), m: mutual() }],
  ['%s', { a: 1, b: { c: 2 }, d: [3] }], ['%s', {}], ['%s', [{ a: 1 }]], ['%s', named('P', { x: { y: 1 } })], ['%s', circular()],
  ['%j', { a: 1, u: undefined, n: null, z: -0, nan: NaN, xs: [undefined, { b: 'q"' }] }], ['%j', {}], ['%j', circular()], ['%j', through()],
  ['%j', sharedArray()], ['%j', { a: { b: { c: { d: { e: 1 } } } } }], ['%j', named('P', { x: 1 })],
  ['%o', { a: [1, 2], b: { c: { d: { e: { f: { g: 1 } } } } } }], ['%o', circular()], ['%o', range(8, (i) => ({ i }))],
  ['%O', { a: { b: { c: { d: 1 } } } }], ['%d', { a: 1 }], ['%i', { a: 1 }], ['%f', {}], ['%d', [{}]], ['%c%s', { a: 1 }, { b: 2 }],
  ['obj:', { a: 1 }, 'arr:', [{ b: 2 }], null], [{ a: 1 }, { b: 2 }],
];
const keyPool = ['a', 'b', 'id', 'name', 'value', 'x', 'y', 'longPropertyName', 'item_count', 'é', 'a-b', '$k', 'k2'];
function randomObject(depth) {
  const n = [0, 1 + nextInt(3), 1 + nextInt(8), 8 + nextInt(20)][nextInt(depth === 0 ? 4 : 3)];
  const o = {};
  for (let i = 0; i < n; i++) {
    let k = keyPool[nextInt(keyPool.length)];
    if (k in o) k += i;
    o[k] = randomValue(depth + 1);
  }
  return o;
}
function randomValue(depth) {
  switch (nextInt(depth < 5 ? 10 : 7)) {
    case 0: return nextInt(1000);
    case 1: return (nextInt(2) ? -1 : 1) * nextFloat() * 10 ** (nextInt(30) - 10);
    case 2: case 3: return randomString();
    case 4: return nextInt(2) === 1;
    case 5: return [null, undefined, -0, NaN][nextInt(4)];
    case 6: return nextInt(2) ? 'short' : '';
    case 7: case 8: return randomObject(depth);
    default: return range(nextInt(10), () => (nextInt(2) ? randomObject(depth + 1) : randomValue(depth + 1)));
  }
}
for (let i = 0; i < 300; i++) {
  const spec = ['', '', '', '', '%s', '%o', '%j'][nextInt(7)];
  const o = nextInt(4) === 0 ? range(nextInt(12), () => randomObject(1)) : randomObject(0);
  objectCases.push(spec === '' ? [o] : [spec, o]);
}
consoleTable('objects.json', objectCases, true);
