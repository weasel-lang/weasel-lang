// What stays unsupported about subclasses of Error (WSL-T-0036): assigning
// the name anywhere but in a statement 'this.name = …' of a constructor,
// declaring the members an error has from Error, the options argument of
// Error's constructor, the other members of an error, printing one (alone,
// in an array or in an object), String(e), an error as a condition, and
// extending another error class of the library.
// @expect WSL2003 @line 34
// @expect WSL2003 @line 41
// @expect WSL2003 @line 44
// @expect WSL2003 @line 45
// @expect WSL2002 @line 49
// @expect WSL2002 @line 50
// @expect WSL2002 @line 53
// @expect WSL2003 @line 59
// @expect WSL2003 @line 63
// @expect WSL2003 @line 65
// @expect WSL2003 @line 66
// @expect WSL2003 @line 67
// @expect WSL2003 @line 68
// @expect WSL2003 @line 69
// @expect WSL2003 @line 70
// @expect WSL2003 @line 71
// @expect WSL2003 @line 72
// @expect WSL2002 @line 73
// @expect WSL2002 @line 76
class NotFound extends Error {
    code: number;
    constructor(message: string) {
        super(message);
        this.name = "NotFound";
        this.code = 404;
    }
    rename(): void {
        this.name = "Other";
    }
}
class Twice extends NotFound {
    constructor() {
        super("twice");
        const later = (): void => {
            this.name = "Later";
        };
        later();
        this.name += "!";
        console.log(this);
    }
}
class Declares extends Error {
    name = "Declares";
    message = "m";
}
class Parameter extends Error {
    constructor(public stack: string) {
        super("p");
    }
}
class WithOptions extends Error {
    constructor(message: string) {
        super(message, { cause: 1 });
    }
}
class Implicit extends Error {}
const options = new Implicit("a", { cause: 2 });
const nf = new NotFound("x");
nf.name = "q";
nf.message = "q";
console.log(nf.stack);
console.log(nf.toString());
console.log(nf);
console.error([nf]);
console.log({ nf });
console.log(String(nf));
if (nf) {
    console.log("always");
}
class Syntax extends SyntaxError {}
