// tsc rejects new of an abstract class (WSL-T-0035); weasel-ts reports
// tsc's errors as they are.

abstract class NoInstances {
    abstract f(): number;
}
// @expect TS2511 @line 8
console.log(new NoInstances());
