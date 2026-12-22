// Results of the Object functions where another representation is expected
// (WSL-A-0003 rule 5), which the lowering reports.
// @expect WSL2002 @line 6
// @expect WSL2002 @line 7
const d: Record<string, number> = { a: 1 };
const shape: { a?: number } = Object.fromEntries([["a", 1]]);
const lists: (string | number)[][] = Object.entries(d);
