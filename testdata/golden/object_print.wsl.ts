// Printing objects: the structs get the methods that describe them to the
// runtime. Point's literals all write one order, so its struct stores none;
// Item's optional property is assigned later, so each Item carries its
// order; Link refers to itself.
interface Point { x: number; y: number }
interface Item { name: string; count?: number }
interface Link { value: number; next: Link | null }

const p: Point = { y: 2, x: 1 };
const item: Item = { name: "a" };
item.count = 1;
const link: Link = { value: 1, next: null };
link.next = link;
console.log(p, item, link);
