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
	"array_callbacks.ts",
	"array_methods.ts",
	"array_sort.ts",
	"arrays.ts",
	"assign.ts",
	"bitwise.ts",
	"closures.ts",
	"compare.ts",
	"conditional.ts",
	"console.ts",
	"console_arrays.ts",
	"control_flow.ts",
	"do_while.ts",
	"equality.ts",
	"errors.ts",
	"for_of.ts",
	"functions.ts",
	"instanceof.ts",
	"labels.ts",
	"literals.ts",
	"logic.ts",
	"logical_operands.ts",
	"math.ts",
	"never.ts",
	"null.ts",
	"nullish.ts",
	"number_conversions.ts",
	"object_circular.ts",
	"object_functions.ts",
	"object_nested.ts",
	"object_optional.ts",
	"object_order.ts",
	"object_print.ts",
	"object_print_order.ts",
	"objects.ts",
	"parameters.ts",
	"spread.ts",
	"string_compare.ts",
	"string_for_of.ts",
	"string_methods.ts",
	"strings.ts",
	"sum.ts",
	"switch.ts",
	"template.ts",
	"to_fixed.ts",
	"toplevel.ts",
	"truthiness.ts",
	"try_catch.ts",
	"try_exits.ts",
	"try_exits_nested.ts",
	"try_finally.ts",
	"try_nested.ts",
	"types.ts",
	"uncaught_closure.ts",
	"uncaught_empty.ts",
	"uncaught_nested.ts",
	"uncaught_toplevel.ts",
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

// TestAllowListIsTheSlice pins the allow-list to the slice of WSL-I-0001
// and the tasks of WSL-I-0004 and WSL-I-0005 done so far: in particular, none of the
// constructs that they leave out may slip in.
func TestAllowListIsTheSlice(t *testing.T) {
	for _, k := range []ast.Kind{
		ast.KindClassDeclaration, ast.KindEnumDeclaration,
		ast.KindImportDeclaration, ast.KindExportDeclaration,
		ast.KindSpreadAssignment, ast.KindMethodDeclaration, ast.KindMethodSignature, ast.KindIndexSignature,
		ast.KindComputedPropertyName, ast.KindHeritageClause, ast.KindGetAccessor, ast.KindSetAccessor,
		ast.KindFunctionExpression, ast.KindThisKeyword,
		ast.KindForInStatement,
		ast.KindEmptyStatement,
		ast.KindAmpersandAmpersandEqualsToken, ast.KindBarBarEqualsToken,
		ast.KindCommaToken, ast.KindInKeyword,
		ast.KindAnyKeyword, ast.KindTupleType, ast.KindNonNullExpression,
		ast.KindTypeAssertionExpression, ast.KindAsyncKeyword, ast.KindDefaultKeyword,
	} {
		if _, ok := allowList[k]; ok {
			t.Errorf("%v is on the allow-list, but not in the supported subset", k)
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
        "exactOptionalPropertyTypes": true,
        "noUncheckedIndexedAccess": true,
        "target": "esnext",
        "module": "esnext"
    }
}
`
