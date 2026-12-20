# weasel-ts build entry point. Requires Go 1.27 or later.

GO ?= go
NODE ?= node

.PHONY: all build test lint rt-tables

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
