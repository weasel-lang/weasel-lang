package rt_test

import (
	"fmt"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/microsoft/TypeScript/tsc/weasel/rtsrc/rt"
)

// TestTrapPosition checks that a trap raised inside package rt (here by an
// array write out of range) records the position of the innermost caller
// outside rt: in generated code, thanks to its line directives, the
// TypeScript file and line.
func TestTrapPosition(t *testing.T) {
	_, file, line, _ := runtime.Caller(0)
	defer func() {
		trap, ok := recover().(*rt.Trap)
		if !ok {
			t.Fatal("no trap")
		}
		want := fmt.Sprintf("%s:%d", filepath.Base(file), line+11)
		if filepath.Base(trap.Pos) != want {
			t.Errorf("trap position %q, want …/%s", trap.Pos, want)
		}
	}()
	rt.NewArray(1.0).Set(5, 2) // the trap: line+11
}
