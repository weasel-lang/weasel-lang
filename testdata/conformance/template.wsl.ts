// Template literals convert their placeholders as String(x) does.
const n = 42;
const f = 0.5;
const neg = -0;
const big = 1e21;
const b = true;
const who = "Ada";
console.log(`plain`, `n=${n}`, `${n}`, `${who}`, `${b}`, `${f}${neg}${big}`, `${-1.5}`);
console.log(`a ${n + 1} b ${who + "!"} c ${n > 40} d ${!b}`);
console.log(`nested ${`inner ${n}`} done`, `multi
line`, `tab\tquote\` dollar\${x} brace }`);
console.log(`${1 / 0} ${0 / 0} ${-1 / 0} ${0.1 + 0.2} ${2 ** 0.5}`);
const empty = ``;
console.log(empty === "", `${""}` === "", `${who}${who}` === "AdaAda", `[${empty}]`, `${"é"}${"😀"}` === "é😀", `é${n}😀`);
let count = 0;
const parts = `${count++}-${count++}-${count}`;
function text(x: string): string {
    return x;
}
console.log(parts, `\uD83D\uDE00${text("\u{1F600}")}` === text("😀😀"), `e\u0301${text("\uD83D\uDE00")}\u{1F600}`);
