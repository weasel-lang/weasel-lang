// do…while: the body runs before the condition is first evaluated, break
// leaves the loop, and continue goes on to the condition.

let checks = 0;
function check(n: number, limit: number): boolean {
    checks++;
    return n < limit;
}

// The body runs once even if the condition is false from the start.
let i = 10;
do {
    console.log("once", i);
    i++;
} while (check(i, 5));
console.log("checks", checks);

// A counting loop.
let n = 0;
do {
    n++;
} while (n < 5);
console.log("n", n);

// continue evaluates the condition: this loop ends although its body
// continues before the increment would be reached.
checks = 0;
let j = 0;
do {
    j++;
    if (j % 2 === 0) {
        continue;
    }
    console.log("odd", j);
} while (check(j, 6));
console.log("j", j, "checks", checks);

// continue in do…while (false) ends the loop.
let ran = 0;
do {
    ran++;
    if (ran > 0) continue;
    console.log("not reached");
} while (false);
console.log("ran", ran);

// break.
let k = 0;
do {
    k++;
    if (k === 3) break;
} while (k < 100);
console.log("k", k);

// do…while (true) with a break, and with a return.
let m = 0;
do {
    m += 2;
    if (m > 7) break;
} while (true);
console.log("m", m);
function firstSquareAbove(limit: number): number {
    let x = 0;
    do {
        x++;
        if (x * x > limit) {
            return x;
        }
    } while (true);
}
console.log(firstSquareAbove(50));

// A body that always returns.
function returnsInBody(flag: boolean): string {
    do {
        return flag ? "yes" : "no";
    } while (flag);
}
console.log(returnsInBody(true), returnsInBody(false));

// Nested loops: break and continue apply to the innermost one.
let pairs = "";
let a = 0;
do {
    let b = 0;
    do {
        b++;
        if (b === 2) continue;
        if (b === 4) break;
        pairs += `${a}${b} `;
    } while (b < 5);
    a++;
} while (a < 3);
console.log(pairs);

// A single-statement body, and a body that declares a variable named like
// the loop's own bookkeeping.
let s = 0;
do s += 3; while (s < 10);
console.log("s", s);
let rounds = 0;
do {
    const first = rounds * 10;
    rounds++;
    console.log("first", first);
} while (rounds < 2);

// Closures capture the body's variables per iteration.
const fs: (() => number)[] = [];
let t = 0;
do {
    const v = t * t;
    fs.push(() => v);
    t++;
} while (t < 3);
for (const f of fs) {
    console.log(f());
}
