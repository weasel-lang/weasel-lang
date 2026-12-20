# weasel-ts build entry point. Requires Go 1.27 or later.

GO ?= go

.PHONY: all build test lint

all: build test lint

# Compile every package and write the weasel binary to bin/weasel.
build:
	$(GO) build ./...
	$(GO) build -o bin/weasel ./cmd/weasel

test:
	$(GO) test ./...

lint:
	$(GO) vet ./...
