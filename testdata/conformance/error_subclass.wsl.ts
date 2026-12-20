// Subclasses of Error, TypeError and RangeError (WSL-T-0036), without
// throwing: construction with explicit and implicit constructors at two and
// three levels (in JavaScript's order, with side effects), name and message
// before and after 'this.name = …', `${e}` and "x" + e, empty names and
// messages, fields, methods, overrides, abstract classes and statics, and
// objects of the subclasses as values of type Error: arrays, unions,
// parameters, results, ===, and instanceof both ways.

let log: string[] = [];
function t(s: string): string {
    log.push(s);
    return s;
}
function flush(): void {
    console.log(log.join(" | "));
    log = [];
}

class AppError extends Error {
    first = t("AppError.first: " + this.name + ": " + this.message);
    constructor(message: string | undefined, public code = Number(t("400"))) {
        t("before super");
        super(message);
        t("after super: " + this.name + ": [" + this.message + "]");
        this.name = this.message.startsWith("not") ? t("NotFoundish") : t("AppError");
        t("named " + this.name);
    }
    describe(): string {
        return `${this.name}/${this.code}: ${this.detail()}`;
    }
    detail(): string {
        return "app detail";
    }
}

class NotFound extends AppError {
    resource = t("NotFound.resource " + this.name);
    constructor(resource: string) {
        super(t(`not found: ${resource}`), 404);
        this.resource = resource;
        t("NotFound body " + this.code);
    }
    override detail(): string {
        return "missing " + this.resource + " (" + super.detail() + ")";
    }
}

class Gone extends NotFound {
    since = 1999;
}

const a = new AppError("boom");
flush();
const a2 = new AppError(undefined, 500);
flush();
const nf = new NotFound("page");
flush();
const g = new Gone("old page");
flush();
for (const e of [a, a2, nf, g]) {
    console.log(e.name, "[" + e.message + "]", e.code, `${e}`, "x" + e, e + "!", e.describe());
}
console.log(g.since, g.resource, g.first);

// Implicit constructors pass the message on to Error's.
class Plain extends Error {}
class Plain2 extends Plain {
    extra = "e";
}
class Bad extends TypeError {}
class Worse extends Bad {
    level = 2;
}
class Far extends RangeError {
    constructor(public distance: number) {
        super();
    }
}
const maybe: string | undefined = log.length > 0 ? "never" : undefined;
const plains = [new Plain(), new Plain("p"), new Plain(undefined), new Plain(maybe), new Plain2("two")];
for (const p of plains) {
    console.log(p.name, "[" + p.message + "]", `[${p}]`);
}
const w = new Worse("worse");
const far = new Far(3);
console.log(w.name, w.message, `${w}`, w.level, far.name, `[${far}]`, far.distance);

// An empty name, before and after an empty message.
class Nameless extends Error {
    constructor(message?: string) {
        super(message);
        this.name = "";
    }
}
console.log(`[${new Nameless("only the message")}]`, `[${new Nameless()}]`, "[" + new Nameless("m").name + "]");

// Abstract classes and statics.
abstract class HttpError extends Error {
    static created = 0;
    abstract status(): number;
    constructor(message: string) {
        super(message);
        HttpError.created++;
    }
    line(): string {
        return this.status() + " " + this.message;
    }
}
class Teapot extends HttpError {
    status(): number {
        return 418;
    }
}
class Unavailable extends HttpError {
    constructor() {
        super("try later");
        this.name = "Unavailable";
    }
    status(): number {
        return 503;
    }
    static make(): Unavailable {
        return new Unavailable();
    }
}
const https: HttpError[] = [new Teapot("short and stout"), Unavailable.make()];
console.log(https.map((h) => h.line()).join("; "), HttpError.created, https[1]?.name);

// Objects of the subclasses as values of type Error.
function label(e: Error): string {
    return `${e.name}<${e.message}>`;
}
function pick(i: number): Error {
    if (i === 0) {
        return nf;
    }
    return i === 1 ? new Bad("bad") : new RangeError("range");
}
const errors: Error[] = [a, nf, g, w, new Error("plain"), new TypeError("type")];
errors.push(far);
errors.push(pick(0), pick(1), pick(2));
console.log(errors.map(label).join(" "));
for (const e of errors) {
    console.log(
        e instanceof AppError,
        e instanceof NotFound,
        e instanceof Gone,
        e instanceof TypeError,
        e instanceof RangeError,
        e instanceof Bad,
        e instanceof Worse,
        e === nf,
        e === a,
    );
    if (e instanceof NotFound) {
        console.log("  resource", e.resource, e.describe());
    }
    if (e instanceof Bad && e instanceof Worse) {
        console.log("  level", e.level);
    }
}
console.log(errors.indexOf(g), errors.includes(w), errors.filter((e) => e instanceof AppError).length);

// Unions, absent values and identity.
const u = errors.length > 3 ? new NotFound("u") : new TypeError("t");
console.log(u.message, u instanceof NotFound, u instanceof AppError, u instanceof TypeError);
function show(e: Error | undefined): void {
    if (e instanceof AppError) {
        console.log("app", e.code);
    } else {
        console.log("not app", e === undefined);
    }
}
show(undefined);
show(nf);
show(new Error("e"));
function lookup(i: number): NotFound | null {
    return i > 0 ? nf : null;
}
const found: Error | null = lookup(1);
const notFound: Error | null = lookup(0);
console.log(found === nf, notFound === null, found !== notFound, found?.message, notFound?.message);
function absent(i: number): Gone | null | undefined {
    return i === 0 ? null : i === 1 ? undefined : new Gone("absent " + i);
}
for (const i of [0, 1, 2]) {
    const x = absent(i);
    const y: Error | null | undefined = x;
    console.log(y instanceof Gone, y instanceof AppError, y === x, y?.name, x?.since, y === null, y === undefined);
    if (y instanceof Gone) {
        console.log("  narrowed", y.since, y.resource);
    }
}
function same(x: Error, y: Gone | undefined): boolean {
    return x === y;
}
console.log(same(g, g), same(nf, g), same(g, undefined));
console.log(nf instanceof Error, w instanceof TypeError, w instanceof RangeError, far instanceof RangeError);

// Functions that take or return errors.
function each(cb: (e: NotFound) => void): void {
    cb(nf);
    cb(g);
}
each((e: Error) => console.log("cb", e.message));
const make: () => Error = () => new Gone("made");
console.log(make().message, make() instanceof Gone);
