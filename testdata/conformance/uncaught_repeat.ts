// A RangeError that the library throws: String.prototype.repeat with a
// negative count, uncaught, after output. weasel-ts's runtime throws it
// with V8's message.

const ab = "ab";
console.log(ab.repeat(3), ab.repeat(0.9) === "");
let count = 2;
while (count >= -1) {
    console.log(count, ab.repeat(count));
    count--;
}
