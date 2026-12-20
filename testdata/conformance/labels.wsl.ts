// Labelled loops and blocks, with break label and continue label.

// Across nested for loops.
outer: for (let i = 0; i < 4; i++) {
    for (let j = 0; j < 4; j++) {
        if (j > i) continue outer;
        if (i === 3) break outer;
        console.log("for", i, j);
    }
}

// for…of, while and do…while.
const grid: number[][] = [[1, 2, 3], [4, -5, 6], [7, 8, 9]];
let firstNegative = "none";
rows: for (const row of grid) {
    for (const x of row) {
        if (x < 0) {
            firstNegative = `${x}`;
            break rows;
        }
    }
}
console.log("first negative", firstNegative);

let w = 0;
let skipped = 0;
spin: while (w < 6) {
    w++;
    let inner = 0;
    while (true) {
        inner++;
        if (w % 2 === 0) {
            skipped++;
            continue spin;
        }
        if (inner === 2) break;
    }
    console.log("while", w, inner);
}
console.log("skipped", skipped);

// continue to a do…while evaluates its condition.
let checks = 0;
function counted(b: boolean): boolean {
    checks++;
    return b;
}
let d = 0;
again: do {
    d++;
    for (let x = 0; x < 3; x++) {
        if (x === 1) continue again;
        console.log("do", d, x);
    }
} while (counted(d < 3));
console.log("checks", checks);

// Three levels, jumping out of the middle and the innermost.
let visits = 0;
a: for (let i = 0; i < 3; i++) {
    b: for (let j = 0; j < 3; j++) {
        for (let k = 0; k < 3; k++) {
            visits++;
            if (k === 1) continue b;
            if (j === 2) continue a;
            if (i === 2) break a;
        }
    }
}
console.log("visits", visits);

// A labelled block: break leaves the block; unlabelled break and continue
// inside it still apply to the enclosing loop.
for (let i = 0; i < 5; i++) {
    check: {
        if (i === 1) continue;
        if (i === 3) break check;
        if (i === 4) break;
        console.log("block", i);
    }
    console.log("after block", i);
}
found: {
    for (const row of grid) {
        for (const x of row) {
            if (x === 8) {
                console.log("found 8");
                break found;
            }
        }
    }
    console.log("not found");
}
console.log("after found");

// Labels in a row, and the same label on statements that are not nested.
first: second: for (let i = 0; i < 3; i++) {
    if (i === 0) continue first;
    if (i === 1) continue second;
    console.log("row", i);
}
same: for (let i = 0; i < 2; i++) {
    if (i === 1) break same;
    console.log("same 1", i);
}
same: for (let i = 0; i < 2; i++) {
    if (i === 1) break same;
    console.log("same 2", i);
}

// Labels named like Go keywords and predeclared identifiers.
let count = 0;
range: for (let i = 0; i < 3; i++) {
    func: for (let j = 0; j < 3; j++) {
        len: while (true) {
            count++;
            if (j === 1) continue range;
            if (count > 50) break func;
            break len;
        }
    }
}
console.log("count", count);

// A label that no break or continue names.
unused: for (let i = 0; i < 2; i++) {
    console.log("unused", i);
}
quiet: {
    console.log("quiet block");
}

// Labels in functions, which end in a labelled loop without a break of
// their own.
function findPair(xs: number[], target: number): string {
    search: for (let i = 0; i < xs.length; i++) {
        for (let j = i + 1; j < xs.length; j++) {
            const xi = xs[i], xj = xs[j];
            if (xi === undefined || xj === undefined) continue search;
            if (xi + xj === target) return `${xi}+${xj}`;
        }
    }
    return "none";
}
console.log(findPair([1, 4, 6, 9], 13), findPair([1, 2], 10));
function firstMultiple(n: number): number {
    let i = 1;
    loop: while (true) {
        i++;
        if (i % n !== 0) continue loop;
        return i;
    }
}
console.log(firstMultiple(7));
const inArrow = (limit: number): number => {
    let total = 0;
    outer: for (let i = 0; i < limit; i++) {
        for (let j = 0; j < limit; j++) {
            if (j > i) continue outer;
            total += j;
        }
    }
    return total;
};
console.log(inArrow(4));
