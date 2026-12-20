// Strings: build the same string three ways, by repeated `+=`, by a template
// literal around the string so far, and in chunks of 100 pieces joined by
// `+=`, then compare them. One non-ASCII character keeps the strings off any
// ASCII-only fast path a JavaScript engine may have. The output is booleans,
// which do not depend on how a string is encoded.
// sizes: small=10000 large=50000
const N = 50000;

function build(n: number): string {
    let s = "é";
    for (let i = 0; i < n; i++) {
        s += "ab" + (i % 10);
    }
    return s;
}

function buildTemplate(n: number): string {
    let s = "é";
    for (let i = 0; i < n; i++) {
        s = `${s}ab${i % 10}`;
    }
    return s;
}

function buildChunked(n: number): string {
    let s = "é";
    let chunk = "";
    for (let i = 0; i < n; i++) {
        chunk += "ab" + (i % 10);
        if (i % 100 === 99) {
            s += chunk;
            chunk = "";
        }
    }
    return s + chunk;
}

const a = build(N);
const b = buildTemplate(N);
const c = buildChunked(N);
console.log(a === b, a === c, a === c + "!");
