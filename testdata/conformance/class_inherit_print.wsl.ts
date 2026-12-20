// Printing objects of a hierarchy (WSL-T-0035): an object prints as its
// own class, with its base classes' fields first, in definition order, a
// redeclared field keeping its base's position and each level's #private
// fields hidden; a value typed as the base prints the object's own class,
// also inside arrays and as a circular reference; %o lists the accessors
// of the object's class and of the two classes above it, as Node.js does;
// member names that generated Go code uses for itself.

class Node0 {
    #id = 0;
    parent: Node0 | null = null;
    children: Node0[] = [];
    x = 1;
    y = 2;
    get size(): number { return this.children.length; }
    add(c: Node0): void { c.parent = this; this.children.push(c); }
}
class Branch extends Node0 {
    #id = "b";
    override x = 3;
    label: string;
    constructor(label: string) { super(); this.label = label; }
    get kind(): string { return "branch"; }
    set kind(v: string) { this.label = v; }
}
class Leaf2 extends Branch {
    override y = 9;
    get deep(): number { return 1; }
}
class Leaf3 extends Leaf2 {
    get deeper(): number { return 2; }
}
const root = new Branch("root");
const l = new Leaf2("leaf");
root.add(l);
root.add(new Node0());
console.log(root);
console.log("%o", new Leaf3("l3"));
console.log("%O", l);
console.log(l.parent === root, root.parent);
const all: (Node0 | undefined)[] = [root, undefined, l];
console.log(all);
console.log("%j", 1, "%s", l.label);
function pickB(i: number): Branch | null | undefined { return i === 0 ? null : i === 1 ? undefined : l; }
function pickN(i: number): Node0 | null | undefined { return i === 0 ? null : i === 1 ? undefined : l; }
let nn = pickB(0);
let bb = pickN(1);
console.log(nn === bb, nn === pickB(0));
nn = pickB(2);
bb = pickN(2);
console.log(nn === bb, bb instanceof Leaf2, nn instanceof Leaf3);
class Self {
    JSSelf = 1;
    self = 2;
    JSObject = 3;
    Node0 = "n";
}
class Self2 extends Self {
    asSelf2 = 4;
    initSelf = 5;
    ISelf = 6;
    Self = 7;
}
console.log(new Self2());
function asSelf2(): number { return 42; }
console.log(asSelf2());
function noLeaf(): Leaf2 | undefined {
    return undefined;
}
console.log(noLeaf(), [noLeaf(), l], { leaf: noLeaf() });
