// Package rtsrc embeds the source of the runtime package rt so that the
// compiler can write a copy of it into every generated Go module. Generated
// modules therefore need no network access and no published runtime module.
//
// The embedding package sits above rt because go:embed cannot reach parent
// directories.
package rtsrc

import "embed"

// FS holds the Go source files of package rt, under the directory "rt".
//
// The pattern also matches rt's _test.go files. Whoever copies FS into a
// generated module must skip files ending in _test.go; the runtime task
// (WSL-T-0008) adds that filtering together with the runtime itself.
//
//go:embed rt/*.go
var FS embed.FS
