package tsc_test

import (
	"bytes"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// The tsc dependency boundary of WSL-I-0001: which weasel-ts packages may
// import which packages of the TypeScript compiler.
const (
	weaselModule = "github.com/microsoft/TypeScript/tsc/weasel"
	tscInternal  = "github.com/microsoft/TypeScript/tsc/internal/"
	adapterPkg   = weaselModule + "/internal/tsc"
)

// syntaxPackages are the tsc packages that the packages walking the syntax
// tree may import too.
var syntaxPackages = []string{tscInternal + "ast", tscInternal + "scanner"}

// syntaxImporters are the packages allowed to import syntaxPackages.
var syntaxImporters = []string{adapterPkg, weaselModule + "/internal/subset", weaselModule + "/internal/lower"}

// boundaryViolations returns a description of every import in imports (a map
// from a weasel-ts package to the packages it imports directly, test files
// included) that breaks the boundary:
//   - only internal/tsc may import tsc's internal packages other than ast and
//     scanner;
//   - only internal/tsc, internal/subset and internal/lower may import ast and
//     scanner.
func boundaryViolations(imports map[string][]string) []string {
	var violations []string
	for pkg, imps := range imports {
		for _, imp := range imps {
			if !strings.HasPrefix(imp, tscInternal) {
				continue
			}
			switch {
			case slices.Contains(syntaxPackages, imp):
				if !slices.Contains(syntaxImporters, pkg) {
					violations = append(violations, fmt.Sprintf("%s imports %s; only %s may", pkg, imp, strings.Join(syntaxImporters, ", ")))
				}
			case pkg != adapterPkg:
				violations = append(violations, fmt.Sprintf("%s imports %s; only %s may", pkg, imp, adapterPkg))
			}
		}
	}
	slices.Sort(violations)
	return violations
}

// TestDependencyBoundary enforces the boundary on the module's packages, as
// `go list` reports their direct imports.
func TestDependencyBoundary(t *testing.T) {
	cmd := exec.Command("go", "list", "-f",
		`{{.ImportPath}}{{range .Imports}} {{.}}{{end}}{{range .TestImports}} {{.}}{{end}}{{range .XTestImports}} {{.}}{{end}}`,
		weaselModule+"/...")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, stderr.String())
	}
	imports := map[string][]string{}
	for line := range strings.Lines(string(out)) {
		fields := strings.Fields(line)
		if len(fields) > 0 {
			imports[fields[0]] = fields[1:]
		}
	}
	if _, ok := imports[adapterPkg]; !ok {
		t.Fatalf("go list did not list %s:\n%s", adapterPkg, out)
	}
	if !slices.Contains(imports[adapterPkg], tscInternal+"checker") {
		t.Fatalf("%s does not import the checker; is go list reporting imports?", adapterPkg)
	}
	for _, v := range boundaryViolations(imports) {
		t.Error(v)
	}
}

// TestBoundaryViolations checks that boundaryViolations catches both kinds of
// violation and accepts what the boundary allows.
func TestBoundaryViolations(t *testing.T) {
	const (
		checker = tscInternal + "checker"
		ast     = tscInternal + "ast"
		scanner = tscInternal + "scanner"
		subset  = weaselModule + "/internal/subset"
		lower   = weaselModule + "/internal/lower"
		typemap = weaselModule + "/internal/typemap"
		cli     = weaselModule + "/cmd/weasel"
	)
	tests := []struct {
		name    string
		imports map[string][]string
		want    int
	}{
		{"allowed", map[string][]string{
			adapterPkg: {checker, ast, scanner, "fmt"},
			subset:     {ast, scanner, adapterPkg},
			lower:      {ast, adapterPkg},
			typemap:    {adapterPkg, "go/ast"},
		}, 0},
		{"checker outside the adapter", map[string][]string{typemap: {checker}}, 1},
		{"checker in subset", map[string][]string{subset: {checker}}, 1},
		{"ast outside the syntax packages", map[string][]string{typemap: {ast}}, 1},
		{"scanner in the CLI", map[string][]string{cli: {scanner}}, 1},
		{"both", map[string][]string{cli: {ast, tscInternal + "compiler"}}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := boundaryViolations(tt.imports); len(got) != tt.want {
				t.Errorf("got %d violations, want %d: %v", len(got), tt.want, got)
			}
		})
	}
}
