// Object spread (WSL-T-0033): the properties of each source are copied in
// the source's own order when the part is evaluated; a later property
// overwrites an earlier one in place; a missing optional property is not
// copied; a source that is null or undefined copies nothing.
interface P {
    x: number;
    y: number;
    p?: number;
}
const a: P = { x: 1, y: 2 };
const b: P = { y: 3, x: 4, p: 5 };
const copy: P = { ...a };
console.log(copy, { ...b }, copy === a);
console.log({ ...a, x: 9 }, { ...a, p: 7 }, { p: 7, ...a }, { p: 7, ...b });
console.log({ ...a, ...b }, { ...b, ...a }, { z: 0, ...b, x: -1 });

function maybe(k: number): P | undefined {
    return k > 0 ? b : undefined;
}
function orNull(k: number): P | null {
    return k > 0 ? a : null;
}
console.log({ ...maybe(0) }, { ...maybe(1) }, { z: 0, ...maybe(0) }, { z: 0, ...maybe(1) }, { ...orNull(0), q: 1 }, { ...orNull(1), q: 1 });

// The order of the new object follows the source's, also when the source
// gained a property later.
const c = { ...b, x: 100 };
console.log(c);
c.p = 8;
console.log(c);
const late: P = { x: 0, y: 0 };
late.p = 1;
console.log({ ...late }, { ...late, x: 5 });

// Each source is evaluated and copied before the parts after it.
const s = { v: 1, w: 2 };
let t = 0;
function bump(): number {
    s.v = 50;
    return ++t;
}
console.log({ ...s, w: bump() }, s);
function get(): { v: number; w: number } {
    console.log("get");
    return s;
}
function first(): boolean {
    console.log("first");
    return true;
}
console.log({ k: first(), ...get(), last: get().v });

// Updating immutable state, nested.
interface State {
    count: number;
    pos: P;
    history: number[];
}
const state: State = { count: 0, pos: a, history: [] };
const next: State = { ...state, count: state.count + 1, pos: { ...state.pos, y: 20 }, history: [...state.history, state.count] };
console.log(next, next.pos === a, state.pos === a, state);
function step(st: State): State {
    return { ...st, count: st.count + 1, history: [...st.history, st.count] };
}
console.log(step(step(next)));
const moved: P[] = [a, b].map((e) => ({ ...e, x: e.x * 10 }));
console.log(moved);
