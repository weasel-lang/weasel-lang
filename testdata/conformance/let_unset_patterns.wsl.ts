// An assignment inside a pattern's default value may not run, so it leaves a let
// without an initializer undefined; the pattern's targets are assigned (WSL-T-0027).

function at(l: string, f: () => void): void { try { f(); } catch (e) { console.log(l, e instanceof Error ? e.message : "?"); } }
{ let y: number; let a: number; const show = (): void => { console.log("array default", y); }; [a = (y = 5)] = [1]; show(); y = 2; show(); }
{ let y: number; let a: number; const src: { a?: number } = { a: 1 }; const show = (): void => { console.log("object default", y); }; ({ a = (y = 5) } = src); show(); y = 2; show(); }
{ let y: number; let a: number; const src: { p: { a?: number } } = { p: { a: 1 } }; const show = (): void => { console.log("nested default", y); }; ({ p: { a = (y = 5) } } = src); show(); y = 2; show(); }
{ let y: number; let a: number; const src: { a?: number } = { a: 1 }; const show = (): void => { console.log("renamed default", y); }; ({ a: a = (y = 5) } = src); show(); y = 2; show(); }
{ let y: number; let z: number; const show = (): void => { console.log("nested targets", y, z); }; ({ p: [y], q: z } = { p: [3], q: 4 }); show(); }
{ let y: number; let r: number[]; const show = (): void => { console.log("rest", y, r); }; [y = 1, ...r] = [3, 4]; show(); }
{ let y: number; const xs = [0, 0, 0]; const show = (): void => { console.log("index", y); }; xs[(y = 1)] = 7; show(); }
{ let y: number; let z: number; const show = (): void => { console.log("copy", y, z); }; const cp = (): void => { y = z; }; show(); at("copy", cp); show(); z = 1; cp(); show(); }
console.log("end");
let first: number; let other: number;
function showFirst(): void { console.log(first); }
[other = (first = 5)] = [1];
showFirst();
first = 6;
showFirst();
