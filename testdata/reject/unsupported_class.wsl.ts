// WSL2002: class declarations are not supported yet. The class is reported
// once; the violations inside it are not reported separately.
// @expect WSL2002 @line 4
class Counter {
    count = 0;
    increment(): void { eval("this.count++"); }
}
