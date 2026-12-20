// WSL2002: the logical assignments '&&=' and '||=' are not supported yet;
// the bitwise and nullish ones are.
// @expect WSL2002 @line 9
// @expect WSL2002 @line 10
let flags = 6;
flags |= 8;
let ok = true;
let label: string | undefined;
ok &&= flags > 0;
ok ||= false;
label ??= "x";
console.log(ok, flags, label);
