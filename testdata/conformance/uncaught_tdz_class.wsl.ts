// A class used by a method before its declaration, uncaught (WSL-T-0027).

class Q { m(): number { return new P().v; } }
function go(): void { try { console.log(new Q().m()); } finally { console.log("fin"); } }
go();
class P { v = 1; }
