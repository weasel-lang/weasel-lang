// Evaluation order: the values of an object literal are evaluated in the
// order they are written, whatever the order of the type's properties; and
// reads of properties and variables keep their place among the calls
// around them.

interface Triple {
    a: number;
    b: number;
    c: number;
}

let step = 0;
function tick(name: string): number {
    step++;
    console.log("evaluate", name, "as", step);
    return step;
}

// In declaration order, and in two other orders.
const t1: Triple = { a: tick("a"), b: tick("b"), c: tick("c") };
const t2: Triple = { c: tick("c"), a: tick("a"), b: tick("b") };
const t3: Triple = { b: tick("b"), c: tick("c"), a: tick("a") };
console.log(t1.a, t1.b, t1.c);
console.log(t2.a, t2.b, t2.c);
console.log(t3.a, t3.b, t3.c);

// A variable read before a value that assigns it, and shorthand.
let n = 1;
function bump(): number {
    n += 10;
    return n;
}
const r1: Triple = { c: n, a: bump(), b: n };
console.log(r1.a, r1.b, r1.c);
let a = 5;
const r2: Triple = { b: a, c: (a = 6), a };
console.log(r2.a, r2.b, r2.c);

// A property read before a call that writes it.
const box = { v: 1 };
function grow(): number {
    box.v *= 3;
    return box.v;
}
console.log(box.v + grow(), box.v);
const r3: Triple = { a: box.v, b: grow(), c: box.v };
console.log(r3.a, r3.b, r3.c);
box.v += grow();
console.log(box.v);
box.v = box.v - grow();
console.log(box.v);

// The object is evaluated before the value assigned to its property.
let target = { v: 0 };
const first = target;
function retarget(): number {
    target = { v: -1 };
    return 42;
}
target.v = retarget();
console.log(first.v, target.v);
target.v += retarget();
console.log(first.v, target.v);

// Nested literals evaluate depth first, in written order.
const nested = { outer: tick("outer"), inner: { z: tick("z"), y: tick("y") }, last: tick("last") };
console.log(nested.outer, nested.inner.y, nested.inner.z, nested.last);

// Assignments as values inside a literal.
let k = 0;
const r4: Triple = { c: k++, b: ++k, a: (k += 10) };
console.log(r4.a, r4.b, r4.c, k);

// A string property or variable read in a template literal or a
// concatenation, before a call that changes it.
const who = { name: "a" };
let tag = "a";
function rename(): string {
    who.name = "b";
    tag = "b";
    return "c";
}
console.log(`${who.name}`, `<${tag}>`, rename());
who.name = "a";
tag = "a";
console.log(who.name + "!", tag + "?", rename());

// A shorthand property reads its variable where it is written, before a
// later value that assigns it, as the long form does.
let sh = "a";
const q1 = { sh, later: (sh = "b") };
let sh2 = 1;
function setSh2(): number {
    sh2 = 2;
    return 3;
}
const q2 = { sh2, later: setSh2() };
console.log(q1.sh, q1.later, sh, q2.sh2, q2.later, sh2);
