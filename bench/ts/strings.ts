// Strings: build one by repeated concatenation, then scan it by index. In
// JavaScript strings are UTF-16; weasel stores them as WTF-8, so length and
// indexing have to count UTF-16 code units. One non-ASCII character keeps the
// string off any ASCII-only fast path.
// sizes: small=1000 large=10000
const N = 10000;

function build(n: number): string {
    let s = "é";
    for (let i = 0; i < n; i++) {
        s += "ab" + (i % 10);
    }
    return s;
}

function count(s: string, c: string): number {
    let k = 0;
    for (let i = 0; i < s.length; i++) {
        if (s[i] === c) {
            k++;
        }
    }
    return k;
}

const s = build(N);
console.log(s.length, count(s, "7"));
