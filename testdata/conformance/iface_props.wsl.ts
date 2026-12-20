// Interfaces holding data properties and methods (WSL-T-0037): a property
// is reached through Go accessor methods, so a class's field, a class's
// getter and setter, and an object literal's property all satisfy it.
// Assignments, compound assignments and ++ evaluate the object once and
// call the getter and setter in JavaScript's order; readonly and optional
// properties, properties holding functions, an optional property that a
// class does not have, and an object of a subclass of Error.

interface Account {
    owner: string;
    balance: number;
    readonly id: number;
    note?: string;
    deposit(amount: number): number;
    onChange: (balance: number) => void;
}

class Plain {
    owner = "plain";
    balance = 0;
    readonly id = 1;
    onChange = (b: number): void => {
        console.log("plain changed", b);
    };
    deposit(amount: number): number {
        this.balance += amount;
        this.onChange(this.balance);
        return this.balance;
    }
}

class Audited {
    #balance = 0;
    log: string[] = [];
    owner = "audited";
    id = 2;
    note = "watched";
    onChange = (b: number): void => {
        this.log.push(`changed ${b}`);
    };
    get balance(): number {
        this.log.push("get");
        return this.#balance;
    }
    set balance(v: number) {
        this.log.push(`set ${v}`);
        this.#balance = v;
    }
    deposit(amount: number): number {
        this.balance = this.balance + amount;
        this.onChange(this.#balance);
        return this.#balance;
    }
}

const plain = new Plain();
const audited = new Audited();
const accounts: Account[] = [plain, audited];
for (const acc of accounts) {
    acc.deposit(10);
    acc.balance += 5;
    acc.balance *= 2;
    acc.balance++;
    ++acc.balance;
    acc.owner = acc.owner + "!";
    console.log(acc.id, acc.owner, acc.balance, acc.note, acc.note === undefined);
}
console.log(audited.log);

// The object of a compound assignment is evaluated once, before the
// right-hand side; the getter runs before the right-hand side, the setter
// after.
let order = "";
function which(i: number): Account {
    order += `which${i} `;
    const acc = accounts[i];
    if (acc === undefined) {
        return plain;
    }
    return acc;
}
function amount(n: number): number {
    order += `amount${n} `;
    return n;
}
which(1).balance += amount(3);
which(1).balance = amount(100);
const before = which(0).balance++;
console.log(order, before, plain.balance, audited.balance);
console.log(audited.log.slice(-6));

// A property holding a function is a value: read it, call it, replace it.
const notify = plain.onChange;
notify(1);
accounts[0]?.onChange(2);
const asAccount: Account = plain;
asAccount.onChange = (b) => console.log("replaced", b);
asAccount.deposit(1);
plain.onChange(3);

// An optional property that the object literal leaves out is missing until
// assigned, and then goes after the others.
interface Memo {
    title: string;
    note?: string;
    pages?: number;
    render(): string;
}
const memo: Memo = {
    title: "memo",
    render() {
        return `${memo.title}: ${memo.note ?? "-"}`;
    },
};
console.log(memo.note, memo.render(), memo);
memo.pages = 2;
memo.note = "noted";
memo.pages++;
console.log(memo.note, memo.pages, memo.render(), memo);

// An optional property that a class does not have reads as undefined.
interface Labelled {
    label(): string;
    color?: string;
    readonly weight?: number;
}
class Box {
    label(): string {
        return "box";
    }
}
class Tin {
    weight = 3;
    label(): string {
        return "tin";
    }
}
const labelled: Labelled[] = [new Box(), new Tin(), { label: () => "lit", color: "red" }];
for (const l of labelled) {
    console.log(l.label(), l.color, l.weight, l.color === undefined);
}
console.log(labelled);

// An object of a subclass of Error with the interface's members.
interface Coded {
    readonly code: number;
    describe(): string;
}
class HttpError extends Error {
    code: number;
    constructor(code: number, message: string) {
        super(message);
        this.code = code;
        this.name = "HttpError";
    }
    describe(): string {
        return `${this.code} ${this.message}`;
    }
}
const coded: Coded[] = [new HttpError(404, "not found"), { code: 200, describe: () => "ok" }];
console.log(coded.map((c) => c.describe()), coded.map((c) => c.code));
const first = coded[0];
if (first instanceof HttpError) {
    console.log("http", first.name, first.message, first.code === 404);
}
try {
    const e = coded[0];
    if (e instanceof HttpError) {
        throw e;
    }
} catch (e) {
    if (e instanceof HttpError) {
        console.log("caught", e.describe());
    }
}
