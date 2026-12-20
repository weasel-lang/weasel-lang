// Interfaces that extend interfaces (WSL-T-0037): a behavioural interface
// extending another, and one extending a data shape (its properties become
// accessors); a data shape extending a data shape, which stays a struct; a
// type alias of an object type with a method; values of an extending
// interface used where the extended one is expected, keeping their identity.

interface Point {
    x: number;
    y: number;
}

interface Point3 extends Point {
    z: number;
}

interface Named {
    readonly name: string;
    label(): string;
}

interface Greeter extends Named {
    greet(who: string): string;
}

interface Loud extends Greeter, Point {
    volume: number;
    shout(): string;
}

type Labelled = { label(): string; readonly name: string };

// A data shape extending a data shape is a struct of all the properties.
const p3: Point3 = { z: 3, x: 1, y: 2 };
const flat: Point = { x: 5, y: 6 };
console.log(p3, p3.x + p3.y + p3.z, flat);

class Person implements Greeter {
    constructor(readonly name: string) {}
    label(): string {
        return `[${this.name}]`;
    }
    greet(who: string): string {
        return `hello ${who}, I am ${this.name}`;
    }
}

class Speaker implements Loud {
    x = 0;
    y = 0;
    volume = 1;
    constructor(readonly name: string) {}
    label(): string {
        return `<${this.name}>`;
    }
    greet(who: string): string {
        return `${who}!`.repeat(this.volume);
    }
    shout(): string {
        return this.greet(this.name + "!");
    }
}

function intro(n: Named): string {
    return n.label() + " " + n.name;
}
function greetAll(gs: Greeter[], who: string): string[] {
    return gs.map((g) => g.greet(who));
}
function labelOf(l: Labelled): string {
    return l.label();
}

const ann = new Person("ann");
const amp = new Speaker("amp");
const loud: Loud = amp;
loud.volume = 2;
loud.x += 3;
loud.y -= 1;
console.log(intro(ann), intro(loud), intro(amp));
console.log(greetAll([ann, loud, amp], "bo"), loud.shout());
console.log(labelOf(ann), labelOf(loud), amp.x, amp.y, amp.volume);

// The same object through the extending and the extended interface.
const asGreeter: Greeter = loud;
const asNamed: Named = asGreeter;
const asLabelled: Labelled = asNamed;
console.log(asNamed === loud, asGreeter === asNamed, asLabelled === amp, asNamed === ann);
const named: Named[] = [ann, loud, asGreeter];
console.log(named.indexOf(amp), named.indexOf(ann), named.map((n) => n.name));
if (asNamed instanceof Speaker) {
    console.log("speaker", asNamed.volume, asNamed.shout());
}
console.log(asNamed, asGreeter);

// An object literal of the extending interface.
const lit: Loud = {
    name: "lit",
    x: 1,
    y: 2,
    volume: 3,
    label: () => "(lit)",
    greet(who) {
        return `hey ${who}`;
    },
    shout() {
        return "LIT";
    },
};
const litNamed: Named = lit;
console.log(intro(lit), litNamed === lit, greetAll([lit, ann], "cy"), lit.shout());
console.log(lit);
