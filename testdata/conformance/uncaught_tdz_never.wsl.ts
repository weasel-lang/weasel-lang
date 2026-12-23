// A variable of type never has no value ever: each access from a function comes
// before its initialization (WSL-T-0027).

function fail(): never { throw new Error("fail"); }
function use(): void { const n: number = nothing; console.log(n); }
try { use(); } catch (e) { if (e instanceof Error) console.log(e.name, e.message); }
const nothing: never = fail();
