// A class's generated Go: the struct (parameter properties first), the
// constructor (field initializers, default values, parameter properties,
// body), methods and accessors on *Account with the receiver this, a
// static field and method as package-level declarations, and the table
// that printing reads (private fields hidden, accessors for %o).

class Account {
    static opened = 0;
    #pin: string;
    balance = 0;
    history: number[] = [];
    constructor(public readonly owner: string, pin: string, private limit = 100) {
        this.#pin = pin;
        Account.opened++;
    }
    deposit(amount: number): boolean {
        if (this.balance + amount > this.limit) {
            return false;
        }
        this.balance += amount;
        this.history.push(amount);
        return true;
    }
    get last(): number | undefined {
        return this.history[this.history.length - 1];
    }
    set limitTo(v: number) {
        this.limit = v;
    }
    check(pin: string): boolean {
        return this.#pin === pin;
    }
    static describe(a: Account): string {
        return a.owner + ": " + a.balance;
    }
}

const a = new Account("ada", "1234");
a.deposit(60);
a.limitTo = 50;
console.log(a.deposit(60), a.last, a.check("1234"), Account.describe(a), Account.opened);
console.log(a, a instanceof Account);
