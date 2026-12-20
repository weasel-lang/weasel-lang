// WSL2002: labelled statements (and so labelled break) are not supported
// yet; unlabelled break and continue are.
// @expect WSL2002 @line 5
const xs: number[] = [1, 2, 3];
outer: for (const x of xs) {
    for (const y of xs) {
        if (x + y > 3) {
            break outer;
        }
    }
}
