// What stays unsupported about classes (WSL-T-0034): class expressions,
// decorators, static blocks, extending a library class but Error, TypeError
// and RangeError, abstract fields, classes declared in a function,
// private-name brand checks, reading a method without calling it (decision
// D), the class as a value, members that change how JavaScript converts an
// object, 'this' where the object may lack fields, and in static members.

// @expect WSL2002 @line 9
const Anonymous = class {
    x = 1;
};

// The parameter's type is reported too.
// @expect WSL2001 @line 15
function decorate(_target: unknown): void {}
// @expect WSL2002 @line 17
@decorate
class Decorated {}

class WithStaticBlock {
    static n = 1;
    // @expect WSL2002 @line 23
    static {
        WithStaticBlock.n = 2;
    }
}

class Base {}
// @expect WSL2002 @line 30
class Derived extends SyntaxError {}

// @expect WSL2002 @line 33
abstract class Shape { abstract size: number; }

function local(): number {
    // @expect WSL2002 @line 37
    class Local {
        v = 1;
    }
    return 0;
}

class Brand {
    #id = 1;
    static is(o: Brand): boolean {
        // @expect WSL2002 @line 47
        return #id in o;
    }
}

class Greeter {
    name = "g";
    greet(who: string): string {
        return this.name + who;
    }
}
const g = new Greeter();
// @expect WSL2002 @line 59
const detached = g.greet;
// @expect WSL2002 @line 61
console.log(["a"].map(g.greet));
// @expect WSL2002 @line 63
const Alias = Greeter;

class Stringy {
    // @expect WSL2002 @line 67
    toString(): string {
        return "s";
    }
}

class Early {
    size: number;
    constructor() {
        // @expect WSL2002 @line 76
        this.report();
        this.size = 1;
    }
    report(): void {}
}

class Initializer {
    a = 1;
    // @expect WSL2002 @line 85
    b = this.double();
    double(): number {
        return this.a * 2;
    }
}

class Statics {
    static base = 1;
    static get(): number {
        // @expect WSL2002 @line 95
        return this.base;
    }
}

class Definite {
    // @expect WSL2002 @line 101
    value!: number;
}

class StaticUndefined {
    // @expect WSL2002 @line 106
    static count: number;
}
