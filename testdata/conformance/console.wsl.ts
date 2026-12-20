// console.log and console.error, formatted as Node.js does.
console.log();
console.log(1, -0, 0 / 0, 1 / 0, -1 / 0, 1e21, 1e-7, 123.456, 2 ** 53, 0.1 + 0.2);
console.log("str", true, false, undefined);
console.error("to stderr", 42, -0);
console.log("%s is %d years", "Ada", 36);
console.log("%i %f %j %o %O %c|%%", 4.7, "2.5", "j", "o", 7, "css");
console.log("%s", -0, "extra", 1);
console.log("%d", "not a number", "%s");
console.log("100%", "done", "%");
console.log("", "");
console.log("multi\nline", "tab\t|");
console.log("pair \uD83D\uDE00 and \u{1F600}", "e\u0301", "日本");

function opt(x: number | undefined, s: string | undefined, b: boolean | undefined): void {
    console.log(x, s, b);
    console.error("err", x, s, b);
}
opt(1, "s", true);
opt(undefined, undefined, undefined);
console.error();
let lines = 0;
for (let i = 0; i < 3; i++) {
    console.log("line", i);
    lines++;
}
console.error("lines", lines);
