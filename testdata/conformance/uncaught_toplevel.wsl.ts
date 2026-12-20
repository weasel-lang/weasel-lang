// An uncaught TypeError thrown at top level, after output on both streams:
// Node.js prints its report and exits with code 1, as the native program
// does. The harness compares standard output and the exit code exactly, and
// looks for the line "TypeError: unknown command: stop" in Node.js's
// standard error.

const commands: string[] = ["start", "status", "stop"];
const known: string[] = ["start", "status"];
for (const c of commands) {
    if (!known.includes(c)) {
        console.error("failing on", c);
        throw new TypeError("unknown command: " + c);
    }
    console.log("ran", c);
}
console.log("not reached");
