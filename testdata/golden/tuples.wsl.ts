// Tuples: a struct per structure, named after an alias or its elements;
// literals in a tuple context, element reads and writes, length,
// destructuring with a default, a swap of two elements, an array of tuples
// sorted by an element, and printing.
type Entry = [name: string, count: number];

function make(name: string, count: number): Entry {
    return [name, count];
}

function sum([x, y = 1]: readonly [number, number | undefined]): number {
    return x + y;
}

const entries: Entry[] = [make("a", 2), ["b", 1]];
entries.sort((p, q) => p[1] - q[1]);
for (const [name, count] of entries) {
    console.log(name, count);
}
const e = make("c", 3);
e[1] += e.length;
const pair: [number, number] = [1, 2];
[pair[0], pair[1]] = [pair[1], pair[0]];
console.log(e, pair, sum([1, undefined]));
