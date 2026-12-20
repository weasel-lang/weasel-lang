# weasel-ts

weasel-ts compiles a strict subset of TypeScript 7.1 to Go source, and the Go
toolchain builds that into a single native executable that does not need
Node.js or Bun. The aim is to run small and medium TypeScript backend services
with Go-like memory use, while developers keep their language, editors and
tooling. It uses the TypeScript 7.1 compiler's own parser and checker
in-process instead of reimplementing them.

**Status:** early scaffold. The package layout and build entry point exist; the
compiler does not compile anything yet. The plan and design decisions are kept
in [`.vloom/`](.vloom/) (start with [`WSL-V-0001`](.vloom/WSL-V-0001.md) and
[`WSL-I-0001`](.vloom/WSL-I-0001.md)).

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
```

`make` with no target runs all three.

The runtime's tests compare against reference tables produced by Node.js
(`rtsrc/rt/testdata/*.json`). They are checked in, so the tests do not need
Node.js. After changing the generator `rtsrc/rt/testdata/gen.mjs`, or when
moving to a new pinned Node.js, regenerate them with `make rt-tables`.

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
rtsrc/             embeds the runtime source (rt/*.go) into the compiler
rtsrc/rt/          runtime package rt imported by generated programs (standard library only)
```

## Licence

The licence for weasel-ts itself has not been chosen yet. Third-party code it
depends on keeps its own licence; see [NOTICE](NOTICE) and
[LICENSE-THIRD-PARTY](LICENSE-THIRD-PARTY).
