export function sum(xs: number[]) {
    let total = 0;
    for (const x of xs) {
        total += x;
    }
    return total;
}

console.log(sum([1, 2, 3]));
