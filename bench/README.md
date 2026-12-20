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

Each program in [`ts/`](ts), a weasel source file `name.wsl.ts`, runs four ways:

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
| `strings` | building the same string by `+=`, by template literals and in chunks, and comparing the results; one non-ASCII character keeps it off any ASCII fast path |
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

## What the numbers say (at the WSL-T-0013 commit, Apple M4; see results.md)

- **Startup and memory are the clear win.** A weasel executable starts in
  about 3.5 ms and 4.5 MiB, against 46 ms and 39 MiB for Node.js (13× and 9×)
  and 7.5 ms and 13 MiB for Bun. For short runs, that is the whole story.
  (Startup measured 2.5 ms at a9426be; the hand-written Go rose by the same
  0.9 ms, to 3.2 ms, so the change is the machine's, not weasel's.)
- **Compute is about even with Node.js once its JIT is warm.** `fib` is 2.6×
  faster than Node.js and the same speed as hand-written Go; `mandelbrot` and
  `spectral_norm` are level with Node.js (0.93× and 1.0×).
- **Lowering overhead shows in array-heavy code.** `sieve` is 3.4× and
  `closures` 7× slower than hand-written Go, though still faster than Node.js.
  For `closures`, about 2× of that is the hand-written Go preallocating its
  slices, which the TypeScript cannot say; about 1.6× is `%`, lowered to
  `math.Mod` because a `number` is a `float64`; and the remaining 2.2× is the
  range-over-func iterator behind `for…of`, the variadic `Push` and the
  pointer to the array. `sieve` also uses 3.1× the memory of the Go, because
  `Push` grows the slice by appending where the Go allocates it once.
- **String concatenation is quadratic where V8's is not.** Strings are plain
  UTF-8 Go strings ([WSL-A-0004](../.vloom/WSL-A-0004.md)), and `+=` lowers to
  Go's `+=`, which copies the whole string each time; V8 and Bun build ropes.
  `strings` takes 389 ms at N=50,000 against 53 ms on Node.js (0.14×) and
  5.9 ms for the hand-written Go, which uses a `strings.Builder`, and its
  garbage peaks at 81 MiB against Node.js's 58 MiB. At N=10,000 it is 2.0×
  faster than Node.js (23 ms against 47 ms, most of which is Node.js's
  startup). With the WTF-8 runtime, which joined surrogate halves in
  `rt.StrConcat`, the same program took about 49 ms at N=10,000. (The
  1228 ms at a9426be were an earlier version of `strings` that scanned the
  string by index, which WSL-A-0004 removed with string `length` and
  indexing.)
- `weasel build` takes about 0.45 s for each program, and the executables are
  about 2.5 MiB, 0.2 MiB more than the hand-written Go's.
