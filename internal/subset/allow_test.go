package subset

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
)

// plannedCases are the conformance cases (testdata/conformance) that the
// allow-list names. Each must exist; a name that is not here is a typo.
var plannedCases = []string{
	"arith.ts",
	"arrays.ts",
	"assign.ts",
	"closures.ts",
	"compare.ts",
	"console.ts",
	"control_flow.ts",
	"equality.ts",
	"for_of.ts",
	"functions.ts",
	"literals.ts",
	"logic.ts",
	"strings.ts",
	"sum.ts",
	"template.ts",
	"toplevel.ts",
	"types.ts",
	"undefined.ts",
}

// TestAllowListNamesConformanceCases enforces the convention of allowList:
// every entry names the conformance cases that cover it, from the planned
// set, and every planned case covers some entry and exists.
func TestAllowListNamesConformanceCases(t *testing.T) {
	used := map[string]bool{}
	for kind, e := range allowList {
		names := strings.Fields(e.conformance)
		if len(names) == 0 {
			t.Errorf("%v: the entry names no conformance case", kind)
		}
		for _, n := range names {
			if !slices.Contains(plannedCases, n) {
				t.Errorf("%v: %q is not a planned conformance case", kind, n)
			}
			used[n] = true
		}
	}
	var missing []string
	for _, n := range plannedCases {
		if !used[n] {
			t.Errorf("the planned case %s covers no entry", n)
		}
		if _, err := os.Stat(filepath.Join("..", "..", "testdata", "conformance", n)); err != nil {
			missing = append(missing, n)
		}
	}
	if len(missing) > 0 {
		t.Errorf("planned conformance cases missing from testdata/conformance: %s", strings.Join(missing, ", "))
	}
}

// TestAllowListIsTheSlice pins the allow-list to the slice of WSL-I-0001:
// in particular, none of the constructs that the slice leaves out may slip
// in.
func TestAllowListIsTheSlice(t *testing.T) {
	for _, k := range []ast.Kind{
		ast.KindClassDeclaration, ast.KindInterfaceDeclaration, ast.KindTypeAliasDeclaration, ast.KindEnumDeclaration,
		ast.KindImportDeclaration, ast.KindExportDeclaration, ast.KindObjectLiteralExpression, ast.KindNewExpression,
		ast.KindConditionalExpression, ast.KindFunctionExpression, ast.KindNullKeyword, ast.KindThisKeyword,
		ast.KindSwitchStatement, ast.KindDoStatement, ast.KindForInStatement, ast.KindLabeledStatement,
		ast.KindThrowStatement, ast.KindTryStatement, ast.KindEmptyStatement, ast.KindSpreadElement,
		ast.KindAmpersandToken, ast.KindBarToken, ast.KindCaretToken, ast.KindLessThanLessThanToken,
		ast.KindGreaterThanGreaterThanToken, ast.KindGreaterThanGreaterThanGreaterThanToken,
		ast.KindQuestionQuestionToken, ast.KindCommaToken, ast.KindInKeyword, ast.KindInstanceOfKeyword,
		ast.KindAnyKeyword, ast.KindUnknownKeyword, ast.KindTupleType, ast.KindTypeLiteral, ast.KindNonNullExpression,
		ast.KindTypeAssertionExpression, ast.KindAsyncKeyword, ast.KindDefaultKeyword,
	} {
		if _, ok := allowList[k]; ok {
			t.Errorf("%v is on the allow-list, but not in the slice of WSL-I-0001", k)
		}
	}
	for k := range unsupportedMessages {
		if _, ok := allowList[k]; ok {
			t.Errorf("%v has a 'not supported yet' message, but is on the allow-list", k)
		}
	}
}

// TestConformanceCoversAllowList checks that each allow-list entry's kind
// occurs in at least one of the conformance cases the entry names, so that
// every construct of the slice is lowered and run against Node.js. (The
// harness's TestConformance runs the cases.)
func TestConformanceCoversAllowList(t *testing.T) {
	kinds := map[string]map[ast.Kind]bool{} // case → kinds it contains
	for _, name := range plannedCases {
		src, err := os.ReadFile(filepath.Join("..", "..", "testdata", "conformance", name))
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		for file, content := range map[string]string{"tsconfig.json": tsconfigForTests, "main.ts": string(src)} {
			if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		p, ds := tsc.Load(context.Background(), dir)
		if p == nil || len(ds) != 0 {
			t.Fatalf("%s: %v", name, ds)
		}
		seen := map[ast.Kind]bool{}
		var visit func(n *ast.Node) bool
		visit = func(n *ast.Node) bool {
			seen[n.Kind] = true
			switch n.Kind {
			case ast.KindPrefixUnaryExpression:
				seen[n.AsPrefixUnaryExpression().Operator] = true
			case ast.KindPostfixUnaryExpression:
				seen[n.AsPostfixUnaryExpression().Operator] = true
			}
			n.ForEachChild(visit)
			return false
		}
		for _, f := range p.UserFiles() {
			visit(f.AsNode())
		}
		p.Close()
		kinds[name] = seen
	}
	for kind, e := range allowList {
		covered := false
		for _, name := range strings.Fields(e.conformance) {
			covered = covered || kinds[name][kind]
		}
		if !covered {
			t.Errorf("%v: none of the conformance cases %s contains it", kind, e.conformance)
		}
	}
}

// tsconfigForTests is the harness's standard tsconfig.json for a
// single-file case.
const tsconfigForTests = `{
    "compilerOptions": {
        "strict": true,
        "noUncheckedIndexedAccess": true,
        "target": "esnext",
        "module": "esnext"
    }
}
`
