# weasel-ts build entry point. Requires Go 1.27 or later.

GO ?= go
NODE ?= node

.PHONY: all build test lint rt-tables bench

all: build test lint

# Compile every package and write the weasel binary to bin/weasel.
build:
	$(GO) build ./...
	$(GO) build -o bin/weasel ./cmd/weasel

test:
	$(GO) test ./...

lint:
	$(GO) vet ./...

# Regenerate the Node.js reference tables (rtsrc/rt/testdata/*.json) that the
# runtime's tests compare against. Needs the pinned Node.js; the tests don't.
rt-tables:
	$(NODE) rtsrc/rt/testdata/gen.mjs

# Run the benchmarks (bench/README.md) and write bench/results.md. Needs the
# pinned Node.js, and uses Bun if it is installed. Pass runner flags in
# BENCHFLAGS, for example BENCHFLAGS='-run fib -runs 3'.
BENCHFLAGS ?=
bench: build
	$(GO) run ./bench/run -o bench/results.md $(BENCHFLAGS)
