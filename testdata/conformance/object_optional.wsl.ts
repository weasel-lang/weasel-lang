// Optional properties under exactOptionalPropertyTypes: a property that is
// missing, set later, read as T | undefined, and narrowed.

interface Shelf {
    name: string;
}

interface Item {
    name: string;
    price?: number;
    tags?: string[];
    note?: string;
    sale?: boolean;
    shelf?: Shelf;
    discount?: number | null;
}

const plain: Item = { name: "plain" };
const full: Item = { name: "full", price: 9.5, tags: ["a", "b"], note: "", sale: false, discount: null };
full.shelf = { name: "top" };

function describe(it: Item): string {
    let out = it.name;
    if (it.price !== undefined) {
        out += " costs " + it.price;
    } else {
        out += " has no price";
    }
    if (it.tags) {
        out += " tagged " + it.tags.join("+");
    }
    if (it.note !== undefined) {
        out += " note '" + it.note + "'";
    }
    if (it.sale === undefined) {
        out += " (sale unknown)";
    } else if (it.sale) {
        out += " on sale";
    }
    if (it.shelf !== undefined) {
        out += " on shelf " + it.shelf.name;
    }
    if (it.discount === null) {
        out += " no discount";
    } else if (it.discount !== undefined) {
        out += " discount " + it.discount;
    }
    return out;
}
console.log(describe(plain));
console.log(describe(full));

// Reading an optional property gives undefined while it is missing.
console.log(plain.price, plain.note, plain.sale, plain.tags, plain.discount);
console.log(plain.price === undefined, plain.shelf === undefined, plain.discount == null);
console.log(full.price, full.note, full.sale, full.discount, full.discount === null);

// Setting a missing property, then reading and updating it.
plain.price = 3;
console.log(plain.price, describe(plain));
if (plain.price !== undefined) {
    plain.price += 0.25;
    plain.price++;
}
console.log(plain.price);
plain.discount = 0.5;
plain.discount = null;
console.log(plain.discount);
plain.tags = [];
plain.tags.push("new");
console.log(describe(plain));

// ?? and truthiness on optional properties.
const fallback: Item = { name: "x" };
console.log(fallback.price ?? -1, fallback.note ?? "(none)", full.note ?? "(none)");
console.log(fallback.sale ? "yes" : "no", full.price ? "priced" : "free");
const priceOrZero = fallback.price || 0;
console.log(priceOrZero);

// An optional property in an inline type, and in a literal assigned later.
let opt: { a: number; b?: string } = { a: 1 };
console.log(opt.b === undefined);
opt = { b: "two", a: 2 };
console.log(opt.a, opt.b);

// An optional property narrowed by assignment.
const later: Item = { name: "later" };
later.note = "set";
console.log(later.note.trim(), later.note === "set");
