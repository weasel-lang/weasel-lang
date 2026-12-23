// An uncaught TypeError from a variable that a call has cleared since it was
// tested (WSL-T-0026), after the operators that go on with undefined.
let k: number | undefined = 1;
function clearK(): void { k = undefined; }
k = 1;
clearK();
console.log(k + 1);

interface Point { n: number }
let cur: Point | undefined = { n: 1 };
function clear(): void { cur = undefined; }
if (cur !== undefined) {
    console.log(cur.n);
    clear();
    console.log(cur.n);
}
console.log("not reached");
