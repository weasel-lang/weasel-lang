// <, <=, > and >= on strings compare in UTF-16 code-unit order (WSL-A-0004,
// as amended): a character above U+FFFF is a surrogate pair from U+D800, so
// it sorts before U+E000–U+FFFF, unlike in code-point (and UTF-8 byte) order.
const grin = "\u{1F600}";
const priv = "\uE000";
const half = "\uFF61";
const last = "\uFFFF";
const u10000 = "\u{10000}";
const max = "\u{10FFFF}";
console.log(grin < priv, grin < half, grin < last, max < priv, u10000 < "\uD7FF" + "x", grin > "\uD7FF");
console.log(priv > grin, half >= max, last > u10000, grin <= priv, grin >= priv, u10000 < max, max > grin);
console.log(grin < grin, grin <= grin, grin >= grin, grin > grin, "a" + grin < "a" + priv, grin + "z" < priv);

// Prefixes come first; case and accents compare by code unit.
console.log("" < "a", "a" < "", "" <= "", "a" < "ab", "ab" > "a", "abc" < "abd", "B" < "a", "Z" > "a");
console.log("é" > "z", "e" < "é", "e\u0301" < "é", "ö" < "ø", "日" > "本", "😀" > "日", "a😀" < "a日");
console.log("10" < "9", "abc" >= "abc", "abc" <= "abd", "x" > "x", "x" >= "x");

// Operands of every kind: variables, literals, concatenations, template
// literals and calls.
let a: string = "apple";
let b: string = "banana";
function pick(s: string): string {
    return s;
}
console.log(a < b, b < a, a <= b, b >= a, `${a}` < b, a + "z" < b, pick(a) > pick(b), a < "b", "b" > a);
console.log("a" < "b", "b" <= "a", "😀" < "\uFFFF", "\uFFFF" < "😀");

// Comparisons drive conditions and loops, and sort comparators.
const fruits = ["pear", "Äpfel", "apple", "😀", "\uFF61", "zebra", "\uE000", "é", "Zoo"];
const asc = fruits.slice().sort((x, y) => (x < y ? -1 : x > y ? 1 : 0));
const desc = fruits.slice().sort((x, y) => (x > y ? -1 : x < y ? 1 : 0));
console.log(asc.join(" "));
console.log(desc.join(" "));
console.log(asc.join(" ") === fruits.slice().sort().join(" "));
let smallest = fruits[0] ?? "";
for (const f of fruits) {
    if (f < smallest) {
        smallest = f;
    }
}
console.log(smallest);
let word = "a";
while (word < "aaaa") {
    word += "a";
}
console.log(word);
const min = (x: string, y: string): string => (x <= y ? x : y);
console.log(min(grin, priv), min(priv, grin), min("b", "a"));
