// A result type, { ok: true; value: number } | { ok: false; error: string }
// (WSL-T-0038): a union discriminated by a boolean, narrowed by testing the
// discriminant for truthiness, with '!', in early returns and in a
// conditional; literals of it returned and mapped.

type Result = { ok: true; value: number } | { ok: false; error: string };
function parse(s: string): Result {
    const n = Number(s);
    if (Number.isNaN(n)) return { ok: false, error: "not a number: " + s };
    return { ok: true, value: n };
}
for (const s of ["1", "x", "2.5"]) {
    const r = parse(s);
    if (r.ok) {
        console.log("value", r.value);
    } else {
        console.log("error", r.error);
    }
    if (!r.ok) continue;
    console.log("doubled", r.value * 2, r);
}
const rs: Result[] = ["4", "y"].map(parse);
console.log(rs, rs.filter((r) => r.ok).length);
const r0 = rs[0];
console.log(r0 !== undefined && r0.ok ? r0.value : -1);


type Flag2 = { ok: true } | { ok: false; reason: string };
function check(n: number): Flag2 {
    return n % 2 === 0 ? { ok: true } : { ok: false, reason: "odd " + n };
}
const checks = [1, 2, 3].map(check);
console.log(checks, checks.map((c) => (c.ok ? "fine" : c.reason)).join("; "));
const failing = checks.filter((c) => !c.ok);
for (const c of failing) {
    if (c.ok) continue;
    console.log("failing:", c.reason);
}
function unwrap(r: Result, fallback: number): number {
    if (r.ok === true) return r.value;
    if (r.ok === false && r.error !== "") return fallback;
    return -1;
}
console.log(unwrap(parse("7"), 0), unwrap(parse("z"), 0));
