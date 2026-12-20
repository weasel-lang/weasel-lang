// Classes as types: in arrays, in values that may be null or undefined, as
// parameters and results, inside data shapes and holding them; identity
// with ===, instanceof, and optional chaining on objects of a class.

interface Point {
    x: number;
    y: number;
}

class Item {
    constructor(public name: string, public price: number, public at?: Point) {}
    total(n: number): number {
        return this.price * n;
    }
    get expensive(): boolean {
        return this.price > 10;
    }
}

class Cart {
    items: Item[] = [];
    owner: Item | null = null;
    add(item: Item): this {
        this.items.push(item);
        return this;
    }
    find(name: string): Item | undefined {
        return this.items.find((i) => i.name === name);
    }
    sum(): number {
        return this.items.reduce((s, i) => s + i.total(1), 0);
    }
}

const pen = new Item("pen", 2, { x: 1, y: 2 });
const book = new Item("book", 15);
const cart = new Cart().add(pen).add(book).add(new Item("cup", 7));
console.log(cart.sum(), cart.items.length, cart.items.map((i) => i.name));
console.log(cart.items.filter((i) => i.expensive), cart.items.some((i) => i.at !== undefined));
console.log(cart.find("book") === book, cart.find("pen") === pen, cart.find("book") === pen);
console.log(cart.items.indexOf(book), cart.items.includes(new Item("pen", 2)));
console.log(cart);

// Values that may be absent, optional chaining, and narrowing.
let maybe = cart.find("cup");
console.log(maybe?.name, maybe?.total(3), maybe?.expensive, maybe?.at?.x);
maybe = cart.find("hat");
console.log(maybe?.name, maybe?.total(3), maybe?.expensive, maybe?.at?.x);
function describe(i: Item | undefined | null): string {
    if (i === undefined) {
        return "undefined";
    }
    if (i === null) {
        return "null";
    }
    return i.name + (i.at ? " at " + i.at.x + "," + i.at.y : "");
}
console.log(describe(undefined), describe(null), describe(pen), describe(book));
cart.owner = pen;
console.log(cart.owner.name, cart.owner === pen);
function owner(c: Cart): string | undefined {
    return c.owner?.name;
}
console.log(owner(cart), owner(new Cart()));

// Functions that take and return objects of a class, and callbacks.
function cheapest(items: Item[]): Item | undefined {
    let best: Item | undefined;
    for (const i of items) {
        if (best === undefined || i.price < best.price) {
            best = i;
        }
    }
    return best;
}
console.log(cheapest(cart.items)?.name, cheapest([])?.name);
const sorted = [...cart.items].sort((a, b) => b.price - a.price);
console.log(sorted.map((i) => i.name + ":" + i.price));
const make = (name: string): Item => new Item(name, name.split(" ").length);
console.log(make("long name"));

// instanceof with a class: of a value that may be null or undefined, and of
// a caught exception (an error is never an object of a class).
function isItem(x: Item | null | undefined): boolean {
    return x instanceof Item;
}
console.log(isItem(pen), isItem(null), isItem(undefined));
const optional: Item | undefined = cart.find("pen");
if (optional instanceof Item) {
    console.log("found", optional.name);
}
try {
    throw new Error("boom");
} catch (e) {
    console.log(e instanceof Item, e instanceof Error);
}

// A class that refers to itself: a linked list, a cycle, a tree.
class ListNode {
    next: ListNode | null = null;
    constructor(public value: number) {}
    append(v: number): ListNode {
        const n = new ListNode(v);
        this.next = n;
        return n;
    }
}
const head = new ListNode(1);
head.append(2).append(3).append(4);
let sum = 0;
for (let n: ListNode | null = head; n !== null; n = n.next) {
    sum += n.value;
}
console.log(sum, head);
const loop = new ListNode(9);
loop.next = loop;
console.log(loop);

class Tree {
    children: Tree[] = [];
    parent: Tree | undefined;
    constructor(public label: string) {}
    add(label: string): Tree {
        const t = new Tree(label);
        t.parent = this;
        this.children.push(t);
        return t;
    }
    depth(): number {
        return this.parent === undefined ? 0 : 1 + this.parent.depth();
    }
}
const root = new Tree("root");
const leaf = root.add("a").add("b");
root.add("c");
console.log(leaf.depth(), leaf.parent?.label, root.children.map((c) => c.label));
console.log(new Tree("alone"));
