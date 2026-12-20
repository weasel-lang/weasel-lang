package emit

import (
	"errors"
	"fmt"
	"go/ast"
	"go/build"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/rtsrc"
)

// maxSelfCheckErrors is how many go/types errors the self-check reports
// before it gives up, as go build stops after ten.
const maxSelfCheckErrors = 10

// typeChecker holds what every self-check shares: the file set, the standard
// library importer and the type-checked runtime package. Type-checking the
// standard library from source takes a moment, so it is done once per
// process and its result kept.
//
// The importer is not safe for concurrent use, so mu serializes the
// self-checks.
var typeChecker struct {
	once sync.Once
	err  error // why the runtime could not be type-checked

	mu   sync.Mutex
	fset *token.FileSet
	std  types.Importer
	rt   *types.Package
}

// initTypeChecker type-checks the runtime package, once.
func initTypeChecker() error {
	tc := &typeChecker
	tc.once.Do(func() {
		if build.Default.GOROOT == "" {
			// The compiler was built with -trimpath and GOROOT is not set:
			// ask the go command where the standard library is, so that the
			// source importer can find it.
			if out, err := exec.Command("go", "env", "GOROOT").Output(); err == nil {
				build.Default.GOROOT = strings.TrimSpace(string(out))
			}
		}
		tc.fset = token.NewFileSet()
		tc.std = importer.ForCompiler(tc.fset, "source", nil)

		srcs, err := rtsrc.Files()
		if err != nil {
			tc.err = fmt.Errorf("reading the embedded runtime: %v", err)
			return
		}
		var files []*ast.File
		for _, name := range slices.Sorted(maps.Keys(srcs)) {
			f, err := parser.ParseFile(tc.fset, filepath.Join("rt", name), srcs[name], parser.SkipObjectResolution)
			if err != nil {
				tc.err = fmt.Errorf("parsing the runtime: %v", err)
				return
			}
			files = append(files, f)
		}
		conf := types.Config{Importer: tc.std, GoVersion: "go" + GoVersion}
		tc.rt, err = conf.Check(RTImportPath, tc.fset, files, nil)
		if err != nil {
			tc.err = fmt.Errorf("type-checking the runtime: %v", err)
		}
	})
	return tc.err
}

// importerFunc adapts a function to types.Importer.
type importerFunc func(path string) (*types.Package, error)

func (f importerFunc) Import(path string) (*types.Package, error) { return f(path) }

// selfCheck parses the generated source r.src as the file mainPath, verifies
// that every line directive maps its node to the intended TypeScript
// position, and type-checks the package with go/types.
//
// A go/types error is reported as WSL9002 at its position; the line
// directives in the source make that the TypeScript position the faulty code
// was generated from (or a position in main.go itself, for code before the
// first directive).
func selfCheck(u *Unit, r *rendered, mainPath string) []diag.Diagnostic {
	if err := initTypeChecker(); err != nil {
		return []diag.Diagnostic{diag.Internal.Global("go/types self-check: %v", err)}
	}
	tc := &typeChecker
	tc.mu.Lock()
	defer tc.mu.Unlock()

	file, err := parser.ParseFile(tc.fset, mainPath, r.src, parser.SkipObjectResolution)
	if err != nil {
		return []diag.Diagnostic{diag.Internal.Global("go/types self-check: the generated Go code does not parse: %v", err)}
	}
	parsed, err := verifyDirectives(u, r, tc.fset, file)
	if err != nil {
		return []diag.Diagnostic{diag.Internal.Global("go/types self-check: %v", err)}
	}
	position := tsPosition(r, tc.fset, parsed)

	var ds []diag.Diagnostic
	conf := types.Config{
		GoVersion: "go" + GoVersion,
		Importer: importerFunc(func(path string) (*types.Package, error) {
			if path == RTImportPath {
				return tc.rt, nil
			}
			return tc.std.Import(path)
		}),
		Error: func(err error) {
			if len(ds) > maxSelfCheckErrors {
				return
			}
			if len(ds) == maxSelfCheckErrors {
				ds = append(ds, diag.SelfCheck.Global("too many errors"))
				return
			}
			var te types.Error
			if !errors.As(err, &te) {
				ds = append(ds, diag.SelfCheck.Global("the generated Go code does not type-check: %v", err))
				return
			}
			p := position(te.Pos)
			ds = append(ds, diag.SelfCheck.At(filepath.ToSlash(p.Filename), p.Line, max(p.Column, 1),
				"The generated Go code does not type-check: %s", te.Msg))
		},
	}
	if _, err := conf.Check(ModulePath, tc.fset, []*ast.File{file}, nil); err != nil && len(ds) == 0 {
		ds = append(ds, diag.SelfCheck.Global("the generated Go code does not type-check: %v", err))
	}
	return ds
}

// verifyDirectives checks that in the parsed source file each node governed
// by a line directive is at the position the directive was meant to give
// it. It returns the parsed file's node sequence (see nodeSeq).
func verifyDirectives(u *Unit, r *rendered, fset *token.FileSet, file *ast.File) ([]ast.Node, error) {
	orig, parsed := nodeSeq(u.File), nodeSeq(file)
	if err := sameShape(orig, parsed); err != nil {
		return nil, fmt.Errorf("the formatted Go code does not match its syntax tree: %v", err)
	}
	for _, i := range slices.Sorted(maps.Keys(r.expect)) {
		want := r.expect[i]
		got := fset.Position(parsed[i].Pos())
		if filepath.Clean(got.Filename) != filepath.Clean(want.File) || got.Line != want.Line || got.Column != want.Col {
			return nil, fmt.Errorf("a line directive did not take effect: %T is at %s:%d:%d, want %s",
				parsed[i], got.Filename, got.Line, got.Column, want)
		}
	}
	return parsed, nil
}

// tsPosition returns a function that maps a position in the parsed source to
// the position to report: the position the line directives give it, with
// the column corrected after a directive for TypeScript column 1 (see
// rendered.shifted).
func tsPosition(r *rendered, fset *token.FileSet, parsed []ast.Node) func(token.Pos) token.Position {
	shifted := map[int]int{} // Go line → offset of the node with the directive
	for _, i := range r.shifted {
		p := fset.PositionFor(parsed[i].Pos(), false)
		shifted[p.Line] = p.Offset
	}
	return func(pos token.Pos) token.Position {
		p := fset.Position(pos)
		raw := fset.PositionFor(pos, false)
		if off, ok := shifted[raw.Line]; ok && raw.Offset >= off && p.Column > 1 {
			p.Column--
		}
		return p
	}
}
