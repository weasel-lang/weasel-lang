// Recursive data shapes and circular references, printed as Node.js prints
// them: <ref *n> before an object or array that is met again inside itself,
// [Circular *n] where it is met.

interface Link { value: number; next: Link | null; label?: string }

const l1: Link = { value: 1, next: null };
const l2: Link = { next: l1, value: 2 };
const l3: Link = { value: 3, next: l2, label: "three" };
console.log(l3);
console.log("%j", l3);

// A cycle of three.
l1.next = l3;
console.log(l1);
console.log(l3);
console.log([l1, l2, l3]);
console.log("%j", l1);
console.log("%o", l1);
console.log("%s", l1);
console.log("%O", l2);

// An object that refers to itself, twice.
const selfRef: Link = { value: 0, next: null };
selfRef.next = selfRef;
selfRef.label = "self";
console.log(selfRef);
console.log({ a: selfRef, b: selfRef });

// A tree whose nodes refer to their parent and hold their children in an
// array.
interface TreeNode { id: string; kids: TreeNode[]; parentNode?: TreeNode }
const treeRoot: TreeNode = { id: "root", kids: [] };
for (let i = 0; i < 3; i++) {
    const kid: TreeNode = { id: "k" + i, kids: [], parentNode: treeRoot };
    treeRoot.kids.push(kid);
    for (let j = 0; j < 2; j++) {
        kid.kids.push({ id: "g" + i + j, kids: [], parentNode: kid });
    }
}
console.log(treeRoot);
console.log(treeRoot.kids);
console.log("%o", treeRoot);
const firstKid = treeRoot.kids[0];
if (firstKid !== undefined) console.log("%j", firstKid.kids);

// Two shapes that refer to each other.
interface Person { name: string; pet: Pet | null }
interface Pet { name: string; owner: Person }
const ann: Person = { name: "Ann", pet: null };
const rex: Pet = { owner: ann, name: "Rex" };
ann.pet = rex;
console.log(ann, rex);
console.log([ann, ann], [rex]);

// An array met again inside itself, through an object.
interface Bag { items: Bag[]; tag: string }
const bag: Bag = { items: [], tag: "bag" };
bag.items.push(bag, { items: bag.items, tag: "inner" });
console.log(bag);
console.log(bag.items);

// Shared objects that are not circular print in full each time.
const shared: Link = { value: 9, next: null };
const holder = { first: shared, second: shared, list: [shared, shared] };
console.log(holder);
console.log("%j", holder);

// A long chain: nesting beyond depth 2 is [Object].
let chain: Link = { value: 0, next: null };
for (let i = 1; i < 6; i++) chain = { value: i, next: chain };
console.log(chain);
console.log("%o", chain);
console.log("%j", chain);
