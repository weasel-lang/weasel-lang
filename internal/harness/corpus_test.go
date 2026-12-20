package harness_test

// The test corpus: testdata/conformance, testdata/reject and testdata/golden
// at the repository root, run with the real compiler (driver.Default). Each
// case is a parallel subtest named after its file or directory:
//
//	go test ./internal/harness -run 'TestConformance/sum'
//	go test ./internal/harness -run 'TestGolden' -update

import (
	"flag"
	"path/filepath"
	"testing"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/driver"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/harness"
)

var (
	update      = flag.Bool("update", false, "rewrite the golden files in testdata/golden from the generated Go")
	caseTimeout = flag.Duration("case-timeout", harness.DefaultTimeout, "how long each program of a conformance case may run, natively and on Node.js")
	nodeFlag    = flag.String("node", "node", "the Node.js command for the reference runs (major version 26)")
)

// corpus is the repository's testdata directory.
var corpus = filepath.Join("..", "..", "testdata")

// corpusCases returns the cases of one kind, and logs how many there are, so
// that a run over none is visible rather than a silent pass.
func corpusCases(t *testing.T, kind string) []harness.Case {
	t.Helper()
	cases, err := harness.Cases(filepath.Join(corpus, kind))
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Logf("testdata/%s has no cases: nothing was checked", kind)
	} else {
		t.Logf("testdata/%s: %d case(s)", kind, len(cases))
	}
	return cases
}

// TestConformance runs every conformance case natively and on Node.js and
// requires the same stdout, stderr and exit code, and a generated Go module
// that go vet accepts. (The emitter itself checks that the generated Go is
// gofmt-clean and passes the go/types self-check.)
func TestConformance(t *testing.T) {
	version, err := harness.CheckNode(t.Context(), *nodeFlag)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("reference: Node.js %s; timeout per program %v", version, *caseTimeout)
	cfg := harness.Config{Pipeline: driver.Default, Node: *nodeFlag, Timeout: *caseTimeout, Vet: true}
	for _, c := range corpusCases(t, "conformance") {
		t.Run(c.Name, func(t *testing.T) {
			t.Parallel()
			res, err := cfg.RunConformance(t.Context(), c, t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			if !res.Passed() {
				t.Error(res)
			}
		})
	}
}

// TestReject runs every rejection case and requires exactly the declared
// diagnostics, and no executable.
func TestReject(t *testing.T) {
	cfg := harness.Config{Pipeline: driver.Default}
	for _, c := range corpusCases(t, "reject") {
		t.Run(c.Name, func(t *testing.T) {
			t.Parallel()
			res, err := cfg.RunReject(t.Context(), c, t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			if !res.Passed() {
				t.Error(res)
			}
		})
	}
}

// TestGolden compares the generated Go of every golden case with its golden
// file; with -update, it rewrites the golden files.
func TestGolden(t *testing.T) {
	cfg := harness.Config{Pipeline: driver.Default}
	dir := filepath.Join(corpus, "golden")
	for _, c := range corpusCases(t, "golden") {
		t.Run(c.Name, func(t *testing.T) {
			t.Parallel()
			res, err := cfg.RunGolden(t.Context(), c, t.TempDir(), harness.GoldenPath(dir, c), *update)
			if err != nil {
				t.Fatal(err)
			}
			if !res.Passed() {
				t.Error(res)
			} else if *update {
				t.Logf("updated %s", harness.GoldenPath(dir, c))
			}
		})
	}
}
