// Dictionaries (WSL-T-0048): object literals, with quoted, numeric and
// computed keys, shorthand, methods and the spread of dictionaries.
const k = "dyn";
const one = 1;
const dyn: string = "dyn";
const a: string = "a";
const lit: Record<string, number> = { b: 1, "2": 1, a: 2, 1: 1, "x-y": 1, one, [k]: 4, 1e3: 1, 0x10: 2, 1.50: 3, .5: 5 };
console.log(lit);
const computed: Record<string, number> = { [dyn]: 3, [1 + 1]: 4, [`t${dyn}`]: 5, [dyn]: 6, a: 1, [a]: 2 };
console.log(computed);

// Spreads, of a dictionary that may be absent too; a later key replaces the
// value and keeps the place.
const copy: Record<string, number> = { ...lit, zz: 9, ...computed, b: 10 };
console.log(copy, copy !== lit);
const absent: Record<string, number> | undefined = copy.zz === 9 ? undefined : copy;
const spreadAbsent: Record<string, number> = { ...absent, one: 1 };
console.log(spreadAbsent, { ...copy });

// The parts are evaluated from left to right.
const log: string[] = [];
const K = (x: string): string => { log.push("k" + x); return x; };
const V = (x: number): number => { log.push("v" + String(x)); return x; };
const ordered: Record<string, number> = { [K("b")]: V(1), a: V(2), ...{ ...lit }, [K("c")]: V(3) };
console.log(ordered, log);
const src: Record<string, number> = { a: 1, b: 2 };
const change = (): number => { src.b = 3; delete src.a; return 1; };
const twice: Record<string, number> = { ...src, c: change(), ...src };
console.log(twice);
let key = "a";
const rekey = (): number => { key = "b"; return 1; };
const keys: Record<string, number> = { [key]: rekey(), [key]: 2 };
console.log(keys);

// A key that sets the prototype when assigned is an ordinary one here.
const proto: Record<string, number> = { ["__proto__"]: 4, toString: 1 };
console.log(proto, { ...proto });
for (const p of ["__proto__"]) { proto[p] = 5; console.log(proto, delete proto[p], proto); }

// Literals within literals, and where only the context makes a dictionary.
const nested: Record<string, Record<string, number[]>> = { a: { x: [1] }, b: {}, [k]: { [k]: [] } };
console.log(nested, nested.a?.x, nested["a"]?.["y"]);
const sum = (o: Record<string, number>): number => { let t = 0; for (const x in o) t += o[x] ?? 0; return t; };
console.log(sum({}), sum({ a: 1, "b-c": 2 }), sum({ ...src, [k]: 4 }));
const list: Record<string, string>[] = [];
list.push({ a: "x" }, {});
list[0] = { "0": "y", ...list[0] };
console.log(list);
