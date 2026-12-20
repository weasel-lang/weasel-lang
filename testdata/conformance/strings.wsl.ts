// Strings hold any Unicode text; concatenation and equality do not depend on
// the encoding.
const s = "héllo, " + "世界 " + "😀";
console.log(s, s === "héllo, 世界 😀", s !== "héllo, 世界", "hé" + "llo" === "héllo");
const parts = ["日", "本", "😀"];
const first = parts[0];
if (first !== undefined) {
    console.log("first", first, first + parts.length);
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
console.log(t, t === "0,1,2,");
let u = "";
for (let i = 0; i < 3; i++) {
    u += "é";
    u += i;
    u += "😀";
    u += true;
}
console.log(u, u === "é0😀trueé1😀trueé2😀true");
console.log("" + "" === "", "日" + "本" === "日本", "😀" + "" === "😀", "a" + "" + "b" === "ab", "" + "😀" + "", "[" + "" + "]");
