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

// TestThrowPosition checks that an exception records the position of the
// innermost caller of Throw outside rt, as a trap does, also when it is
// thrown inside a try statement and caught by another.
func TestThrowPosition(t *testing.T) {
	_, file, line, _ := runtime.Caller(0)
	var pos string
	func() {
		defer func() {
			thrown, ok := recover().(*rt.Thrown)
			if !ok {
				t.Fatal("no exception")
			}
			pos = thrown.Pos
		}()
		rt.Try(func() {
			rt.Throw(rt.NewError("boom")) // line+11
		}, nil, func() {})
	}()
	want := fmt.Sprintf("%s:%d", filepath.Base(file), line+11)
	if filepath.Base(pos) != want {
		t.Errorf("exception position %q, want …/%s", pos, want)
	}
}
