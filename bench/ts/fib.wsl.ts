// Recursive Fibonacci: the cost of a function call.
// sizes: small=20 large=38
const N = 38;

function fib(n: number): number {
    if (n < 2) {
        return n;
    }
    return fib(n - 1) + fib(n - 2);
}

console.log(fib(N));
