// Printing objects of classes as Node.js does: the class name, the fields
// in definition order (parameter properties first), no private fields,
// accessors or static members, [Name] beyond depth 2, and with %o the
// accessors, which are properties of the class's prototype.

class Empty {}

class OnlyGetter {
    get g(): number {
        return 1;
    }
}

class Mixed {
    static shared = "not printed";
    a: number | null = null;
    b: string | undefined;
    c: number[] = [1, 2, 3];
    #hidden = "no";
    constructor(public first: boolean) {}
    get both(): number {
        return this.c.length;
    }
    set both(v: number) {
        this.c.push(v);
    }
    set onlySet(v: string) {
        this.b = v;
    }
    get onlyGet(): string {
        return this.#hidden;
    }
    method(): number {
        return 1;
    }
}

const m = new Mixed(true);
console.log(new Empty(), new OnlyGetter(), m);
console.log("%o", new Empty());
console.log("%o", new OnlyGetter());
console.log("%o", m);
console.log("%O", m);
console.log("%j", m);
console.log("%s", m);
console.log("%s and %s", new Empty(), [m]);
console.log("%d %i %f", m, m, m);
m.onlySet = "set";
m.both = 4;
m.a = 7;
console.log(m, m.both, m.onlyGet);

// Nesting: objects of classes inside objects, arrays and other classes,
// printed as [Name] beyond depth 2 (and depth 4 for %o).
class Wrap {
    constructor(public inner: Wrap | null, public tag: string) {}
    get size(): number {
        return 1;
    }
}
let w: Wrap | null = null;
for (let i = 0; i < 6; i++) {
    w = new Wrap(w, "w" + i);
}
console.log(w);
console.log("%o", w);
console.log({ list: [new Wrap(null, "x")], one: { two: { three: new Wrap(null, "y") } } });
console.log([[[new Empty(), new Empty()]]], [[[new OnlyGetter()]]]);

// Line breaking: a long object breaks one field per line, at the same width
// as data shapes.
class Wide {
    alpha = "aaaaaaaaaa";
    beta = "bbbbbbbbbb";
    gamma = "cccccccccc";
    delta = "dddddddddd";
    epsilon = 12345;
}
class Narrow {
    a = 1;
    b = 2;
}
console.log(new Wide());
console.log([new Narrow(), new Narrow(), new Narrow(), new Narrow(), new Narrow(), new Narrow(), new Narrow()]);
console.error(new Narrow(), "%o", new Wide());
