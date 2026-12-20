// WSL2002: labels are supported on loops and blocks only, not yet on other
// statements such as if.
// @expect WSL2002 @line 6
const xs: number[] = [1, 2, 3];
for (const x of xs) {
    skip: if (x > 1) {
        if (x === 2) break skip;
        console.log(x);
    }
}
