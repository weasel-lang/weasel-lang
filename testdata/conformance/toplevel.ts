// The top-level statements are the program body and run in source order.
// Top-level variables that functions use become package-level Go variables,
// initialised in source order inside rt.Main.
console.log("start");
let counter = 0;
const step = 2;
function bump(): number {
    counter += step;
    return counter;
}
console.log(bump(), bump());
counter = 10;
console.log(bump(), counter);

export const greeting = "hello";
function greet(name: string): string {
    return greeting + ", " + name;
}
console.log(greet("world"));

// A top-level initializer that calls a function reading an earlier variable.
const base = 5;
const derived = scale(3);
function scale(k: number): number {
    return base * k;
}
console.log(derived);

// A local of a function may shadow a top-level name.
const shadow = "outer";
function useShadow(): string {
    const shadow = "inner";
    return shadow;
}
console.log(useShadow(), shadow);

// Variables only the program body uses stay local to it.
let local = 1;
local = local + 1;
console.log(local);

// Expression statements without an effect.
counter;
"no effect";
42;
console.log("end", counter);
