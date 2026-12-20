package harness

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
)

// GoldenPath returns the golden file of a case in dir: name.go, next to
// name.wsl.ts (or the directory name/).
func GoldenPath(dir string, c Case) string {
	return filepath.Join(dir, c.Name+".go")
}

// RunGolden runs a golden case in workDir, a fresh directory: it generates
// the main.go that `weasel build` would write for the program (through the
// pipeline, with the default generation directory, so that the //line
// directives read ../../name.wsl.ts) and compares it with the golden file.
// With update, it writes the golden file instead, if it differs or is
// missing.
func (cfg Config) RunGolden(ctx context.Context, c Case, workDir, golden string, update bool) (*Result, error) {
	project, err := c.Prepare(workDir)
	if err != nil {
		return nil, err
	}
	res := &Result{Case: c.Name}
	var (
		src []byte
		ds  []diag.Diagnostic
	)
	if err := withBuildSlot(ctx, func() { src, ds = cfg.Pipeline.Generate(ctx, project, "") }); err != nil {
		return nil, err
	}
	res.Diagnostics = formatDiagnostics(ds, project)
	if diag.HasErrors(ds) {
		res.add(BuildFailed, "generating Go reports errors (listed below)")
		return res, nil
	}
	res.Generated = src

	want, err := os.ReadFile(golden)
	missing := errors.Is(err, fs.ErrNotExist)
	if err != nil && !missing {
		return nil, err
	}
	switch {
	case update:
		if missing || !bytes.Equal(want, src) {
			if err := os.WriteFile(golden, src, 0o644); err != nil {
				return nil, err
			}
		}
	case missing:
		res.add(GoldenMissing, "%s does not exist; run the test with -update to create it", golden)
	case !bytes.Equal(want, src):
		res.add(GoldenDiffers, "%s (run the test with -update to accept the change):\n%s",
			golden, limitLines(Diff("golden", string(want), "generated", string(src)), maxReportLines))
	}
	return res, nil
}
