# weasel-ts: notes for Claude

weasel-ts compiles a subset of TypeScript 7.1 to Go, using Microsoft's Go
TypeScript compiler in-process (see README.md, including why the module path is
`github.com/microsoft/TypeScript/tsc/weasel`). The direction and the decisions
live in the vloom record in `.vloom/`: start with the vision WSL-V-0001 and the
decision records (WSL-A-*), which `vloom list` hides once they are Ready
(`vloom list -k adr` shows them).

## Principles that decide most questions

- Node.js behaviour by default; different only on purpose, and never silently
  (WSL-V-0001). A difference is either visible in the types (an API removed or
  renamed) or a rare edge case that is listed and tested. Prefer an exact
  implementation over a listed difference when it is cheap.
- Reject rather than guess: unsupported code is a compile-time diagnostic
  (WSL1xxx config, WSL2xxx subset, WSL9xxx internal), never a miscompilation.
- An allow-list entry (`internal/subset/allow.go`) is added only together with
  its lowering and a conformance case that covers it; a test enforces this.
- Only `internal/tsc`, `internal/subset` and `internal/lower` may import tsc's
  `internal/*` packages (`TestDependencyBoundary`).

## Tests

- `testdata/conformance/*.wsl.ts`: built natively and run on Node.js 26; stdout,
  stderr and exit code must match byte for byte. `testdata/reject`: must fail
  with the `// @expect CODE @line N` diagnostics. `testdata/golden`: generated
  Go compared with a checked-in file. See README.md "Test corpus".
- The checks every change must pass:
  `go build ./... && go vet ./... && test -z "$(gofmt -l .)" && go mod tidy -diff && go test -count=1 ./...`
  (about a minute; needs Node.js 26 on PATH).
- `make bench` runs the benchmarks (bench/README.md) and rewrites
  `bench/results.md`; run it only when a task asks for it.

## How work is done

- The vloom record is written only through the vloom tools or the `vloom`
  command, never by editing `.vloom/` files.
- Taking an initiative or vision to Ready, accepting a decision record,
  choosing between designs and changing scope belong to the project owner:
  propose, then record their decision.
- Tasks are implemented one at a time, each by a sub-agent, in order. Brief
  the sub-agent with the task's code, its initiative and decision records to
  read, file pointers and pitfalls; it moves the task to Active, records
  findings and decisions as dated Status Updates, ticks criteria as they are
  met, and neither completes the task nor commits.
- Then verify independently (run the checks, read the key diffs), add a
  Review status update, move the task to Completed, and commit the task with
  its code and record changes together. Commit messages: a short imperative
  title naming the task (`... (WSL-T-0011)`), a body saying what changed and
  why, and the attribution trailers the session asks for.
- Work on `main`. The remote is `origin`
  (github.com/weasel-lang/weasel-lang, public); push only when asked.
- Temporary files go in the session's scratchpad directory, not in the repo
  or `/tmp`.
