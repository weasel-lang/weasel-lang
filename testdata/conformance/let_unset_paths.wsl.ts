// A let without an initializer, read by a function on paths that did and did not
// assign it (WSL-T-0027).

function attempt(name: string, f: () => void): void {
    try { f(); console.log(name, "no error"); }
    catch (e) {
        if (e instanceof Error) console.log(name, e.name, e.message, e instanceof TypeError, e instanceof RangeError);
        else console.log(name, "not an error");
    } finally { console.log(name, "finally"); }
}
function side(s: string, v: number): number { console.log("side", s); return v; }
const yes = side("yes", 1) > 0;
{ let a: number; L: { if (yes) break L; a = 1; } const r = (): void => { console.log(a); }; r(); a = 2; r(); }
{ let a: number; if (yes) { side("s", 1); } else { a = 1; } const r = (): void => { console.log(a); }; r(); a = 2; r(); }
{ let a: number; for (let i = 0; i < 0; i++) { a = i; } const r = (): void => { console.log(a); }; r(); a = 2; r(); }
{ let a: number; try { if (yes) throw new Error("x"); a = 1; } catch (e) { side("c", 1); } const r = (): void => { console.log(a); }; r(); a = 2; r(); }
{ let a: number; switch (side("q", 1)) { case 2: a = 1; break; case 3: a = 2; } const r = (): void => { console.log(a); }; r(); a = 2; r(); }
{ let a: number; const t = !yes && (a = 1) > 0; const r = (): void => { console.log(t, a); }; r(); a = 2; r(); }
{ let a: number; const t = yes ? 5 : (a = 1); const r = (): void => { console.log(t, a); }; r(); a = 2; r(); }
{ let a: number; const w = (): void => { a = 3; }; const r = (): void => { console.log(a); }; r(); w(); r(); a = 2; r(); }
{ let a: number; const r = (): void => { console.log(a); }; const q = (): number => { r(); return 4; }; a = q(); r(); }
for (let i = 0; i < 3; i++) { let a: number; const r = (): void => { console.log(i, a); }; if (i === 1) { r(); continue; } a = i; r(); }
function f(early: boolean): void { let a: number; const r = (): void => { console.log(a); }; if (early) { r(); return; } a = 1; r(); }
f(true); f(false);
do { let a: number; const r = (): void => { console.log(a); }; if (yes) { r(); break; } a = 1; r(); } while (true);
let g1: number; function rd(): void { console.log(g1); } function wr(): void { g1 = 5; }
rd(); wr(); rd(); g1 = 6; rd();
