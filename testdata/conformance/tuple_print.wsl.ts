// Printing tuples (WSL-T-0045): as Node.js prints the same arrays.
type Entry = [string, number];
const e: Entry = ["it's", -0];
console.log(e);
console.log([e, e], { e }, [[e]], [[[e]]], { a: { b: { c: e } } }, { a: { b: { c: { d: e } } } });
const one: [number] = [1];
console.log(one, [one]);
// Absent values, each with a type of its own.
const absent: [undefined | number, null | string, Entry | null, Entry | undefined, (number | null)[], number | null | undefined, string | number | null] =
    [undefined, null, null, undefined, [1, null], undefined, null];
console.log(absent);
const holes: (Entry | null)[] = [null, e];
const holes2: [Entry | undefined, Entry | null][] = [[undefined, null], [e, e]];
console.log(holes, holes2);
// More than six elements are grouped into columns, numbers right-aligned.
type Eight = [number, number, number, number, number, number, number, number];
const eight: Eight = [1, 20, 300, 4000, 5, 60, 700, 8000];
console.log(eight);
const words: [string, string, string, string, string, string, string] = ["alpha", "beta", "gamma", "delta", "epsilon", "zeta", "eta"];
console.log(words, { words });
const mixed: [number, string, boolean, number, string, boolean, number] = [1, "a", true, 2.5, "b", false, 1e21];
console.log(mixed);
const nested: [Eight, Entry, number, number, number, number, number] = [eight, ["k", 1], 1, 2, 3, 4, 5];
console.log(nested);
// Long lines break.
const long: [string, string, string] = ["a long string that takes up space", "another long string, longer than that", "end"];
console.log(long, [long]);
const rows: [string, number, boolean][] = [["first", 1, true], ["second", 22, false], ["third", 333, true], ["a longer fourth", 4444, false]];
console.log(rows);
// Objects and classes inside, and tuples in them.
class P {
    t: Entry = ["p", 1];
    #hidden: Entry = ["h", 2];
    get h(): number {
        return this.#hidden[1];
    }
}
const objs: [{ x: number; t: Entry }, P, P[]] = [{ x: 1, t: e }, new P(), [new P()]];
console.log(objs);
// A tuple that holds itself.
type Loop = [number, Loop | null, { back: Loop | undefined }];
const loop: Loop = [1, null, { back: undefined }];
loop[1] = loop;
console.log(loop);
loop[1] = [2, loop, { back: loop }];
console.log(loop, [loop], { loop });
// Format specifiers.
console.log("%s|%o|%O|%j|%d|%i|%f", e, e, e, e, e, e, e, e);
const n1: [string] = ["12.5"];
console.log("%d %i %f %s", n1, n1, n1, n1);
console.log("%s %O %j", [e], nested, absent);
console.log("%o", rows);
console.log("%j %s", loop, loop);
console.log("%d %i", loop, loop);
const pts: [{ x: number }, number] = [{ x: 1 }, 2];
console.log("%s %d %j %o", pts, pts, pts, pts);
// Joining and sorting convert a tuple as they do an array.
const table: [string, number | undefined, [number, null | string]][] = [["b", 1, [2, null]], ["a", undefined, [3, "x"]]];
console.log(table.join(";"), table.sort());
console.error(e, [e]);
console.log(...rows);
