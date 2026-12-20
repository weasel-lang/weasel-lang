// WSL2003: string methods outside WSL-A-0004's class 1 are rejected. Case
// mapping is not supported yet (class 3); indexOf counts UTF-16 code units,
// so it is not available (class 2); so are the position argument of
// includes, split with an empty separator and replaceAll with an empty
// search string. split with a limit and replacement functions are not
// supported yet. The class-1 methods, concatenation and template literals
// are supported.
// @expect WSL2003 @line 16
// @expect WSL2003 @line 16
// @expect WSL2003 @line 17
// @expect WSL2003 @line 18
// @expect WSL2003 @line 18
// @expect WSL2003 @line 19
// @expect WSL2003 @line 19
const s = "weasel";
console.log(s.toUpperCase(), s.indexOf("e"), s + "!", `${s}?`);
console.log(s.includes("e", 2), s.includes("e"), s.trim());
console.log(s.split(""), s.split("e", 1), s.split("e"));
console.log(s.replaceAll("", "-"), s.replace("e", (m) => m), s.replace("", "-"));
