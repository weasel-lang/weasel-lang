// &&, || and ! on booleans, with short-circuit evaluation.
let calls = 0;
function t(label: string): boolean {
    calls++;
    console.log("t", label);
    return true;
}
function f(label: string): boolean {
    calls++;
    console.log("f", label);
    return false;
}
console.log(t("a") && f("b"), f("c") && t("d"), t("e") || f("f"), f("g") || t("h"));
console.log(!t("i"), !!f("j"), calls);

// Booleans the checker cannot narrow to a literal.
function flag(b: boolean): boolean {
    return b;
}
const yes = flag(true);
const no = flag(false);
console.log(yes && no, yes || no, !yes, !(yes && !no) || no, yes && no || yes, yes || no && yes);
console.log(true && false, true || false, !true, !false);

const both = yes && (no || !no);
if (!both) {
    console.log("unreachable");
} else {
    console.log("both");
}

// The right operand is not evaluated when the left decides.
let n = 0;
const ok = n > 0 && 10 / n > 1;
console.log(ok, n === 0 || 10 / n > 1);

// Logical operators in a loop condition.
let i = 0;
while (i < 10 && !(i === 3)) {
    i++;
}
console.log(i);
