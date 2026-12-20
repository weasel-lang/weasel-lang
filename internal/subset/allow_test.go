package subset

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
)

// plannedCases are the conformance cases (testdata/conformance) that the
// allow-list names. The lowering tasks (WSL-T-0009, WSL-T-0010) create them;
// a name that is not here is a typo.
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
// set, and every planned case covers some entry.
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
		// The lowering does not exist yet, so neither do these cases.
		// TODO(WSL-T-0010): make this an error once the corpus exists.
		t.Logf("conformance cases not written yet: %s", strings.Join(missing, ", "))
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
