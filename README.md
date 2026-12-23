# weasel-ts

weasel-ts compiles a strict subset of TypeScript 7.1 to Go source, and the Go
toolchain builds that into a single native executable that does not need
Node.js or Bun. The aim is to run small and medium TypeScript backend services
with Go-like memory use, while developers keep their language, editors and
tooling. It uses the TypeScript 7.1 compiler's own parser and checker
in-process instead of reimplementing them.

**Status:** early. `weasel build` and `weasel run` compile single-file
programs in the language slice of the walking skeleton (numbers, strings,
booleans, arrays, `T | undefined`, functions and closures, control flow and
`console.log`; see [`WSL-I-0001`](.vloom/WSL-I-0001.md)), and the first
constructs of [`WSL-I-0004`](.vloom/WSL-I-0004.md) (`?:`, `??` and `??=`,
`do…while`, labels, the bitwise and shift operators, JavaScript's truthiness
in conditions, `&&` and `||` that return an operand, `switch`, `null` with
`T | null` and `T | null | undefined`, `console.log` of arrays, optional,
default and rest parameters, spread of arrays, the common `Array` methods,
the string methods, `for…of` over strings and string comparison that do
not depend on the encoding, and conversions between numbers and strings,
`toFixed`, `Number`'s predicates and constants, and the `Math` functions whose
results Go reproduces exactly), and exceptions from
[`WSL-I-0003`](.vloom/WSL-I-0003.md) (`throw` and `new` of `Error`,
`TypeError` and `RangeError`, and `try`/`catch`/`finally` with `instanceof`,
including `return`, `break` and `continue` out of `try` and `catch` blocks,
but not out of `finally` blocks), and the first constructs of
[`WSL-I-0005`](.vloom/WSL-I-0005.md) (data shapes: interfaces and type
aliases with only properties, recursive ones included, object type
literals, object literals, property reads and writes, optional properties,
identity with `===`, and `console.log` of objects as Node.js prints them,
with each object's own property order and circular references;
destructuring of objects and arrays in declarations, parameters, `for…of`
and assignments, with defaults, nesting and rest elements; object spread;
optional chaining; and classes, declared at the top level: fields,
constructors and parameter properties, methods and `this`, arrow-function
fields, getters and setters, static fields and methods, `#private` members,
`instanceof` and printing as Node.js prints them, and single inheritance
with `super`, overriding with virtual dispatch, abstract classes and
methods, and JavaScript's construction order, and subclasses of `Error`,
`TypeError` and `RangeError` that can be thrown, caught, narrowed with
`instanceof` and reported uncaught as Node.js reports them; and
behavioural interfaces, with methods and properties, which classes satisfy
with or without `implements` and object literals implement with methods
and arrow functions, extending one another, called, assigned, compared,
narrowed and printed through the interface as in Node.js; and unions of
data shapes and classes: discriminated unions narrowed by their
discriminant in `if` and `switch`, with exhaustiveness checks through
`never`, unions of shapes narrowed with `in`, and unions of classes
narrowed with `instanceof`, created from literals, stored, passed,
compared and printed as in Node.js; and mixed unions of primitives such as
`string | number`, with `null` and `undefined` too, narrowed by `typeof` in
`if` and `switch`, compared with `===`, converted to strings and printed as
in Node.js, and `typeof` as an expression for every value), and the
collections of [`WSL-I-0006`](.vloom/WSL-I-0006.md) (tuples of a fixed number of
elements, `readonly` and labelled ones included: literals, element reads and
writes with a literal index, `length`, destructuring, arrays of tuples,
identity and printing as in Node.js; and `Map` and `Set`, with their
readonly types: created empty or from an array, with `get`, `set`, `add`,
`has`, `delete`, `clear`, `size`, `forEach` and the ES2025 methods of sets
such as `union`, any key but a function, `null` or `undefined`, live
iteration with `for…of`, and printing as in Node.js; and `keys()`,
`values()` and `entries()` of arrays, maps and sets, which like maps, sets
and strings can be iterated, spread, copied with `new Map` and `new Set`,
and passed to `Array.from`, with a callback too, but not stored as iterator
objects; and `Array.from({ length: n }, (_, i) => …)`; and dictionaries,
`Record<string, V>` and types with only a string index signature: literals
with computed keys and spread of dictionaries, reads that give
`V | undefined`, writes, compound assignment and `??=`, `in`, `delete`,
`for…in`, and printing, with the keys in JavaScript's order; and
`Object.keys`, `Object.values` and `Object.entries` of dictionaries,
`Object.keys` of data shapes, in each object's own property order, and
`Object.fromEntries` of any of those iterables of pairs), to
native executables, and `weasel check` reports everything outside it. Every
conformance program in `testdata/conformance` gives byte-identical output
natively and on Node.js (see [Test corpus](#test-corpus)). The plan and design
decisions are kept in [`.vloom/`](.vloom/) (start with
[`WSL-V-0001`](.vloom/WSL-V-0001.md) and [`WSL-I-0001`](.vloom/WSL-I-0001.md)).

## Independence from Microsoft

weasel-ts is an independent project. It is **not affiliated with, sponsored by
or endorsed by Microsoft**. It depends on Microsoft's TypeScript compiler,
which is licensed under Apache-2.0 (see [NOTICE](NOTICE) and
[LICENSE-THIRD-PARTY](LICENSE-THIRD-PARTY)).

### Why the module path is `github.com/microsoft/TypeScript/tsc/weasel`

The TypeScript 7.1 compiler is the Go module `github.com/microsoft/TypeScript/tsc`,
and every one of its packages is under `tsc/internal/`. Go allows a package to
import `.../tsc/internal/...` only if the importer's *import path* starts with
`github.com/microsoft/TypeScript/tsc/`; in module mode the rule compares import
paths, not module boundaries. Naming our module
`github.com/microsoft/TypeScript/tsc/weasel` is what makes those imports legal,
so weasel-ts can call the real checker in-process without forking it.

The path is a technical device only: it does not mean the module is published
by or belongs to Microsoft. One consequence is that
`go install github.com/microsoft/TypeScript/tsc/weasel/...@latest` does not
work; build from a checkout instead. The decision, the spike that verified it
and the alternatives are recorded in
[`.vloom/WSL-A-0001.md`](.vloom/WSL-A-0001.md).

## Toolchain pins

| Tool | Version |
|---|---|
| Go | 1.27 or later (`go 1.27` in `go.mod`, the floor set by the tsc module) |
| TypeScript compiler | `github.com/microsoft/TypeScript/tsc v0.0.0-20261217180605-715a8bf8d11b`: tag `v7.1.2`, commit `715a8bf8d11b6ffac48be74167ea8caefa09e7a7` |
| Node.js | major version 26, for the reference runs of the differential tests (not needed to build) |

The tsc internals have no stability guarantee, so the commit is pinned exactly
and upgraded deliberately.

## Build and test

```sh
make build   # go build ./... and write the weasel binary to bin/weasel
make test    # go test ./...
make lint    # go vet ./...
make bench   # run the benchmarks and write bench/results.md (see bench/README.md)
```

`make` with no target runs all three. The tests need Node.js 26 on `PATH`
for the differential (conformance) tests, which fail without it.

The runtime's tests compare against reference tables produced by Node.js
(`rtsrc/rt/testdata/*.json`). They are checked in, so the tests do not need
Node.js. After changing the generator `rtsrc/rt/testdata/gen.mjs`, or when
moving to a new pinned Node.js, regenerate them with `make rt-tables`.

## Test corpus

Three kinds of test program live in `testdata/` and are run by
`internal/harness` (`go test ./internal/harness`, also part of `make test`).
Every case is compiled in-process through the same pipeline as `weasel build`,
on a copy in a temporary directory, so nothing is written into the
repository.

A case is either a single file `name.wsl.ts`, compiled with the harness's
standard `tsconfig.json` (`strict`, `noUncheckedIndexedAccess`,
`exactOptionalPropertyTypes`, `target` and `module` `esnext`), or a directory
`name/` with its own `tsconfig.json` and source files. Either is given a `package.json` with `"type": "module"` unless it has
one, so Node.js runs the emitted JavaScript as an ES module (`name.wsl.ts`
emits `name.wsl.js`). The subtest is named after the file or directory,
without `.wsl.ts`. Names starting with `.` or `_` are ignored, and so are
other files, such as golden files and `.d.ts` files; a plain `name.ts` is an
error of the harness, so that a file without the suffix cannot be skipped
unnoticed.

- **Conformance** (`testdata/conformance/`): the program is built natively and
  also emitted to JavaScript by the same pinned tsc, in-process, and run with
  Node.js. Standard output, standard error and the exit code must be
  byte-identical; each stream that differs is shown as a diff (`-` is Node.js,
  `+` is native). A native runtime trap (exit code 70, `weasel: runtime
  error: …`) always fails the case: a trap is a program error, not behaviour
  to match. A program that ends with an uncaught exception (native exit code
  1 and `Uncaught <name>: <message>` on standard error) must match Node.js's
  standard output and exit code exactly, and Node.js's standard error must
  contain the native report's name-and-message line (all of its lines, for a
  message with line breaks) as a line of its own. An error with properties
  of its own (the fields of an object of a subclass of `Error`) is followed
  in both reports by those properties in braces, after the stack trace or
  the native position, and those lines must be identical too. The rest of
  standard error (Node.js's source excerpt and stack trace) is not
  compared. A mismatch is
  reported as `uncaught error differs`. Each program may run for 10 s (`-case-timeout`); a hang fails the
  case. Node.js major version 26 is required: if `node` is missing or another
  version, the test fails (`-node <path>` selects another binary). The
  generated Go module must also pass `go vet`. A case runs as a script, not
  a module, unless it has an `export`, so its top-level names share the scope
  of the DOM library's globals (`name`, `length`, …): choose other names.
  To add a case, write `testdata/conformance/name.wsl.ts` that prints its
  results with `console.log`/`console.error`.
- **Rejection** (`testdata/reject/`): the program must fail to compile with
  exactly the diagnostics it declares, and no executable may be produced.
  Declare each expected diagnostic in a comment on a line of its own:

  ```ts
  // @expect WSL2001            (anywhere, or a diagnostic without location)
  // @expect TS2322 @line 3     (at line 3 of the file holding the comment)
  ```

  Any code may be expected (`WSLnnnn` or tsc's `TSnnnn`); each expectation
  matches one diagnostic, so expect a code twice for two diagnostics. The
  comments are read from every `.ts` file of the case (`.wsl.ts` or not, see
  `testdata/reject/untagged_root/`) and from its
  `tsconfig.json` (which allows comments), so a directory case declares a
  compiler-option diagnostic, with its line, in its `tsconfig.json` (see
  `testdata/reject/missing_strict/`). A malformed `@expect` comment, or a
  case with none, fails.
- **Golden** (`testdata/golden/`): `name.wsl.ts` (or `name/`) with `name.go`,
  the expected generated `main.go`. Its `//line` directives name the source
  as `../../name.wsl.ts`. To add a case, write `name.wsl.ts` and create
  `name.go` with `-update`; review the generated Go before committing it.

Running cases:

```sh
go test ./internal/harness -run 'TestConformance'            # all conformance cases
go test ./internal/harness -run 'TestConformance/sum' -v     # one case
go test ./internal/harness -run 'TestReject/missing_strict'  # one rejection case
go test ./internal/harness -run 'TestGolden' -update         # rewrite the golden files
go test ./internal/harness -run 'TestConformance' -case-timeout 30s -node /path/to/node
```

`go test ./... -run Conformance` (or `Reject`, `Golden`) works too, but the
flags above are defined only by `internal/harness`, so pass them with that
package alone.

## Known differences from Node.js

weasel-ts behaves as Node.js does, or rejects the program at compile time
([`WSL-V-0001`](.vloom/WSL-V-0001.md)). The differences that remain are
listed here, each with a test that pins weasel's output.

- **The stack trace of an uncaught exception.** A native program has no
  JavaScript stack. Where Node.js prints the source line and the stack
  frames of an uncaught error, weasel prints `Uncaught `, the same
  name-and-message line, and `    at <file>:<line>` of the `throw`. Standard
  output and the exit code (1) are the same; the conformance harness
  compares the name-and-message line and the error's properties, not the
  rest (see [Test corpus](#test-corpus)). Pinned by `TestRunUncaught` in
  `rtsrc/rt` and `TestErrors` in `internal/lower`.
- **Dictionary keys that every JavaScript object inherits.** A JavaScript
  object used as a dictionary (`Record<string, V>`) inherits twelve
  properties from `Object.prototype`, such as `toString`, `constructor` and
  `__proto__`. A constant key with one of these names is rejected (WSL2002),
  except in `in`. For a key known only when the program runs, `k in d`,
  `delete d[k]`, `for…in`, writes and object literals behave as in Node.js,
  apart from two cases. Reading one that the dictionary does not have itself
  gives `undefined`, as the type `V | undefined` says, where Node.js gives
  the inherited function or object, whatever `V` is. And assigning an object
  or `null` to the key `__proto__` of a dictionary that has no such key
  throws a `TypeError`, where JavaScript would replace the object's
  prototype; so does assigning `undefined`, which JavaScript ignores, unless
  `V` is a mixed union of primitives (other primitives are ignored, as in
  Node.js). A `Map` has none of this. Pinned by `TestDictPrototype` in
  `internal/lower` and `TestDictProto` in `rtsrc/rt`.
- **An uncaught error whose fields weasel cannot print.** For an
  uncaught object of a subclass of `Error`, Node.js lists the object's own
  fields in braces after the stack trace, and weasel does too, exactly,
  when every field of its class (and of the classes in its hierarchy) can
  be printed. When a field holds a function or an error, or an object or
  array that holds one, weasel reports the error without the property
  block, where Node.js prints it: a nested error with its own JavaScript
  stack trace, which a native program cannot produce (printing an error is
  rejected for the same reason, WSL2003), and a function as
  `[Function: name]` or `[Function (anonymous)]`, whose name depends on how
  the function value was created at run time (an arrow function in a field
  initializer is named after the field, one assigned with `this.f = …` is
  anonymous), which Go function values do not carry. The same holds for a
  field with a map whose keys and values hold arrays that leave out
  different values, `null` in the one and `undefined` in the other, such as
  a `Map<(string | null)[], (string | undefined)[]>`. Standard output and
  the exit code are the same. Pinned by `TestErrorSubclassUnprintableFields`
  in `internal/lower`; the conformance harness reports such a program as
  `uncaught error differs`.
- **A narrowed property or element that has changed.** TypeScript keeps
  what a test or an assignment says about a variable or a property across a
  call that changes it: after `if (o.v !== undefined) { f(); … }`, `o.v` is
  still a `number`, although `f` may have set it to `undefined`. weasel
  finds such reads. Operators, conditions, comparisons, `typeof`, templates
  and prints use the value that is there, and a member access, a call or
  destructuring of an absent value throws, all as in Node.js. But where the
  value goes on as the narrower type (`const n: number = o.v`, an argument,
  a result, an element or a property), a native variable cannot hold what
  Node.js would pass on. A variable used so is rejected (WSL2010: copy it to
  a `const` before the call, or test it again). A property, a tuple, array
  or dictionary element, or an accessor is checked when the program runs,
  and the program stops with a runtime error (exit code 70) if the value
  does not have the narrower type. The same check guards what weasel can do
  only through the narrower type: `+` with a value typed as a string that
  may be a number, the falsy result of `&&` and `||`, assigning or
  destructuring a property of a union's member and reading one that only
  that member has, copying an absent object into an object that needs its
  properties (`const p: P = { ...o.p }`), an argument of a library function,
  and the end of a function whose `switch` handles every case the type has.
  Pinned by `TestStaleNarrowing` in `internal/lower` and `TestHeld` in
  `rtsrc/rt`.
- **A `let` that is read before it is assigned.** After `let n: number;`, `n`
  is `undefined` until it is assigned. TypeScript reports a read before
  that, but not one in a function. weasel finds the functions that may read
  it so early and treats the value there as it treats a narrowed property
  that has changed: prints, operators, conditions and member accesses do as
  in Node.js, and the program stops with a runtime error (exit code 70)
  where `undefined` would go on as a `number` (`return n`, an argument, an
  assignment) and in the other cases listed there, such as `n && 1` or `+`
  on a `string`. Declare it as `number | undefined`, or give it an initial
  value, if that can happen. (Reading a `let`, `const` or class before its
  declaration has run throws the same `ReferenceError` as in Node.js.)
  Pinned by `TestUnsetVariable` in `internal/lower`.

## Usage

```sh
weasel check [-p project]                             # type-check and validate
weasel build [-p project] [-gen-dir dir] [-o exe]     # compile to an executable
weasel run   [-p project] [-gen-dir dir] [-- args...] # build and run
```

The project is a `tsconfig.json` or a directory that contains one (default:
the current directory). It must set `strict`, `noUncheckedIndexedAccess` and
`exactOptionalPropertyTypes`, and have a single source file.

Every weasel source file ends in `.wsl.ts` (`main.wsl.ts`), as decided in
[`WSL-A-0006`](.vloom/WSL-A-0006.md). The file's real extension is still `.ts`,
so tsc, Node.js and editors treat it as ordinary TypeScript, while the name
says that the file is in weasel's subset. A file of the project without the
suffix is rejected (`WSL1005`), and so is a declaration file of the project
(`.d.ts`, `.wsl.d.ts`), which weasel programs do not support yet; the lib files
and `@types` packages in `node_modules` are not affected.

- `build` writes a self-contained Go module (`go.mod`, `main.go` and the
  runtime package in `rt/`) to the generation directory, by default
  `.weasel/gen` next to the `tsconfig.json`. The directory is replaced on
  every build; weasel refuses to replace a non-empty directory it did not
  write. It then runs `go build` (Go 1.27 or later on `PATH`) with
  `CGO_ENABLED=0` and `GOPROXY=off`. The executable goes to `-o`, by default
  the entry file's name without `.wsl.ts`, in the current directory.
- `run` builds into a temporary directory, runs the program with the arguments
  after `--` and its standard input, output and error, and exits with its
  exit code.
- Diagnostics go to standard error in tsc's format, with file names relative to
  the current directory. `check` and `build` exit with 0 when there are no
  errors, 1 when the program has errors, and 2 on a usage error or an internal
  compiler error (`WSL9xxx`).

## Repository layout

```
cmd/weasel/        CLI: build, run, check
internal/tsc/      adapter to the TypeScript compiler (the only package that loads programs and queries the checker)
internal/diag/     diagnostics, WSLnnnn code registry, tsc-style formatter
internal/subset/   subset validator: allow-list of node kinds and deny rules
internal/typemap/  TypeScript type to Go representation
internal/names/    TypeScript to Go identifier mapping
internal/lower/    TypeScript syntax tree to go/ast
internal/emit/     writes, formats, type-checks and builds the generated Go module
internal/driver/   the pipeline (load, validate, lower, emit, go build) behind the CLI and the tests
rtsrc/             embeds the runtime source (rt/*.go) into the compiler
rtsrc/rt/          runtime package rt imported by generated programs (standard library only)
internal/harness/  differential (conformance), rejection and golden test harness
testdata/          conformance/, reject/ and golden/ test programs (see "Test corpus")
bench/             benchmark programs, their hand-written Go versions and the runner (see bench/README.md)
```

## Licence

weasel-ts is licensed under the [Apache License, Version 2.0](LICENSE).
Third-party code it depends on keeps its own licence; see [NOTICE](NOTICE) and
[LICENSE-THIRD-PARTY](LICENSE-THIRD-PARTY).
