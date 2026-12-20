package tsc_test

import (
	"context"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
)

// The golden files testdata/<fixture>/tsc.golden hold the output of the stock
// TypeScript 7.1 compiler on each fixture:
//
//	cd testdata/<fixture> && tsc --pretty false -p tsconfig.json --noEmit
//
// To regenerate them, build that compiler from the pinned module (outside this
// module, so that go.mod does not gain its command-line dependencies) and run
//
//	go test ./internal/tsc -run TestGolden -update -tsc /path/to/tsc
var (
	update  = flag.Bool("update", false, "regenerate the tsc.golden files by running the compiler given by -tsc")
	tscPath = flag.String("tsc", "", "path to a stock tsc 7.1 binary, for -update")
)

// TestGolden checks that the adapter reports tsc's own diagnostics exactly as
// stock tsc does: same order, file, line, UTF-16 column, code and message,
// including the indented continuation lines of chained messages.
func TestGolden(t *testing.T) {
	if *update && *tscPath == "" {
		t.Fatal("-update needs -tsc /path/to/tsc")
	}
	for _, dir := range fixtures(t) {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			golden := filepath.Join(dir, "tsc.golden")
			if *update {
				cmd := exec.Command(*tscPath, "--pretty", "false", "-p", "tsconfig.json", "--noEmit")
				cmd.Dir = dir
				out, err := cmd.Output()
				if _, exit := err.(*exec.ExitError); err != nil && !exit {
					t.Fatalf("running tsc: %v", err)
				}
				if err := os.WriteFile(golden, out, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("reading golden file: %v", err)
			}

			p, ds := tsc.Load(context.Background(), filepath.Join(dir, "tsconfig.json"))
			if p != nil {
				defer p.Close()
			}
			var tscOnly []diag.Diagnostic
			for _, d := range ds {
				if strings.HasPrefix(d.Code, "TS") {
					tscOnly = append(tscOnly, d.RelativeTo(dir))
				}
			}
			if got := diag.FormatAll(tscOnly); got != string(want) {
				t.Errorf("diagnostics differ from tsc's\n--- got\n%s--- want (tsc.golden)\n%s", got, want)
			}
		})
	}
}

// fixtures returns the absolute paths of the fixture directories, each of
// which holds a tsconfig.json.
func fixtures(t *testing.T) []string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join("testdata", "*", "tsconfig.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) == 0 {
		t.Fatal("no fixtures found")
	}
	var dirs []string
	for _, m := range matches {
		abs, err := filepath.Abs(filepath.Dir(m))
		if err != nil {
			t.Fatal(err)
		}
		dirs = append(dirs, abs)
	}
	return dirs
}
