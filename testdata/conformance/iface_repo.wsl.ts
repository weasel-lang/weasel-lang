// Behavioural interfaces (WSL-T-0037): a repository-style interface with
// two implementations, one that says 'implements' and one that does not,
// passed to the same functions; a class hierarchy whose base-typed values
// become interface values that dispatch to the subclass; identity, arrays,
// optional values, instanceof narrowing and printing through the interface.

interface User {
    id: number;
    name: string;
}

interface Repo {
    find(id: number): User | undefined;
    save(u: User): void;
    all(): User[];
    readonly size: number;
}

class MemoryRepo implements Repo {
    private users: User[] = [];
    find(id: number): User | undefined {
        return this.users.find((u) => u.id === id);
    }
    save(u: User): void {
        const i = this.users.findIndex((x) => x.id === u.id);
        if (i >= 0) {
            this.users[i] = u;
        } else {
            this.users.push(u);
        }
    }
    all(): User[] {
        return this.users.slice();
    }
    get size(): number {
        return this.users.length;
    }
}

// No 'implements': it satisfies Repo by its members alone.
class LastOnlyRepo {
    last: User | undefined = undefined;
    saves = 0;
    find(id: number): User | undefined {
        return this.last !== undefined && this.last.id === id ? this.last : undefined;
    }
    save(u: User): void {
        this.saves++;
        this.last = u;
    }
    all(): User[] {
        return this.last === undefined ? [] : [this.last];
    }
    get size(): number {
        return this.last === undefined ? 0 : 1;
    }
}

function seed(repo: Repo, names: string[]): Repo {
    names.forEach((name, i) => repo.save({ id: i + 1, name }));
    return repo;
}

function describe(label: string, repo: Repo): void {
    console.log(label, repo.size, repo.find(1)?.name, repo.find(2)?.name ?? "-", repo.all().map((u) => u.name).join(","));
}

const memory = new MemoryRepo();
const lastOnly = new LastOnlyRepo();
describe("memory", seed(memory, ["ada", "bob", "cy"]));
describe("last", seed(lastOnly, ["ada", "bob"]));
memory.save({ id: 2, name: "bea" });
describe("memory again", memory);
console.log(lastOnly.saves, lastOnly.last);

// Interface values: identity, arrays, optional values.
const repos: Repo[] = [memory, lastOnly];
repos.push(new MemoryRepo());
console.log(repos.length, repos[0] === memory, repos[1] === memory, repos.indexOf(lastOnly), repos.includes(memory));
const same: Repo = memory;
console.log(same === repos[0], same === memory, memory === same);
let current: Repo | undefined = repos.find((r) => r.size === 0);
console.log(current?.size, current === repos[2]);
current = repos.find((r) => r.size > 10);
console.log(current?.size, current === undefined);
function pick(i: number): Repo | null | undefined {
    return i === 0 ? null : i === 1 ? undefined : repos[i - 2];
}
for (let i = 0; i < 4; i++) {
    const r = pick(i);
    if (r instanceof MemoryRepo) {
        console.log(i, "memory", r.size, r === memory);
    } else if (r instanceof LastOnlyRepo) {
        console.log(i, "last", r.saves, r.last?.name);
    } else {
        console.log(i, r, r === null, r === undefined);
    }
}

// Printing a value of the interface prints the object it holds.
console.log(same);
console.log(repos);
const lastRepo: Repo = lastOnly;
console.log("%o %s %j", lastRepo, lastRepo, lastRepo);

// A hierarchy: a value of the base class points into the subclass's
// object, and becomes the subclass's object as an interface value.
interface Shape {
    area(): number;
    describe(): string;
    readonly kind: string;
}

abstract class Base {
    readonly kind: string;
    constructor(kind: string) {
        this.kind = kind;
    }
    abstract area(): number;
    describe(): string {
        return `${this.kind} of area ${this.area()}`;
    }
}

class Circle extends Base {
    constructor(readonly r: number) {
        super("circle");
    }
    area(): number {
        return 3 * this.r * this.r;
    }
}

class Square extends Base {
    constructor(readonly side: number) {
        super("square");
    }
    area(): number {
        return this.side * this.side;
    }
    describe(): string {
        return "a " + super.describe();
    }
}

function total(shapes: Shape[]): number {
    let sum = 0;
    for (const s of shapes) {
        sum += s.area();
    }
    return sum;
}

const square = new Square(3);
const asBase: Base = square;
const shapes: Shape[] = [new Circle(1), asBase, new Circle(2)];
console.log(total(shapes), shapes.map((s) => s.describe()));
const fromBase: Shape = asBase;
console.log(fromBase === square, fromBase === shapes[1], fromBase instanceof Square, fromBase instanceof Circle, fromBase instanceof Base);
if (fromBase instanceof Square) {
    console.log("side", fromBase.side, fromBase === asBase);
}
console.log(fromBase, shapes.indexOf(asBase), shapes.indexOf(square));
