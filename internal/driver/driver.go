// Package driver runs the compiler pipeline, Load → Validate → Lower → Emit
// → go build, for the weasel command and for tests that compile programs
// in-process (such as the conformance harness).
//
// The stages are fields of a Pipeline, so that a test can replace one, and
// so that the tasks that build the subset validator and the lowering plug
// them in at one place, Default.
package driver

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/emit"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/lower"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/subset"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
)

// DefaultGenDir is the generation directory, relative to the directory of
// the project's tsconfig.json, that Build uses when none is given. Keeping
// it with the project (rather than the current directory) means a project
// always reuses the same directory, wherever it is built from.
const DefaultGenDir = ".weasel/gen"

// Pipeline holds the stages between loading a program and emitting Go.
type Pipeline struct {
	// Validate checks a program that loaded without errors against the
	// supported subset of TypeScript, and reports every construct outside
	// it. Nil means no validation.
	Validate func(*tsc.Program) []diag.Diagnostic
	// Lower translates a valid program into a Go syntax tree with the
	// TypeScript position of each statement. It must return a unit unless
	// it reports an error. Nil stands for a lowering that is not
	// implemented.
	Lower func(*tsc.Program) (*emit.Unit, []diag.Diagnostic)
}

// Default is the compiler's pipeline: the subset validator and the
// lowering. Validation runs only on a program that loaded without errors:
// any error from tsc (or a WSL1xxx project error) stops the pipeline before
// validation, because the checker's answers about a program with errors
// cannot be relied on. Any validation error stops it before lowering.
var Default = Pipeline{
	Validate: subset.Validate,
	Lower:    lower.Lower,
}

// lowerNotImplemented stands in for a pipeline without a lowering (Lower
// nil), such as a test's.
func lowerNotImplemented(p *tsc.Program) (*emit.Unit, []diag.Diagnostic) {
	return nil, []diag.Diagnostic{diag.NotImplemented.Global(
		"This pipeline has no lowering; 'weasel check' can check the program.")}
}

// BuildOptions says what to build and where to put the results.
type BuildOptions struct {
	// Project is the path of the tsconfig.json, or of a directory that
	// holds one.
	Project string
	// GenDir is the generation directory. Empty means DefaultGenDir under
	// the project's directory.
	GenDir string
	// Output is the path of the executable. Empty means the entry file's
	// base name without its extension (plus .exe on Windows), in OutputDir,
	// as go build names its output.
	Output string
	// OutputDir is the directory for the executable when Output is empty.
	// Empty means the current directory.
	OutputDir string
}

// Result says where a successful build put its outputs.
type Result struct {
	// GenDir is the absolute path of the generation directory.
	GenDir string
	// Exe is the absolute path of the executable.
	Exe string
}

// Check loads the project and validates it. It returns every diagnostic,
// warnings included; the program is valid if none is an error. Validation
// runs only if the program loaded without errors.
func (pl Pipeline) Check(ctx context.Context, project string) []diag.Diagnostic {
	p, ds := pl.load(ctx, project)
	if p != nil {
		p.Close()
	}
	return ds
}

// load loads and validates the project. The Program is nil if there are
// errors; otherwise the caller must close it.
func (pl Pipeline) load(ctx context.Context, project string) (*tsc.Program, []diag.Diagnostic) {
	p, ds := tsc.Load(ctx, project)
	if p == nil {
		return nil, ds
	}
	if !diag.HasErrors(ds) && pl.Validate != nil {
		ds = append(ds, pl.Validate(p)...)
	}
	if diag.HasErrors(ds) {
		p.Close()
		return nil, ds
	}
	return p, ds
}

// Build compiles the project to an executable: it loads, validates and lowers
// the program, emits the Go module and runs go build. It returns where the
// outputs went, and every diagnostic; the build succeeded if none is an
// error.
func (pl Pipeline) Build(ctx context.Context, opts BuildOptions) (Result, []diag.Diagnostic) {
	p, ds := pl.load(ctx, opts.Project)
	if p == nil {
		return Result{}, ds
	}
	res, err := outputs(p, opts)
	if err != nil {
		p.Close()
		return Result{}, append(ds, diag.OutputUnusable.Global("%v", err))
	}
	unit, ds := pl.lower(p, ds)
	if unit == nil {
		return Result{}, ds
	}
	if eds := emit.Emit(unit, res.GenDir); len(eds) > 0 {
		return Result{}, append(ds, eds...)
	}
	if bds := emit.Build(ctx, res.GenDir, res.Exe); len(bds) > 0 {
		return Result{}, append(ds, bds...)
	}
	return res, ds
}

// Generate loads, validates and lowers the project as Build does, and returns
// the source of the main.go that Build would write to the generation
// directory genDir (empty means the default), formatted and self-checked. It
// writes nothing. The generation directory matters because the //line
// directives in main.go name the TypeScript files relative to it.
func (pl Pipeline) Generate(ctx context.Context, project, genDir string) ([]byte, []diag.Diagnostic) {
	p, ds := pl.load(ctx, project)
	if p == nil {
		return nil, ds
	}
	res, err := outputs(p, BuildOptions{GenDir: genDir, Output: "unused"})
	if err != nil {
		p.Close()
		return nil, append(ds, diag.OutputUnusable.Global("%v", err))
	}
	unit, ds := pl.lower(p, ds)
	if unit == nil {
		return nil, ds
	}
	src, gds := emit.Generate(unit, res.GenDir)
	if len(gds) > 0 {
		return nil, append(ds, gds...)
	}
	return src, ds
}

// lower lowers p, closes it, and returns the unit with ds and the
// lowering's diagnostics appended. The unit is nil if there are errors.
func (pl Pipeline) lower(p *tsc.Program, ds []diag.Diagnostic) (*emit.Unit, []diag.Diagnostic) {
	lower := pl.Lower
	if lower == nil {
		lower = lowerNotImplemented
	}
	unit, lds := lower(p)
	p.Close()
	ds = append(ds, lds...)
	if diag.HasErrors(ds) {
		return nil, ds
	}
	if unit == nil {
		return nil, append(ds, diag.Internal.Global("Lowering returned no Go code and no error."))
	}
	return unit, ds
}

// outputs resolves the generation directory and the executable's path.
func outputs(p *tsc.Program, opts BuildOptions) (Result, error) {
	genDir := opts.GenDir
	if genDir == "" {
		genDir = filepath.Join(filepath.FromSlash(p.Dir()), filepath.FromSlash(DefaultGenDir))
	}
	exe := opts.Output
	if exe == "" {
		files := p.UserFiles()
		if len(files) == 0 {
			// Unreachable: tsc reports a program without input files.
			return Result{}, errors.New("the program has no source file to name the executable after")
		}
		exe = filepath.Join(opts.OutputDir, ExeName(files[0].FileName().AsString()))
	}
	var res Result
	var err error
	if res.GenDir, err = filepath.Abs(genDir); err != nil {
		return Result{}, err
	}
	if res.Exe, err = filepath.Abs(exe); err != nil {
		return Result{}, err
	}
	return res, nil
}

// ExeName returns the default executable name for an entry file: its base
// name without the .wsl.ts suffix (or, for another name, without the
// extension), with .exe added on Windows.
func ExeName(entry string) string {
	base := filepath.Base(filepath.FromSlash(entry))
	name, ok := strings.CutSuffix(base, tsc.SourceSuffix)
	if !ok {
		name = strings.TrimSuffix(base, filepath.Ext(base))
	}
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return name
}

// ExitCode returns the weasel command's exit code for the diagnostics of a
// check or build: 2 if any is an internal error, 1 if any other is an error,
// and 0 otherwise.
func ExitCode(ds []diag.Diagnostic) int {
	switch {
	case diag.HasInternal(ds):
		return 2
	case diag.HasErrors(ds):
		return 1
	}
	return 0
}
