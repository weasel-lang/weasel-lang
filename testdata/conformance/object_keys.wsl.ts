// Object.keys of data shapes: the properties an object has, in its own order.
// Most of these objects are never printed, so that nothing but Object.keys
// asks for their order.
const keys = (o: Mixed): string => Object.keys(o).join();

// Literals written in one order, and in several.
interface Fixed { a: number; b: string }
interface Mixed { b: string; a: number }
type Point = { x: number; y: number };
const fixed: Fixed = { a: 1, b: "" };
const p: Point = { x: 1, y: 2 };
console.log(Object.keys(fixed), Object.keys(p));
interface Sized { w: number; h: number }
const s1: Sized = { w: 1, h: 2 };
const s2: Sized = { h: 1, w: 2 };
console.log(Object.keys(s1), Object.keys(s2), Object.keys({ ...s2, w: 3 }), Object.keys({ ...s1 }));
console.log(keys({ a: 1, b: "" }), keys({ b: "", a: 1 }));

// Optional properties of every kind: missing ones are left out, and ones
// added later come last. A property that holds undefined is there.
class Tag { id = 1; run(): void { } }
interface Item {
  id: number;
  name?: string;
  call?: () => void;
  err?: Error;
  hole: number | undefined;
  count?: number | null;
  tag?: Tag;
  list?: string[];
  more?: Record<string, number>;
  kind?: string | number;
}
const it: Item = { hole: undefined, id: 1 };
console.log(Object.keys(it));
it.count = null;
it.call = () => { };
it.name = "";
it.count = 3;
console.log(Object.keys(it));
it.err = new Error("e");
it.tag = new Tag();
it.list = [];
it.more = {};
it.kind = 1;
console.log(Object.keys(it), Object.keys(it).length);
const { id, ...rest } = it;
console.log(id, Object.keys(rest));
[it.id, it.name] = [2, "n"];
console.log(Object.keys(it).slice(0, 3));

// Optional properties that are never added later need no stored order.
interface Opt { a?: number; b: number; c?: number }
const opts: Opt[] = [{ b: 1 }, { a: 1, b: 1 }, { b: 1, c: 1 }, { a: 1, b: 2, c: 3 }];
console.log(opts.map((o) => Object.keys(o).join("-")));

// Nested, inherited and recursive shapes.
interface Base { base: number }
interface Derived extends Base { extra?: number }
const dv: Derived = { base: 1 };
dv.extra = 1;
interface Tree { value: number; next?: Tree }
const tree: Tree = { value: 1 };
tree.next = tree;
const deep = { in: { z: 1, y: 2 }, out: p };
console.log(Object.keys(dv), Object.keys(tree), Object.keys(tree.next), Object.keys(deep), Object.keys(deep.in));

// A discriminated union: the keys of the member the object is.
type Shape = { kind: "circle"; r: number } | { w: number; kind: "rect"; h?: number };
const shapes: Shape[] = [{ kind: "circle", r: 1 }, { r: 1, kind: "circle" }, { kind: "rect", w: 1 }, { w: 1, h: 1, kind: "rect" }];
for (const s of shapes) {
  console.log(Object.keys(s).join());
  if (s.kind === "rect") {
    s.h = 2;
    console.log(Object.keys(s).join());
  }
}

// The argument is evaluated once, and the array is new.
const make = (): Sized => {
  console.log("make");
  return s2;
};
const got = Object.keys(make());
got.push("more");
console.log(got, Object.keys(s2), Object.keys(got.length > 9 ? s1 : s2));

// Printed too: the same order.
const printed: { b?: number; a: number } = { a: 1 };
printed.b = 2;
console.log(printed, Object.keys(printed));
