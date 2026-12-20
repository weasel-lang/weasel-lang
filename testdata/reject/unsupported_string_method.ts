// WSL2003: string methods are not supported yet; concatenation and template
// literals are.
// @expect WSL2003 @line 5
const s = "weasel";
console.log(s.toUpperCase(), s + "!", `${s}?`);
