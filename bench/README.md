# Benchmarks

Small programs that compare weasel's native executables with the same
TypeScript on Node.js, and with hand-written Go. They are for fun and for
finding weak spots, not a claim about real services: the subset has no
objects, classes or I/O yet, so a realistic backend benchmark (JSON over HTTP)
has to wait.

```sh
make bench                                  # build weasel, run everything, write bench/results.md
make bench BENCHFLAGS='-run fib -runs 3'    # one program, fewer runs
go run ./bench/run -h                       # the runner's flags
```

`make bench` takes about a minute on an Apple M4. It needs the pinned Node.js
(26), and adds a column for Bun if `bun` is on `PATH` (`-bun off` leaves it
out). The latest results are in [results.md](results.md).

## What runs

Each program in [`ts/`](ts) runs four ways:

| Version | What it is |
|---|---|
| weasel | the program compiled by `weasel build` |
| Go | the hand-written Go version in [`go/`](go): what a Go programmer would write for the same algorithm, with every TypeScript `number` kept as a `float64` so that it prints the same bytes. It is the ceiling: the gap to it is what weasel's lowering costs |
| Node.js | the JavaScript that the pinned tsc emits for the program, on Node.js |
| Bun | the same JavaScript on Bun, if installed |

| Program | What it measures |
|---|---|
| `hello` | startup: the runtime's own floor of time and memory |
| `fib` | recursive calls |
| `sieve` | array appends, reads and writes, with the `T \| undefined` reads of `noUncheckedIndexedAccess` |
| `spectral_norm` | floating-point arithmetic through calls and arrays (from the Benchmarks Game; prints the squared norm, as the subset has no `Math` yet) |
| `mandelbrot` | tight floating-point loops, no calls or arrays |
| `strings` | building a string by `+=` and scanning it by index; one non-ASCII character keeps it off ASCII fast paths |
| `closures` | `map` and `reduce` with callbacks, a closure made per round |

A program's sizes are in a comment, `// sizes: small=20 large=38`, and the
runner sets them by rewriting the line `const N = ...` in both the TypeScript
and the Go. The small size mostly measures startup; the large one gives
Node.js's JIT time to warm up.

## How it measures

- Before timing a program, the runner runs every version once and checks that
  it prints exactly what Node.js prints, with exit code 0 and nothing on
  standard error. A version that does not is listed under "Not timed" and the
  runner exits with an error, so a benchmark is also a differential test, and
  a fast wrong answer never counts. That run also warms the file cache and,
  on macOS, the first-launch check of a newly built executable, which adds
  about 150 ms to its first run.
- Then it runs each version 10 times (`-runs`), going round the versions so
  that a change in the machine's speed affects all of them alike. Output goes
  to `/dev/null`.
- Time is the median wall-clock time from process start to exit, so it
  includes startup, and for Node.js and Bun, parsing and JIT compilation.
- Memory is the largest peak resident set size (`getrusage` `ru_maxrss`) of
  the runs.
- Build is the time of `weasel build`, with Go's build cache warm from the
  previous builds.

## What the numbers say (at a9426be, Apple M4; see results.md)

- **Startup and memory are the clear win.** A weasel executable starts in
  about 2.5 ms and 4.5 MiB, against 44 ms and 39 MiB for Node.js (18× and 9×)
  and 6.4 ms and 13 MiB for Bun. For short runs, that is the whole story.
- **Compute is about even with Node.js once its JIT is warm.** `fib` is 2.7×
  faster than Node.js and the same speed as hand-written Go; `mandelbrot` and
  `spectral_norm` are level with Node.js (0.93× and 1.0×).
- **Lowering overhead shows in array-heavy code.** `sieve` is 3.5× and
  `closures` 7× slower than hand-written Go, though still faster than Node.js.
  For `closures`, about 2× of that is the hand-written Go preallocating its
  slices, which the TypeScript cannot say; about 1.6× is `%`, lowered to
  `math.Mod` because a `number` is a `float64`; and the remaining 2.2× is the
  range-over-func iterator behind `for…of`, the variadic `Push` and the
  pointer to the array. `sieve` also uses 2.9× the memory of the Go, because
  `Push` grows the slice by appending where the Go allocates it once.
- **Strings are the weak spot.** `strings` at N=10,000 takes 1.2 s natively,
  against 45 ms on Node.js: indexing a string that is not all ASCII counts
  UTF-16 code units from its start on every `s[i]`, so the scan is quadratic.
  At N=100,000 it took two minutes. Building by `+=` copies the string each
  time too, where V8 uses ropes. Caching an index of UTF-16 offsets on the
  string, or a different representation of non-ASCII strings, would fix the
  first.
- `weasel build` takes about 0.4 s for each program, and the executables are
  about 2.5 MiB, 0.2 MiB more than the hand-written Go's.
