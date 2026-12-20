// Package harness is the test oracle of weasel-ts: it compiles test programs
// in-process through the driver, the same path as `weasel build`, and judges
// the result. It has three kinds of case:
//
//   - Conformance (RunConformance): the program is compiled natively and
//     also emitted to JavaScript by the same pinned tsc, in-process; both are
//     run, the JavaScript with Node.js (major version NodeMajor), and their
//     standard output, standard error and exit code must agree byte for
//     byte. A native runtime trap is a failure of its own (WSL-A-0003): a
//     trap is a program error, never a behaviour to match. A native program
//     that ends with an uncaught exception (exit code 1 and rt.Main's
//     "Uncaught <name>: <message>" report) is compared as WSL-I-0003
//     designs: standard output and the exit code exactly, and Node.js's
//     standard error must hold the report's name and message as lines of
//     their own (several for a message with line breaks); the rest of
//     standard error is not compared. A mismatch, or an uncaught exception
//     on Node.js alone, is an UncaughtDiffers problem.
//   - Rejection (RunReject): the program must fail to compile with exactly
//     the diagnostics it declares in "// @expect CODE [@line N]" comments
//     (see ParseExpectations), and no executable may be produced.
//   - Golden (RunGolden): the generated main.go must equal a checked-in
//     snapshot.
//
// A case is a single file, name.wsl.ts, compiled with StandardTSConfig, or a
// directory, name/, holding its own tsconfig.json and files. Each case runs
// on a copy in a work directory of its own, so nothing is written next to the
// test data. The corpus lives in testdata/conformance, testdata/reject and
// testdata/golden at the repository root; the tests of this package run it.
//
// The Run functions return a Result that lists every problem found, so that
// the harness's own tests can check that each kind of failure is caught.
// They return an error only when the case cannot be run at all.
package harness
