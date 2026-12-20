// WSL2002: a string literal or template literal that holds a lone surrogate,
// written as \uD83D or \u{D83D}, cannot be represented, because weasel-ts
// strings are UTF-8 Go strings (WSL-A-0004). Each literal is reported, also
// the two halves of a concatenation. A surrogate pair written as two escapes
// in one literal is its code point, and is supported.
// @expect WSL2002 @line 12
// @expect WSL2002 @line 13
// @expect WSL2002 @line 13
// @expect WSL2002 @line 15
// @expect WSL2002 @line 15
// @expect WSL2002 @line 16
const high = "\uD83D";
const halves = "\u{D83D}" + "\uDE00";
const n = 1;
console.log(`a\uD83D${n}b\uDE00${n}c`);
const plain = `\uDFFF`;
const pair = "\uD83D\uDE00";
console.log(pair, `${pair}\u{1F600}${n}`, high, halves, plain);
