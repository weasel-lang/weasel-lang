// A function in a default value, or in the operand of a loop, that uses a
// parameter or a loop variable that has no value yet (WSL-T-0027).

function call(f: () => number): number { return f(); }
function list(f: () => number[]): number[] { return f(); }
// @expect WSL2002 @line 7
function later(a = call(() => b), b = 1): number { return a + b; }
// @expect WSL2002 @line 9
function kept(a = () => b, b = 1): number { return a() + b; }
// @expect WSL2002 @line 11
function own(a: number = call(() => a)): number { return a; }
// @expect WSL2002 @line 13
for (const x of list((): number[] => [x])) console.log(x);
const pairs: { v?: number; w: number }[] = [{ w: 2 }];
// @expect WSL2002 @line 16
for (const { v = call((): number => w), w } of pairs) console.log(v, w);
console.log(later(), kept(), own());
