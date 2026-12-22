// Maps and sets with different types of keys or values are kept apart
// (WSL-A-0003 rule 5): through the wider type, an entry could be added that
// the narrower one leaves out. Literal types, undefined and null count too.
// @expect WSL2002 @line 40
// @expect WSL2002 @line 29
// @expect WSL2002 @line 30
// @expect WSL2002 @line 31
// @expect WSL2002 @line 32
// @expect WSL2002 @line 33
// @expect WSL2002 @line 34
// @expect WSL2002 @line 35
// @expect WSL2002 @line 36
// @expect WSL2002 @line 37
// @expect WSL2002 @line 39
// @expect WSL2002 @line 42
// @expect WSL2002 @line 43
// @expect WSL2002 @line 44
// @expect WSL2002 @line 45
interface Point { x: number }
class Animal { legs = 4; }
class Dog extends Animal { name = "rex"; }
const m = new Map<string, number>();
const literals = new Map<"a" | "b", 1 | 2>();
const dogs = new Set<Dog>();
const points = new Map<string, Point>();
const strings = new Set<string>();
const some = new Map<string, string | number>();
const sets = new Map<string, Set<Dog>>();
const wideKeys: Map<string, 1 | 2> = literals;
const wideValues: ReadonlyMap<"a" | "b", number> = literals;
const maybe: Map<string, number | undefined> = m;
const nullable: Map<string, Point | null> = points;
const mixed: ReadonlySet<string | number> = strings;
const moreMixed: Map<string, string | number | boolean> = some;
const animals: ReadonlySet<Animal> = dogs;
const list: Set<Animal>[] = [dogs];
const holder: { set: Set<Animal> } = { set: dogs };
function take(s: ReadonlySet<Animal>): void { }
take(dogs);
function give(): ReadonlySet<Animal> { return dogs; }
let v: ReadonlySet<Animal> = new Set();
v = dogs;
const nested: Map<string, ReadonlySet<Animal>> = sets;
const make: () => ReadonlySet<Animal> = (): Set<Dog> => dogs;
const sized: { readonly size: number } = m;
