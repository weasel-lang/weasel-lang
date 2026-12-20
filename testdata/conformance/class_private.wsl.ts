// Private names: #fields and #methods are unexported members that printing
// leaves out, as Node.js does. TypeScript's private and protected modifiers
// only restrict access at compile time: those fields are printed.

class Vault {
    #secret: string;
    #attempts = 0;
    private hint: string;
    protected owner = "vault";
    opened = false;
    constructor(secret: string, hint: string) {
        this.#secret = secret;
        this.hint = hint;
    }
    #check(guess: string): boolean {
        this.#attempts++;
        return guess === this.#secret;
    }
    #lockedOut(): boolean {
        return this.#attempts >= 3;
    }
    open(guess: string): string {
        if (this.#lockedOut()) {
            return "locked";
        }
        this.opened = this.#check(guess);
        return this.opened ? "open after " + this.#attempts : "wrong (" + this.hint + ")";
    }
    same(other: Vault): boolean {
        return this.#secret === other.#secret;
    }
}

const v = new Vault("sesame", "a seed");
console.log(v);
console.log(v.open("wheat"), v.open("sesame"));
console.log(v);
const w = new Vault("x", "a letter");
console.log(w.open("a"), w.open("b"), w.open("c"), w.open("x"));
console.log(v.same(w), v.same(new Vault("sesame", "")));
console.log([v, w]);
console.log("%o", v);
console.log("%j", w);

// A private field and a public one may share a name.
class Twin {
    x = "public";
    #x = "private";
    both(): string {
        return this.x + "/" + this.#x;
    }
    swap(): void {
        const t = this.x;
        this.x = this.#x;
        this.#x = t;
    }
}
const tw = new Twin();
tw.swap();
console.log(tw, tw.both());

// A class with only private fields prints as an empty object.
class Hidden {
    #a = 1;
    #b = [1, 2];
    sum(): number {
        return this.#a + this.#b.length;
    }
}
console.log(new Hidden(), new Hidden().sum());
