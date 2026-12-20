// WSL2002: optional, default and rest parameters are not supported yet.
// @expect WSL2002 @line 5
// @expect WSL2002 @line 6
// @expect WSL2002 @line 7
function greet(name?: string): void {}
function twice(n: number = 2): void {}
function total(...ns: number[]): void {}
