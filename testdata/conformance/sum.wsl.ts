// The example of WSL-A-0002.
export function sum(xs: number[]) {
    let total = 0;
    for (const x of xs) {
        total += x;
    }
    return total;
}

console.log(sum([1, 2, 3]));
console.log(sum([]));
console.log(sum([0.1, 0.2, 0.3]));
const values = [1.5, 2.5];
values.push(3);
console.log(sum(values));
