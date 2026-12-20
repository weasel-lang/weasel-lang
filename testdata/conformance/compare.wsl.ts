// Relational operators on numbers, with JavaScript's NaN and -0 semantics.
let one = 1;
let two = 2;
const nan = 0 / 0;
console.log(one < two, two < one, one <= one, two >= 3, 3 > two, -1 < 0, one > one, one >= one);
console.log(nan < 1, nan > 1, nan <= nan, nan >= 0, 1 < nan, 1 / 0 > 1e308, -1 / 0 < -1e308);
console.log(-0 < 0, -0 <= 0, 0 >= -0, -0 > 0);
console.log(0.1 + 0.2 > 0.3, 0.1 + 0.2 < 0.30000000000000004, 0.1 + 0.2 <= 0.30000000000000004);
console.log(1 < 2, 2 <= 1, 3 > 2.5, 9007199254740993 > 9007199254740992);

let i = 3;
console.log(i < 3, i <= 3, i > 2.5, i >= 3.5);

// A comparison inside another, and comparisons combined with arithmetic.
console.log(one < two === two < 3, one < two !== 3 < two, one + 1 < two * 2, -one > -two);

// Comparisons drive loops and conditions.
let steps = 0;
for (let x = 0.0; x < 1; x += 0.1) {
    steps++;
}
console.log(steps);
