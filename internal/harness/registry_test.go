package harness

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
)

// notInRejectCorpus lists the user-facing codes (WSL1xxx and WSL2xxx) that
// no case in testdata/reject can exercise, each with the reason and the tests
// that cover it instead. Internal codes (WSL9xxx) are exempt as a range: a
// rejection case that produced one would be a compiler bug, not a test.
var notInRejectCorpus = map[string]string{
	// The harness always hands the pipeline a prepared project directory,
	// so the path resolves. Covered by internal/tsc TestLoadEmptyPath.
	"WSL1003": "an invalid project path is an error of the command line, not of a program",
	// The harness controls the generation and output directories, and a
	// rejected program never reaches them. Covered by internal/driver
	// TestBuildOutputUnusable and internal/emit TestWriteModule.
	"WSL1004": "an unusable output or go command is an error of the environment, not of a program",
}

// TestCodeRegistry checks that every registered code has a one-line
// description, and that every user-facing code is exercised by at least one
// case in testdata/reject (as an // @expect comment), unless it is exempt
// above, with a reason.
func TestCodeRegistry(t *testing.T) {
	exps, err := readExpectations(filepath.Join("..", "..", "testdata", "reject"))
	if err != nil {
		t.Fatal(err)
	}
	exercised := map[string][]string{}
	for _, e := range exps {
		exercised[e.Code] = append(exercised[e.Code], e.File)
		if strings.HasPrefix(e.Code, "WSL") {
			if _, ok := diag.Lookup(e.Code); !ok {
				t.Errorf("%s:%d expects %s, which is not a registered code", e.File, e.DeclaredAt, e.Code)
			}
		}
	}

	codes := diag.Codes()
	if len(codes) == 0 {
		t.Fatal("no registered codes")
	}
	for _, c := range codes {
		if d := strings.TrimSpace(c.Description); d == "" || strings.Contains(d, "\n") {
			t.Errorf("%s: the description must be one line of text, got %q", c.ID, c.Description)
		}
		if strings.HasPrefix(c.ID, "WSL9") {
			continue
		}
		why, exempt := notInRejectCorpus[c.ID]
		switch {
		case exempt && len(exercised[c.ID]) > 0:
			t.Errorf("%s is exempt (%s) but exercised by %v; remove the exemption", c.ID, why, exercised[c.ID])
		case !exempt && len(exercised[c.ID]) == 0:
			t.Errorf("%s (%s) is not exercised by any case in testdata/reject; add one with // @expect %s", c.ID, c.Description, c.ID)
		}
	}
	for id := range notInRejectCorpus {
		if _, ok := diag.Lookup(id); !ok {
			t.Errorf("the exemption of %s names a code that is not registered", id)
		}
	}
}
