// Classes: fields with and without initializers, a constructor with
// parameter properties, methods that use this, arrow-function fields that
// capture this, the accessibility modifiers and readonly, and methods that
// return this.

class Point {
    x: number;
    y: number;
    constructor(x: number, y: number) {
        this.x = x;
        this.y = y;
    }
    length2(): number {
        return this.x * this.x + this.y * this.y;
    }
    plus(o: Point): Point {
        return new Point(this.x + o.x, this.y + o.y);
    }
    moveBy(dx: number, dy: number): this {
        this.x += dx;
        this.y += dy;
        return this;
    }
    describe(): string {
        return `(${this.x}, ${this.y}) with square length ${this.length2()}`;
    }
}

const p = new Point(3, 4);
console.log(p);
console.log(p.length2(), p.describe());
const q = p.plus(new Point(1, 1));
console.log(q, p);
p.moveBy(1, 0).moveBy(0, 2);
console.log(p.x, p.y, p.describe());

// Parameter properties with every modifier, and fields with and without
// initializers.
class Account {
    balance = 0;
    readonly history: number[] = [];
    note: string | undefined;
    constructor(
        public readonly owner: string,
        private limit: number,
        protected currency: string = "EUR",
    ) {}
    deposit(amount: number): boolean {
        if (this.balance + amount > this.limit) {
            return false;
        }
        this.balance += amount;
        this.history.push(amount);
        return true;
    }
    summary(): string {
        return this.owner + " has " + this.balance + " " + this.currency;
    }
}

const acct = new Account("ada", 100);
console.log(acct);
console.log(acct.deposit(60), acct.deposit(50), acct.deposit(40));
console.log(acct.summary(), acct.history);
acct.note = "checked";
console.log(acct);
const usd = new Account("bob", 10, "USD");
usd.deposit(10);
console.log(usd.summary(), usd);

// Arrow-function fields capture this; methods call each other.
class Counter {
    count = 0;
    step: number;
    increment = (): void => {
        this.count += this.step;
    };
    incrementBy = (times: number): number => {
        for (let i = 0; i < times; i++) {
            this.increment();
        }
        return this.count;
    };
    constructor(step: number) {
        this.step = step;
    }
    reset(): void {
        this.count = 0;
    }
}

const c = new Counter(3);
c.increment();
c.increment();
console.log(c.count, c.incrementBy(4));
const inc = c.increment;
inc();
console.log(c.count);
c.reset();
const later: (() => void)[] = [c.increment, c.increment];
for (const f of later) {
    f();
}
console.log(c.count);

// A field initializer may read the fields before it; a class without a
// constructor; an empty class; a class body with a stray semicolon.
class Box {
    width = 2;
    height = this.width * 3;
    area = this.width * this.height;
    label = "box " + this.area;
}
console.log(new Box());

class Nothing {}
console.log(new Nothing());

class Stray {
    a = 1;
    describe(): string {
        return "stray " + this.a;
    };
    b = 2;
}
console.log(new Stray(), new Stray().describe());

// Methods with optional, default and rest parameters, and fields of every
// kind of type.
class Shelf {
    books: string[] = [];
    owner?: string;
    rating: number | null = null;
    add(...titles: string[]): number {
        for (const t of titles) {
            this.books.push(t);
        }
        return this.books.length;
    }
    rate(stars?: number, scale = 5): string {
        this.rating = stars ?? null;
        return stars === undefined ? "unrated" : stars + "/" + scale;
    }
}

const shelf = new Shelf();
console.log(shelf.add("a", "b"), shelf.add(), shelf.add("c"));
console.log(shelf.rate(), shelf.rate(4), shelf.rate(9, 10));
console.log(shelf);
shelf.rate();
shelf.owner = "cy";
console.log(shelf);

// An object is a reference: a function that changes it changes it for
// every holder.
function grow(b: Box): void {
    b.width += 10;
}
const box = new Box();
const same = box;
grow(same);
console.log(box.width, same === box, new Box() === box);
