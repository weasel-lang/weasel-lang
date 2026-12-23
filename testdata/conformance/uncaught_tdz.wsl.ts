// The program of WSL-T-0027: an uncaught ReferenceError ends it with exit code 1.

function show(): void { console.log(x); }
show();
let x = 1;
