// Iterating maps and sets while they change (WSL-T-0046): iteration is live
// in for…of and forEach. An entry that is added is visited, one that is
// deleted first is not, and an iteration goes on after clear().
const m = new Map([["a", 1], ["b", 2], ["c", 3], ["d", 4]]);
for (const [k, v] of m) {
    console.log(k, v);
    if (v === 1) {
        m.delete("b");
        m.set("e", 5);
        m.set("c", 30);
    }
    if (k === "c") {
        // Deleted and set again, it moves to the end, past the iteration.
        m.delete("a");
        m.set("a", 10);
        m.delete("c");
    }
    if (v === 10) {
        m.delete("a");
    }
}
console.log(m);

for (const [k] of m) {
    console.log(k);
    if (k === "d") {
        m.clear();
        m.set("x", 1).set("y", 2);
    }
    if (k === "x") {
        m.clear();
        m.set("y", 3).set("x", 4);
    }
    if (m.get("x") === 4) {
        break;
    }
}
console.log(m);

m.forEach((v, k, all) => {
    console.log("each", k, v, all.size);
    all.delete(k);
    if (v < 6) {
        all.set(k, v + 1);
    }
});
console.log(m);

// A queue: every value is deleted as the next is added.
const queue = new Set([0]);
let steps = 0;
for (const x of queue) {
    if (x < 1000) {
        queue.add(x + 1);
    }
    queue.delete(x);
    steps++;
}
console.log(steps, queue);

// Nested iterations of one set, at different positions.
const s = new Set([1, 2, 3, 4, 5, 6]);
outer: for (const x of s) {
    for (const y of s) {
        if (y === 2 && x !== 2) {
            continue outer;
        }
        if (x === 5) {
            break outer;
        }
        console.log(x, y);
        if (x === 1) {
            s.delete(3);
        }
        if (x === 2 && y < 5) {
            s.delete(y);
            s.add(y + 10);
        }
    }
}
console.log(s);

// An iteration that has ended does not go on: only a new one sees more.
const ended = new Set([1]);
for (const x of ended) {
    console.log("first", x);
}
ended.add(2);
for (const x of ended) {
    console.log("second", x);
}

// Loop variables: patterns, holes, defaults, rest, the entry itself, and
// variables that the body assigns or closures capture.
interface Point { x: number; y?: number }
const points = new Map<string, Point>([["p", { x: 1 }], ["q", { x: 2, y: 3 }]]);
for (const [name, { x, y = x * 2 }] of points) {
    console.log(name, x, y);
}
for (const [, p] of points) {
    p.x++;
}
for (const [name] of points) {
    console.log(name);
}
for (const [...entry] of points) {
    console.log(entry);
}
for (const [name, ...rest] of points) {
    console.log(name, rest);
}
for (const entry of points) {
    entry[0] += "!";
    entry[1].x++;
    console.log(entry, entry.length);
}
console.log(points);
for (const _ of points) {
    console.log("entry");
}
for (const [] of points) {
    console.log("nothing");
}
for (const [k, v = 9] of new Map<number, number | undefined>([[1, undefined], [2, 5]])) {
    console.log(k, v);
}
const thunks: (() => string)[] = [];
for (let [k, v] of new Map([["a", 1], ["b", 2]])) {
    thunks.push(() => k + v);
    k += "!";
    v *= 3;
}
for (const entry of new Map([["c", 3]])) {
    thunks.push(() => entry[0] + entry[1]);
    entry[1]++;
}
for (let x of new Set([1, 2])) {
    thunks.push(() => "x" + x);
    x *= 100;
}
console.log(thunks.map((f) => f()));
for (const [a, b] of new Set<[number, string]>([[1, "a"], [2, "b"]])) {
    console.log(a, b);
}
const kept: [string, number][] = [];
for (const entry of new Map([["a", 1], ["b", 2]])) {
    kept.push(entry);
}
console.log(kept, kept[0] === kept[1]);

// return, try and finally in the loop, and an exception from a callback.
function find(xs: ReadonlySet<number>, wanted: number): string {
    for (const x of xs) {
        try {
            if (x === wanted) {
                return "found " + x;
            }
            if (x > 100) {
                throw new RangeError("too big: " + x);
            }
        } catch (e) {
            if (e instanceof RangeError) {
                return e.message;
            }
        } finally {
            console.log("finally", x);
        }
    }
    return "none";
}
console.log(find(new Set([1, 2, 3]), 2), find(new Set([1, 200, 3]), 3), find(new Set(), 1));
const seen: string[] = [];
try {
    new Map([["a", 1], ["b", 2], ["c", 3]]).forEach((v, k) => {
        if (v === 2) {
            throw new Error("stopped at " + k);
        }
        seen.push(k);
    });
} catch (e) {
    if (e instanceof Error) {
        console.log(e.message, seen);
    }
}

// Many deletions and additions, with the iteration in the middle.
const big = new Map<number, number>();
for (let i = 0; i < 1000; i++) {
    big.set(i, i);
}
let sum = 0;
let visited = 0;
for (const [k, v] of big) {
    visited++;
    sum += v;
    if (k % 3 === 0) {
        for (let i = k + 1; i < k + 3; i++) {
            big.delete(i);
        }
    }
    if (k < 1000 && k % 5 === 0) {
        big.set(k + 1000, k);
        big.delete(k);
    }
}
console.log(visited, sum, big.size);
