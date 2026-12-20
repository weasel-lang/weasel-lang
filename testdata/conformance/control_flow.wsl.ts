// if, while, for, break and continue, and block scoping.
for (let i = 0; i < 5; i++) {
    if (i === 1) {
        continue;
    }
    if (i === 4) {
        break;
    }
    console.log("i", i);
}
let j = 0;
while (j < 3) {
    j++;
}
console.log("j", j);
let k = 10;
for (; k > 7; k--) {
    console.log("k", k);
}
for (;;) {
    k++;
    if (k > 12) break;
}
console.log(k);
let m = 0;
for (m = 5; m < 7; m++) console.log("m", m);

function classify(n: number): string {
    if (n < 0) {
        return "negative";
    } else if (n === 0) {
        return "zero";
    } else if (n < 10) {
        return "small";
    }
    return "large";
}
console.log(classify(-1), classify(0), classify(5), classify(50));
if (k > 0) console.log("then"); else console.log("else");
if (k < 0) console.log("then"); else console.log("else");

// break and continue apply to the innermost loop.
for (let a = 0; a < 3; a++) {
    for (let b = 0; b < 3; b++) {
        if (b === a) continue;
        if (b > 1) break;
        console.log("pair", a, b);
    }
}

// Blocks and shadowing.
let x = 1;
{
    let x = 2;
    {
        const x = 3;
        console.log("inner", x);
    }
    console.log("middle", x);
}
console.log("outer", x);
if (x === 1) {
    const x = "shadowed in a branch";
    console.log(x);
}

// A loop condition with side effects.
let budget = 3;
function spend(): boolean {
    budget--;
    return budget >= 0;
}
let spent = 0;
while (spend()) spent++;
console.log(spent, budget);

// A function that ends in a loop it only leaves by returning.
function firstOver(limit: number): number {
    let n = 1;
    while (true) {
        n *= 2;
        if (n > limit) return n;
    }
}
function firstOver2(limit: number): number {
    for (let n = 1; ; n *= 3) {
        if (n > limit) {
            return n;
        }
    }
}
console.log(firstOver(100), firstOver2(100));

// Code after return is never run.
function early(): number {
    return 1;
    console.log("never");
}
function branches(flag: boolean): string {
    if (flag) {
        return "yes";
    } else {
        return "no";
    }
    console.log("never");
}
console.log(early(), branches(true), branches(false));
