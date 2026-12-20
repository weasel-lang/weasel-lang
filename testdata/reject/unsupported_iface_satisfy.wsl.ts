// What stays unsupported about satisfying a behavioural interface
// (WSL-T-0037), as the lowering reports it where a value is converted: a
// method with another signature in Go, a method for a property holding a
// function and a function-holding field for a method (decision D), a
// getter without a setter for a writable property, a missing optional
// property that the program assigns through an interface, a data shape as
// an interface and back (rule 5), arrays of a class as arrays of an
// interface, and two interfaces whose Go methods differ.

interface Saver {
    save(x: number): void;
    hook: () => number;
    count: number;
    tag?: string;
}
class WrongResult {
    hook = (): number => 1;
    count = 0;
    save(x: number): number { return x; }
}
// @expect WSL2002 @line 22
const a: Saver = new WrongResult();
class MethodForHook {
    count = 0;
    save(x: number): void {}
    hook(): number { return 1; }
}
// @expect WSL2002 @line 29
const b: Saver = new MethodForHook();
class FieldForSave {
    count = 0;
    hook = (): number => 1;
    save = (x: number): void => {};
}
// @expect WSL2002 @line 36
const c: Saver = new FieldForSave();
class GetterOnly {
    hook = (): number => 1;
    save(x: number): void {}
    get count(): number { return 0; }
}
// @expect WSL2002 @line 43
const d: Saver = new GetterOnly();
class NoTag {
    hook = (): number => 1;
    count = 0;
    save(x: number): void {}
}
// @expect WSL2002 @line 50
const e: Saver = new NoTag();
e.tag = "added";

interface Point { x: number; y: number; move: () => void }
interface Movable { x: number; y: number; move(): void }
const p: Point = { x: 1, y: 2, move: () => {} };
// @expect WSL2002 @line 57
const m: Movable = p;
const mv: Movable = { x: 1, y: 2, move() {} };
// @expect WSL2002 @line 60
const back: Point = mv;
const many = [new NoTag()];
// @expect WSL2002 @line 63
const savers: Saver[] = many;
interface Loose { m(x?: number): number }
interface Strict { m(): number }
const loose: Loose = { m: (x) => x ?? 0 };
// @expect WSL2002 @line 68
const strict: Strict = loose;
console.log(strict.m(), a.count, b.count, c.count, d.count, m.x, back.x, savers.length);
