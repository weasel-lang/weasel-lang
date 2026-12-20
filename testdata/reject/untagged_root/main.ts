// WSL1005: weasel source files end in '.wsl.ts'. A root file of the project
// without the suffix is rejected, at its start, even when its code is in the
// subset; the message suggests the name main.wsl.ts.
// @expect WSL1005 @line 1
console.log("hello");
