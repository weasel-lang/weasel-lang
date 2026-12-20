package tsc_test

import (
	"slices"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/bundled"
	"github.com/microsoft/TypeScript/tsc/internal/vfs/osvfs"
)

// TestNestedModuleImport proves that this module, whose path is nested under
// github.com/microsoft/TypeScript/tsc, may import that module's internal
// packages (see .vloom/WSL-A-0001.md), and that the lib files bundled with
// the compiler are reachable through them.
func TestNestedModuleImport(t *testing.T) {
	fs := bundled.WrapFS(osvfs.FS())
	files := fs.GetAccessibleEntries(bundled.LibPath()).Files
	if len(files) != len(bundled.LibNames) {
		t.Fatalf("bundled lib directory lists %d files, want %d", len(files), len(bundled.LibNames))
	}
	for _, want := range []string{"lib.d.ts", "lib.es5.d.ts"} {
		if !slices.Contains(files, want) {
			t.Errorf("bundled lib directory does not contain %s", want)
		}
	}
}
