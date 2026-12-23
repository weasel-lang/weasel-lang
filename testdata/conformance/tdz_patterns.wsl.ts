// Functions in the initializer of a pattern that use the names it declares
// (found with WSL-T-0027).

const stash: (() => number)[] = [];
function safe(f: () => number): number { try { return f(); } catch (e) { if (e instanceof Error) console.log(e.name, e.message); return -1; } }
function nested(): void {
    const { x: a = safe((): number => {
        stash.push((): number => {
            const { x: c = 1, y: d }: { x?: number; y: number } = { y: safe((): number => { function g(): number { return d; } return 2; }) };
            return c + d;
        });
        return 6;
    }), y: b }: { x?: number; y: number } = { y: 3 };
    console.log(a, b);
}
nested();
for (const f of stash) console.log(f());
function unused(): void {
    const { x: p = 1, y: q }: { x?: number; y: number } = { y: safe((): number => { const h = (): number => q + 1; return stash.length > 9 ? h() : 5; }) };
    console.log(p, q);
    const [m, n] = [safe((): number => { function k(): number { return n; } return 7; }), safe((): number => m)];
    console.log(m, n);
}
unused();
