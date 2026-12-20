// WSL2003: indexing a string is not available, because it depends on the
// encoding: JavaScript reads a UTF-16 code unit, and weasel-ts strings are
// UTF-8 Go strings (WSL-A-0004). Indexing an array of strings is supported.
// @expect WSL2003 @line 9
// @expect WSL2003 @line 11
// @expect WSL2003 @line 12
const s = "😀";
const xs = [s, "b"];
const half = s[0];
for (let i = 0; i < 3; i++) {
    console.log("abc"[i]);
    console.log(`${i}`[0], xs[i]);
}
