// WSL1005: a file that a weasel source file imports must be a weasel source
// file too, even when it holds only types. shape.ts is not a root file (the
// tsconfig lists only main.wsl.ts), but it is rejected all the same. Until
// weasel compiles modules, the import also makes two source files (WSL1002).
// @expect WSL1002
import type { Point } from "./shape";

const p: Point = { x: 1, y: 2 };
console.log(p.x + p.y);
