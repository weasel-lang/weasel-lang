// Object literals that implement a behavioural interface (WSL-T-0037):
// method shorthand and arrow-function properties, closures over the
// variables around the literal (a fresh one per loop iteration), optional
// properties left out and assigned later (which go after the others, as
// in Node.js), literals without a contextual type whose own type has a
// method, nested literals, and printing them, with their methods (and
// their properties holding functions that are never assigned) as Node.js
// prints functions.

interface Counter {
    count: number;
    step?: number;
    label?: string;
    next(): number;
    reset: () => void;
}

function makeCounter(start: number): Counter {
    let resets = 0;
    const c: Counter = {
        count: start,
        next() {
            c.count += c.step ?? 1;
            return c.count;
        },
        reset: () => {
            resets++;
            c.count = start;
            console.log("reset", resets);
        },
    };
    return c;
}

const a = makeCounter(10);
const b = makeCounter(0);
console.log(a.next(), a.next(), b.next());
a.step = 5;
console.log(a.next(), a.count, a.step, b.step);
a.reset();
a.reset();
console.log(a.count, a);
b.label = "bee";
b.step = 2;
console.log(b);
console.log("%o", b);
console.log("%s|%j", a, b);

// A property holding a function can be assigned (a method cannot); an
// interface whose property is assigned so is not printed (Node.js would
// print the new function's name, which weasel-ts does not know).
interface Hook {
    fire: (n: number) => string;
    describe(): string;
}
const hook: Hook = {
    fire: (n) => `first ${n}`,
    describe() {
        return hook.fire(1);
    },
};
console.log(hook.describe());
hook.fire = (n) => `second ${n}`;
console.log(hook.describe(), hook.fire(2));

// Closures: each iteration's literal sees its own binding.
interface Task {
    readonly id: number;
    run(times: number): string;
}
const tasks: Task[] = [];
for (let i = 0; i < 3; i++) {
    tasks.push({ id: i, run: (times) => `task ${i}`.repeat(times) });
}
let shared = "s";
const sharer: Task = {
    id: 9,
    run(times) {
        shared += times;
        return shared;
    },
};
tasks.push(sharer);
shared = "t";
console.log(tasks.map((t) => t.run(1)), sharer.run(2), shared, tasks[3] === sharer);

// A literal whose own type has a method: no interface declared.
const point = {
    x: 3,
    y: 4,
    norm2() {
        return point.x * point.x + point.y * point.y;
    },
};
point.x = 6;
console.log(point.norm2(), point);
function useNorm(p: { norm2(): number }): number {
    return p.norm2() + 1;
}
console.log(useNorm(point));

// Nested literals and literals inside data shapes and arrays.
interface Greeter {
    greet(who: string): string;
}
interface Team {
    name: string;
    lead: Greeter;
    members: Greeter[];
}
const team: Team = {
    name: "core",
    lead: { greet: (who) => `hi ${who}` },
    members: [{ greet: (who) => `yo ${who}` }, { greet(who) { return `hey ${who}`; } }],
};
console.log(team.lead.greet("x"), team.members.map((m) => m.greet("y")));
console.log(team);
console.log("%o", { deep: { deeper: { team } } });

// A method whose value is a function declaration prints with its name.
function twice(times: number): string {
    return "tw".repeat(times * 2);
}
const named: Task = { id: 7, run: twice };
console.log(named.run(1), named);

// Methods of a literal for a data shape with a function-typed property.
const shape: { f: (n: number) => number; tag: string } = {
    f(n) {
        return n + 1;
    },
    tag: "shape",
};
console.log(shape.f(1), shape.tag);
