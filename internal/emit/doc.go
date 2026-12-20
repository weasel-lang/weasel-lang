// Package emit turns a Go syntax tree for package main into a native
// executable. It is the last stage of the pipeline (Load → Validate → Lower →
// Emit) and knows nothing about TypeScript beyond source positions.
//
// The steps, each available on its own:
//
//   - Generate renders a Unit to Go source: it prints the tree, writes a line
//     directive before every node that has a TypeScript position, formats the
//     result with go/format, and self-checks it: the source is parsed back,
//     every directive is verified to map its node to the intended position,
//     and the package is type-checked with go/types together with the runtime
//     package rt. A failed self-check is a compiler bug and is reported as
//     WSL9002 at the TypeScript position the faulty code came from.
//   - WriteModule writes the generated module: go.mod (module weaselgen, no
//     dependencies), main.go, and rt/, copied from the runtime source
//     embedded in the compiler (package rtsrc).
//   - Build runs go build on the module with CGO_ENABLED=0 and no network
//     access (GOPROXY=off).
//
// Emit is Generate followed by WriteModule.
//
// # Line directives
//
// Go's line directives make panics, stack traces and compile errors name the
// TypeScript file and line. A node at the start of a line (a top-level
// declaration) gets a //line comment on the line before it. Any other node
// gets the block form, /*line file.wsl.ts:L:C*/, directly before it: the
// //line form is only recognized at the start of a line, and gofmt indents
// comments inside blocks.
//
// gofmt always puts a blank between a block comment and the token after it,
// and the block form's column applies to the character right after the
// comment, which is that blank. The emitter therefore writes column C-1 for a
// node at TypeScript column C, so that Go reports the node at column C
// exactly. Column 0 is not allowed in a directive, so for a node at
// TypeScript column 1 that is not at the start of a Go line, Go's columns are
// one too high on the rest of that line. The self-check corrects that in its
// own diagnostics; it only shows in go build errors, which the self-check
// should have caught first. Stack traces show lines only, and lines are
// always exact.
//
// A directive governs everything after it up to the next directive, so a
// node without a position is reported at the position of the nearest mapped
// node before it (plus the number of Go lines in between). Lowering should
// give every statement and declaration a position.
//
// The file name in a directive is the TypeScript file's path relative to the
// generation directory, so the generated code does not depend on where the
// project is checked out. Go resolves it against the directory of main.go, so
// stack traces show the TypeScript file's absolute path.
package emit
