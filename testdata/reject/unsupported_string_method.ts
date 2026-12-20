// WSL2003: string methods are not supported yet; .length and indexing are.
// @expect WSL2003 @line 4
const s = "weasel";
console.log(s.toUpperCase(), s.length, s[0]);
