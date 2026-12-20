// Throwing and catching subclasses of Error (WSL-T-0036) at two levels,
// with and without a name change: catch clauses narrow the caught value
// with instanceof of the subclasses, of their bases and of Error,
// TypeError and RangeError, and read the fields and call the methods
// after narrowing; rethrowing, finally, nested try statements, and an
// error thrown through a value of type Error.

class ValidationError extends Error {
    constructor(public field: string, message: string) {
        super(message);
        this.name = "ValidationError";
    }
    where(): string {
        return "field " + this.field;
    }
}

class RangeCheck extends ValidationError {
    constructor(field: string, public min: number, public max: number) {
        super(field, `${field} must be between ${min} and ${max}`);
    }
    override where(): string {
        return super.where() + ` [${this.min}, ${this.max}]`;
    }
}

class Unnamed extends TypeError {
    hint = "check the type";
}

class Deeper extends Unnamed {}

function validate(age: number): number {
    if (age < 0 || age > 150) {
        throw new RangeCheck("age", 0, 150);
    }
    if (age % 1 !== 0) {
        throw new ValidationError("age", "age must be whole");
    }
    if (age === 42) {
        throw new Deeper("forty-two");
    }
    if (age === 7) {
        throw new Unnamed();
    }
    if (age === 13) {
        throw new RangeError("unlucky");
    }
    return age;
}

function describe(e: Error): string {
    if (e instanceof RangeCheck) {
        return `RangeCheck ${e.name}: ${e.message} (${e.where()}, ${e.min}..${e.max})`;
    }
    if (e instanceof ValidationError) {
        return `ValidationError ${e.name} on ${e.field}: ${e.message} (${e.where()})`;
    }
    if (e instanceof Deeper) {
        return `Deeper ${e.name} [${e.message}] ${e.hint} ${e instanceof Unnamed} ${e instanceof TypeError}`;
    }
    if (e instanceof Unnamed) {
        return `Unnamed ${e.name} [${e.message}] ${e.hint} ${`${e}`}`;
    }
    return `Error ${e.name}: ${e.message} ${e instanceof ValidationError} ${e instanceof RangeError}`;
}

for (const age of [30, -1, 151, 2.5, 42, 7, 13]) {
    try {
        console.log("valid", validate(age));
    } catch (e) {
        if (e instanceof Deeper) {
            console.log("deeper first", e.hint);
        } else if (e instanceof ValidationError) {
            console.log("validation first", e.field, e instanceof RangeCheck);
        }
        if (e instanceof Error) {
            console.log(describe(e));
        }
    }
}

// Narrowing to Error first, then to a subclass.
function check(age: number): void {
    try {
        validate(age);
        console.log("ok", age);
    } catch (e) {
        if (e instanceof Error) {
            const err: Error = e;
            console.log("caught", `${err}`, err instanceof ValidationError, err instanceof Unnamed);
            if (err instanceof RangeCheck) {
                console.log("  range", err.max - err.min, err.field);
            } else if (err instanceof TypeError) {
                console.log("  type", err.name, err instanceof Deeper);
            }
        }
    }
}
check(5);
check(200);
check(42);
check(1.5);

// Rethrowing through finally and nested try statements.
function outer(age: number): string {
    try {
        try {
            validate(age);
            return "fine";
        } catch (e) {
            if (e instanceof RangeCheck) {
                console.log("inner handles", e.where());
                return "range";
            }
            console.log("inner rethrows");
            throw e;
        } finally {
            console.log("inner finally");
        }
    } catch (e) {
        if (e instanceof ValidationError) {
            return "outer: " + e.message;
        }
        if (e instanceof Error) {
            return "outer error: " + e.name;
        }
        return "outer unknown";
    } finally {
        console.log("outer finally");
    }
}
console.log(outer(1));
console.log(outer(-5));
console.log(outer(0.5));
console.log(outer(42));

// Thrown as a value of type Error, caught as its own class.
function fail(e: Error): void {
    throw e;
}
const errors: Error[] = [new RangeCheck("x", 1, 2), new Deeper("d"), new Error("plain")];
for (const e of errors) {
    try {
        fail(e);
    } catch (c) {
        if (c instanceof Error) {
            console.log(describe(c), c === e);
        }
        if (c instanceof RangeCheck) {
            console.log("same object", c === e, c.min);
        }
    }
}
