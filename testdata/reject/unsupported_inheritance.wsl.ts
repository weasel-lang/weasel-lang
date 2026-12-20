// What stays unsupported about inheritance (WSL-T-0035): decision E (a
// constructor must not let a subclass's code see the object before the
// subclass's fields exist), super(…) other than as a statement of its own,
// a return before it, super in static members and field initializers,
// writing an inherited static through a subclass, overrides that change
// the member's kind or Go type, redeclared fields without an initializer,
// abstract fields, and the type 'this' outside a method's result type.

function show(b: Base): void {
    console.log(b.n);
}

class Base {
    n = 1;
    constructor() {
        // @expect WSL2002 @line 17
        this.init();
        // @expect WSL2002 @line 19
        this.helper();
        this.safe();
        // @expect WSL2002 @line 22
        show(this);
        // @expect WSL2002 @line 24
        console.log(this);
        this.later = () => this.init();
    }
    later = (): void => {};
    init(): void {}
    helper(): void {
        this.init();
    }
    safe(): void {
        this.n++;
    }
}

class Derived extends Base {
    m = 5;
    override init(): void {
        console.log(this.m);
    }
}

class Branching extends Base {
    constructor(f: boolean) {
        if (f) {
            // @expect WSL2002 @line 48
            return;
        }
        super();
    }
}

class Nested extends Base {
    constructor(f: boolean) {
        // @expect WSL2002 @line 58
        // @expect WSL2002 @line 58
        f ? super() : super();
    }
}

class Statics {
    static count = 0;
    static make(): number {
        return 1;
    }
}
class SubStatics extends Statics {
    static twice(): number {
        // @expect WSL2002 @line 71
        return super.make() * 2;
    }
}
// @expect WSL2002 @line 75
SubStatics.count = 1;

class Shape {
    get size(): number {
        return 1;
    }
    set size(_v: number) {}
    area(x: number): number {
        return x;
    }
    me(): this {
        return this;
    }
    // @expect WSL2001 @line 89
    other: this | null = null;
}
// @expect WSL2001 @line 92
class OnlyGetter extends Shape {
    override get size(): number {
        return 2;
    }
}
// @expect WSL2001 @line 98
class OptionalParam extends Shape {
    override area(x?: number): number {
        return x ?? 0;
    }
}
// @expect WSL2001 @line 104
class Redeclared extends Base {
    override n: number;
    constructor() {
        super();
        this.n = 2;
    }
}

abstract class Abstract {
    // @expect WSL2002 @line 114
    abstract value: number;
}

