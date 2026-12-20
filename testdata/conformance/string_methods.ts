// The string methods that do not depend on the encoding (WSL-A-0004, class 1):
// includes, startsWith, endsWith, repeat, replace, replaceAll, split, trim,
// trimStart and trimEnd, over ASCII, non-ASCII text, emoji and empty strings.
const hello: string = "héllo, wörld 😀 日本";
const empty: string = "";
const grin = "😀";
const accent = "e\u0301"; // e and a combining acute accent

// Searching.
console.log(hello.includes("wö"), hello.includes("😀 日"), hello.includes("é"), hello.includes("e"), hello.includes("x"));
console.log(hello.includes(""), empty.includes(""), empty.includes("a"), "".includes(""), grin.includes("😀"));
console.log(hello.startsWith("hé"), hello.startsWith("he"), hello.startsWith(""), hello.startsWith(hello), hello.startsWith(hello + "!"));
console.log(hello.endsWith("日本"), hello.endsWith("本"), hello.endsWith(""), empty.endsWith(""), empty.endsWith("x"));
console.log(accent.startsWith("e"), accent.endsWith("\u0301"), accent.includes("é"), "é".includes("e"));
console.log("\u{1F600}\u{1F601}".includes("\u{1F601}"), "\u{1F600}".startsWith("\u{1F601}"), "aaa".endsWith("aa"));

// Repeating: the count is truncated toward zero.
console.log(`[${"ab".repeat(3)}]`, `[${"ab".repeat(0)}]`, `[${"ab".repeat(2.9)}]`, `[${"ab".repeat(-0.5)}]`, `[${"ab".repeat(0 / 0)}]`);
console.log(grin.repeat(3), "é".repeat(4), `[${empty.repeat(1e9)}]`, `[${"x".repeat(1)}]`, `[${accent.repeat(2)}]`);
let n = 2;
console.log("-=".repeat(n + 1), "ab".repeat(n * 0.75), "ab".repeat(-0));

// Replacing: replace only the first occurrence, replaceAll every one, left
// to right without overlapping.
const csv = "a,b,,c,";
console.log(csv.replace(",", ";"), csv.replaceAll(",", ";"), csv.replace("x", "y"), csv.replaceAll("x", "y"));
console.log("aaaa".replaceAll("aa", "b"), "aaa".replaceAll("aa", "b"), "aaa".replace("aa", "b"));
console.log(hello.replace("ö", "o"), hello.replaceAll("l", "L"), hello.replaceAll("😀", "🙂"), grin.replace(grin, ""));
console.log(accent.replace("e", "a"), accent.replaceAll("\u0301", "\u0300"), "😀😀😀".replaceAll("😀", "x"));
console.log(empty.replace("a", "b"), `[${empty.replaceAll("a", "b")}]`, `[${empty.replace("", "x")}]`, "ab".replace("", "-"));
console.log("ab".replaceAll("ab", ""), `[${"abab".replaceAll("ab", "")}]`, "a.b.c".replaceAll(".", ".."));

// Replacement patterns: $$ is $, $& the match, $` the text before it and $'
// the text after it; anything else, $1 and $<name> included, stays as it is.
console.log("x-y-z".replace("-", "[$&]"), "x-y-z".replaceAll("-", "[$&]"), "x-y-z".replace("-", "$$"), "x-y-z".replaceAll("-", "$$$$"));
console.log("x-y-z".replace("-", "[$`]"), "x-y-z".replace("-", "[$']"), "x-y-z".replaceAll("-", "<$`|$'>"));
console.log("x-y-z".replace("-", "$1$0$<n>$a"), "x-y-z".replace("-", "$"), "x-y-z".replaceAll("-", "a$"), "x-y-z".replace("-", "$$&"));
console.log("😀é😀".replaceAll("é", "[$`$&$']"), "a".replace("", "[$'|$`]"));
const dollars = "$&";
console.log("price: 5".replace("5", dollars), "price: 5".replace("5", "$" + "5"), "A$B".replaceAll("$", "$$"));

// An empty search string only known when the program runs: replace inserts
// at the start; replaceAll before every character and at the end (here the
// strings have no character above U+FFFF, which would trap).
const none: string = hello.includes("nothing") ? "x" : "";
console.log(`[${"ab".replace(none, "-")}]`, `[${"abc".replaceAll(none, "-")}]`, `[${"é日".replaceAll(none, "<$&>")}]`, `[${empty.replaceAll(none, "-")}]`);
console.log(`[${"ab".replaceAll(none, "$`")}]`, `[${grin.replace(none, "-")}]`, `[${grin.replaceAll(none, "")}]`);

// Splitting with a non-empty separator, at the ends and doubled.
console.log(csv.split(","), "a,b".split(","), ",a".split(","), "a,".split(","), ",".split(","), ",,".split(","));
console.log(empty.split(","), "abc".split(","), "abc".split("abc"), "aaa".split("aa"), "a, b, c".split(", "));
console.log("😀a😀b😀".split("😀"), hello.split(" "), "日本語".split("本"), accent.split("\u0301"));
const words = "the quick brown fox jumps over the lazy dog".split(" ");
console.log(words.length, words.join("|"), words.filter((w) => w !== "the").length);
console.log("é,ü,ö,😀,日,本,語,x".split(",").join(" "), "é,ü,ö,😀,日,本,語,x".split(",").length);
const lines = "one\ntwo\r\nthree\n".split("\n");
console.log(lines.length, lines.map((l) => l.trimEnd()).join("|"));
const sep: string = ",";
console.log("1,2,3".split(sep).map((d) => d.repeat(2)), "x".split(sep));

// An empty separator only known when the program runs splits into the
// characters, for a string without a character above U+FFFF.
console.log("abc".split(none), empty.split(none), "é日".split(none), accent.split(none).join("|"));

// Trimming JavaScript's white space and line terminators, and nothing else.
console.log(`[${"  a b  ".trim()}]`, `[${"  a b  ".trimStart()}]`, `[${"  a b  ".trimEnd()}]`, `[${empty.trim()}]`, `[${"   ".trim()}]`);
const ws = "\t\n\v\f\r \u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000\ufeff";
console.log(`[${(ws + "x y" + ws).trim()}]`, (ws + "x" + ws).trimStart() === "x" + ws, (ws + "x" + ws).trimEnd() === ws + "x", ws.trim() === "");
console.log(`[${"\u200bx\u200b".trim()}]` === "[\u200bx\u200b]", `[${"\u180ex".trim()}]` === "[\u180ex]", `[${"\u0085x".trim()}]` === "[\u0085x]");
console.log(`[${" 😀 ".trim()}]`, `[${"\u3000日本\u3000".trim()}]`, `[${" é\u0301 ".trimStart()}]`);

// Chains and evaluation order: the receiver, then the arguments, left to
// right.
console.log("  A-B-C  ".trim().split("-").join("+").replaceAll("+", " + ").repeat(2));
let log = "";
function note(s: string): string {
    log += s;
    return s;
}
console.log(note("abc").replace(note("b"), note("[$&]")), note("x").includes(note("x")), log);
let r = "a";
console.log(r.replace("a", (r = "b")), r, r.repeat((n = 3)), (r = "c") + r.repeat(n), r);

// Results used as values: in conditions, variables, arrays and functions.
function hasWord(text: string, word: string): boolean {
    return text.split(" ").includes(word);
}
console.log(hasWord(hello, "😀"), hasWord(hello, "wörld"), hasWord(hello, "wör"));
const kinds = ["a.ts", "b.js", "c.ts", "d.tsx"].filter((f) => f.endsWith(".ts"));
console.log(kinds, kinds.map((f) => f.replace(".ts", ".go")));
if (hello.startsWith("hé") && !hello.endsWith("x")) {
    console.log("yes");
}
const parts: string[] = [];
for (const p of "k=v;x=y".split(";")) {
    const kv = p.split("=");
    parts.push(`${kv[0] ?? ""}->${kv[1] ?? ""}`);
}
console.log(parts.join(" "));
