// An uncaught Error thrown three calls deep, from a function with a result
// whose end only throws, after output.

function parseDigit(s: string): number {
    switch (s) {
        case "0":
            return 0;
        case "1":
            return 1;
        case "2":
            return 2;
        default:
            throw new Error(`not a digit: '${s}'`);
    }
}
function parseNumber(s: string): number {
    let n = 0;
    for (const ch of s) {
        n = n * 3 + parseDigit(ch);
    }
    return n;
}
function total(inputs: string[]): number {
    let sum = 0;
    for (const s of inputs) {
        const n = parseNumber(s);
        console.log(s, "=", n);
        sum += n;
    }
    return sum;
}
console.log(total(["12", "201"]));
console.log(total(["2", "10", "1x2", "11"]));
console.log("not reached");
