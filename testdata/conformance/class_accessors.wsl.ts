// Getters and setters: property syntax calls them, and assignments,
// compound assignments, ++ and -- call the getter and the setter in
// JavaScript's order, with the object evaluated once. A getter without a
// setter is read only (tsc rejects assigning it).

class Temperature {
    #celsius = 0;
    readings: string[] = [];
    get celsius(): number {
        this.readings.push("get c");
        return this.#celsius;
    }
    set celsius(v: number) {
        this.readings.push("set c " + v);
        this.#celsius = v;
    }
    get fahrenheit(): number {
        return this.celsius * 9 / 5 + 32;
    }
    set fahrenheit(f: number) {
        this.celsius = (f - 32) * 5 / 9;
    }
    get label(): string {
        return this.#celsius + "°C";
    }
}

const t = new Temperature();
t.celsius = 100;
console.log(t.fahrenheit, t.label);
t.fahrenheit = 32;
console.log(t.celsius, t.label);
console.log(t.readings);
console.log(t);

// The order of evaluation: the object, then the getter (for a compound
// assignment), then the right-hand side, then the setter.
function pick(o: Temperature, tag: string): Temperature {
    console.log("object " + tag);
    return o;
}
function value(v: number, tag: string): number {
    console.log("value " + tag);
    return v;
}

const w = new Temperature();
pick(w, "a").celsius = value(10, "a");
pick(w, "b").celsius += value(5, "b");
pick(w, "c").celsius -= value(1, "c");
pick(w, "d").celsius *= value(2, "d");
pick(w, "e").celsius++;
--pick(w, "f").celsius;
console.log(w.readings.join(" | "));
w.readings = [];

// Assignments and increments used as values.
const a = (pick(w, "g").celsius = value(7, "g"));
const b = pick(w, "h").celsius++;
const c = ++pick(w, "i").celsius;
const d = (pick(w, "j").celsius += value(3, "j"));
console.log(a, b, c, d, w.celsius);
console.log(w.readings.join(" | "));

// A setter whose argument reads the getter, and a getter that changes the
// object.
class Ticker {
    #n = 0;
    get next(): number {
        this.#n++;
        return this.#n;
    }
    get current(): number {
        return this.#n;
    }
    set current(v: number) {
        this.#n = v;
    }
}
const k = new Ticker();
console.log(k.next, k.next, k.current, k.next + k.next, k.current);
k.current = k.next * 10;
console.log(k.current);
k.current += k.next;
console.log(k.current);

// String accessors, and accessors on objects in arrays and behind '?.'.
class Name {
    constructor(private first: string, private last: string) {}
    get full(): string {
        return this.first + " " + this.last;
    }
    set full(v: string) {
        const [first = "", last = ""] = v.split(" ");
        this.first = first;
        this.last = last;
    }
}
const names = [new Name("ada", "lovelace"), new Name("alan", "turing")];
const first = names[0];
if (first !== undefined) {
    first.full += "-byron";
}
console.log(names.map((n) => n.full), names[0]);
let maybe: Name | undefined;
console.log(maybe?.full);
maybe = names[1];
console.log(maybe?.full);
for (const n of names) {
    n.full = n.full.replaceAll("a", "A");
}
console.log(names);
