// Package rtsrc embeds the source of the runtime package rt so that the
// compiler can write a copy of it into every generated Go module. Generated
// modules therefore need no network access and no published runtime module.
//
// The embedding package sits above rt because go:embed cannot reach parent
// directories.
package rtsrc

import (
	"embed"
	"io/fs"
	"strings"
)

// FS holds the Go source files of package rt, under the directory "rt".
//
// The pattern also matches rt's _test.go files, which go:embed cannot
// exclude; use Files, which leaves them out, to get the files to copy into a
// generated module. The testdata directory is not embedded.
//
//go:embed rt/*.go
var FS embed.FS

// Files returns the source files of package rt that belong in a generated
// module, keyed by file name (such as "array.go"): every embedded .go file
// except tests. The files go into the module's directory for the package
// whose import path ends in /rt.
func Files() (map[string][]byte, error) {
	entries, err := fs.ReadDir(FS, "rt")
	if err != nil {
		return nil, err
	}
	files := make(map[string][]byte, len(entries))
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		data, err := fs.ReadFile(FS, "rt/"+name)
		if err != nil {
			return nil, err
		}
		files[name] = data
	}
	return files, nil
}
