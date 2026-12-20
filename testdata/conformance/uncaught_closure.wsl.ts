// An uncaught RangeError thrown in a closure that an array method calls,
// with a message over two lines (Node.js prints it as it is).

function limiter(max: number): (n: number) => number {
    let seen = 0;
    return (n: number) => {
        seen += n;
        if (seen > max) {
            throw new RangeError(`limit ${max} exceeded\n  after ${seen}`);
        }
        return max - seen;
    };
}
const take = limiter(10);
const left = [3, 4, 2].map((n) => take(n));
console.log("left:", left);
[1, 5, 7].forEach((n) => {
    console.log("taking", n);
    take(n);
});
console.log("not reached");
