// for…of over a string yields its code points, each as a string: a
// character above U+FFFF is one value, a combining mark is a value of its
// own, as are the parts of an emoji sequence.
function show(s: string): string {
    const out: string[] = [];
    for (const ch of s) {
        out.push(`<${ch}>`);
    }
    return out.join("");
}
console.log(show("abc"), show(""), show("é"), show("e\u0301"), show("😀"), show("a😀b"));
console.log(show("👍🏽"), show("🇸🇪"), show("👩‍💻"), show("日本語"), show("\u{10000}\u{10FFFF}\uFFFF\uE000"));

// let, break and continue, counting, nested loops.
let count = 0;
for (let ch of "h😀llo wörld") {
    if (ch === " ") {
        continue;
    }
    if (ch === "d") {
        break;
    }
    ch = ch + ch;
    count++;
    console.log(ch);
}
console.log(count);
let pairs = "";
for (const x of "ab") {
    for (const y of "😀é") {
        pairs += x + y + " ";
    }
}
console.log(pairs);

// The loop iterates over the string it started with; the variable can
// change meanwhile.
let text = "xyz";
for (const ch of text) {
    text += ch.repeat(2);
}
console.log(text);

// A string-typed expression of any kind, and closures that capture each
// character.
const fns: (() => string)[] = [];
for (const ch of "q" + "😀" + `${1 + 1}`) {
    fns.push(() => ch);
}
console.log(fns.map((f) => f()).join(","));
for (const _ of "abc") {
    count++;
}
console.log(count);
let reversed = "";
for (const ch of "été 😀!") {
    reversed = ch + reversed;
}
console.log(reversed);
const word: "ab" | "cd" = count > 3 ? "ab" : "cd";
for (const ch of word) {
    console.log(ch);
}
