package tsc

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/microsoft/TypeScript/tsc/internal/compiler"
	"github.com/microsoft/TypeScript/tsc/internal/tspath"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
)

// EmittedFile is one file that tsc's JavaScript emit produced.
type EmittedFile struct {
	// Path is the absolute path, with '/' separators, at which tsc would
	// write the file, as the project's compiler options (outDir and the
	// like) place it.
	Path string
	// Source is the absolute path of the TypeScript file the output was
	// emitted from, with '/' separators, or "" if tsc did not say.
	Source string
	// Text is the file's content.
	Text string
}

// EmitJS emits the program's JavaScript through tsc's own Program emit,
// exactly as tsc would for the project's compiler options, and returns the
// emitted files (JavaScript, and source maps if the options ask for them),
// ordered by path, without writing them anywhere. Declaration files are
// not emitted.
//
// The emit is forced: noEmit and noEmitOnError do not suppress it. Callers
// that need a program without errors should check Load's diagnostics first.
// The diagnostics are those the emit itself reports.
func (p *Program) EmitJS(ctx context.Context) ([]EmittedFile, []diag.Diagnostic) {
	var (
		mu    sync.Mutex // tsc may print files concurrently
		files []EmittedFile
	)
	res := p.program.Emit(ctx, compiler.EmitOptions{
		EmitOnly:  compiler.EmitOnlyJs,
		ForceEmit: true,
		WriteFile: func(fileName tspath.RootedFilePath, text string, data *compiler.WriteFileData) error {
			f := EmittedFile{Path: fileName.AsString(), Text: text}
			if data != nil && data.SourceFile != nil {
				f.Source = data.SourceFile.FileName().AsString()
			}
			mu.Lock()
			files = append(files, f)
			mu.Unlock()
			return nil
		},
	})
	if res == nil {
		err := ctx.Err()
		if err == nil {
			err = fmt.Errorf("the emit returned no result")
		}
		return nil, []diag.Diagnostic{diag.Internal.Global("Emitting JavaScript for '%s' failed: %v", p.ConfigPath(), err)}
	}
	slices.SortFunc(files, func(a, b EmittedFile) int { return strings.Compare(a.Path, b.Path) })
	ds := convertDiagnostics(compiler.SortAndDeduplicateDiagnostics(res.Diagnostics))
	if res.EmitSkipped && !diag.HasErrors(ds) {
		ds = append(ds, diag.Internal.Global("tsc skipped emitting JavaScript for '%s'.", p.ConfigPath()))
	}
	return files, ds
}
