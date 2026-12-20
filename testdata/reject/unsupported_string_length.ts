// WSL2003: a string's length is not available, because it depends on the
// encoding: JavaScript counts UTF-16 code units, and weasel-ts strings are
// UTF-8 Go strings (WSL-A-0004). It is reported on strings of every type,
// literal and template literal ones included; an array's length is supported.
// @expect WSL2003 @line 11
// @expect WSL2003 @line 12
// @expect WSL2003 @line 12
// @expect WSL2003 @line 13
const s: string = "héllo";
const word: "a" | "b" = "a";
console.log(s.length);
console.log(word.length, "😀".length);
const size = `${s}!`.length;
const xs = [s, word];
console.log(xs.length);
