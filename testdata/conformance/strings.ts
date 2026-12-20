// Strings are UTF-16 in JavaScript: length and indexing count code units.
const s = "héllo, 世界 😀";
console.log(s.length, s[0], s[1], s[7], s[9], s[12], s[13], s[100], s[-1], s[1.5]);
const ch = s[1];
if (ch !== undefined) {
    console.log("char", ch, ch.length);
}

// The two halves of a surrogate pair, joined again, are the same string.
const hi = s[10];
const lo = s[11];
if (hi !== undefined && lo !== undefined) {
    const joined = hi + lo;
    console.log(hi.length, joined, joined.length, joined === "😀", hi === "\uD83D");
}

// + with a string operand converts the other with JavaScript's rules.
console.log("n=" + 1, 1 + "=n", "x" + 1 + 2, 1 + 2 + "x", "b" + true, false + "b");
console.log("" + 0.1, "" + -0, "" + 1e21, "" + 1e-7, "" + 123456789012345680000, "" + 0 / 0, "" + 1 / 0, "" + 2 ** 53);
console.log("a" + "b" + "c", ("a" + "b") + ("c" + "d"), "a" + ("b" + 1));
let n = 1.5;
let flag = false;
let w = "w";
console.log(w + n + flag, n + w, n + 1 + w, w + (n + 1));

let t = "";
for (let i = 0; i < 3; i++) {
    t += i;
    t += ",";
}
console.log(t, t.length);
console.log("".length, "😀".length, "日本".length, "😀"[0] === "\uD83D", "abc"[3]);
