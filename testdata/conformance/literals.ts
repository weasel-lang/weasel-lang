// Numeric, string and boolean literals.
console.log(0, 1, 42, 3.14, 0.1, .5, 5., 1e3, 1.5e-7, 2e21, 1e21, 123e-20);
console.log(0x1F, 0XFF, 0o17, 0b1010, 1_000_000, 0x1_0000, 0.000_001);
console.log(9007199254740993, 18446744073709551616, 5e-324, 1e-400, 1e400, 1.7976931348623157e308);
console.log(-0, -1, -0.5, - 7, 1 / -0, 0 === -0);

// String literals and escapes.
console.log("double", 'single', "", "esc: \"q\" \\ \t|", 'it\'s');
console.log("unicode: \u00e9 \u{1F600} 日本 \x41", "a\
b");
console.log("pairs: \uD83D\uDE00 \ud83d\ude00 \u{D83D}\u{DE00} \u{D83D}\uDE00", "\u{1F600}" + "\uD83D\uDE00", "e\u0301");
console.log("\uD83D\uDE00" === "😀", "\u{1F600}" === "\uD83D\uDE00", "\uD800\uDC00" === "\u{10000}", "\uDBFF\uDFFF" === "\u{10FFFF}", "\uD7FF\uE000" === "\u{D7FF}\u{E000}");

// Booleans and 'as const'.
const fixed = "fixed" as const;
const seven = 7 as const;
let yes = true;
let no = false;
console.log(fixed, seven, yes, no, true, false);
