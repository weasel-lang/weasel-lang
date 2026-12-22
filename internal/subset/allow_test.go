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
	"arith.wsl.ts",
	"class_abstract.wsl.ts",
	"class_accessors.wsl.ts",
	"class_inherit.wsl.ts",
	"class_inherit_order.wsl.ts",
	"class_inherit_print.wsl.ts",
	"class_inherit_types.wsl.ts",
	"class_order.wsl.ts",
	"class_print.wsl.ts",
	"class_private.wsl.ts",
	"class_statics.wsl.ts",
	"class_types.wsl.ts",
	"classes.wsl.ts",
	"array_callbacks.wsl.ts",
	"array_methods.wsl.ts",
	"array_sort.wsl.ts",
	"arrays.wsl.ts",
	"assign.wsl.ts",
	"bitwise.wsl.ts",
	"closures.wsl.ts",
	"compare.wsl.ts",
	"conditional.wsl.ts",
	"destructure_arrays.wsl.ts",
	"destructure_assign.wsl.ts",
	"destructure_objects.wsl.ts",
	"destructure_order.wsl.ts",
	"console.wsl.ts",
	"console_arrays.wsl.ts",
	"control_flow.wsl.ts",
	"dict_assign.wsl.ts",
	"dict_for_in.wsl.ts",
	"dict_literals.wsl.ts",
	"dict_types.wsl.ts",
	"dicts.wsl.ts",
	"do_while.wsl.ts",
	"equality.wsl.ts",
	"error_subclass.wsl.ts",
	"error_subclass_catch.wsl.ts",
	"errors.wsl.ts",
	"for_of.wsl.ts",
	"functions.wsl.ts",
	"iface_extends.wsl.ts",
	"iface_literals.wsl.ts",
	"iface_props.wsl.ts",
	"iface_repo.wsl.ts",
	"instanceof.wsl.ts",
	"labels.wsl.ts",
	"map_iterate.wsl.ts",
	"map_order.wsl.ts",
	"maps.wsl.ts",
	"set_methods.wsl.ts",
	"iterate_entries.wsl.ts",
	"iterate_spread.wsl.ts",
	"array_from.wsl.ts",
	"array_from_context.wsl.ts",
	"collection_copy.wsl.ts",
	"object_keys.wsl.ts",
	"object_entries.wsl.ts",
	"object_from_entries.wsl.ts",
	"collections_report.wsl.ts",
	"sets.wsl.ts",
	"tuple_destructure.wsl.ts",
	"tuple_order.wsl.ts",
	"tuple_print.wsl.ts",
	"tuples.wsl.ts",
	"typeof.wsl.ts",
	"union_classes.wsl.ts",
	"union_discriminated.wsl.ts",
	"union_in.wsl.ts",
	"union_mixed.wsl.ts",
	"union_mixed_print.wsl.ts",
	"union_result.wsl.ts",
	"literals.wsl.ts",
	"logic.wsl.ts",
	"logical_operands.wsl.ts",
	"math.wsl.ts",
	"never.wsl.ts",
	"null.wsl.ts",
	"nullish.wsl.ts",
	"number_conversions.wsl.ts",
	"object_circular.wsl.ts",
	"object_functions.wsl.ts",
	"object_nested.wsl.ts",
	"object_optional.wsl.ts",
	"object_order.wsl.ts",
	"object_print.wsl.ts",
	"object_print_order.wsl.ts",
	"object_spread.wsl.ts",
	"objects.wsl.ts",
	"optional_chaining.wsl.ts",
	"parameters.wsl.ts",
	"spread.wsl.ts",
	"string_compare.wsl.ts",
	"string_for_of.wsl.ts",
	"string_methods.wsl.ts",
	"strings.wsl.ts",
	"sum.wsl.ts",
	"switch.wsl.ts",
	"template.wsl.ts",
	"to_fixed.wsl.ts",
	"toplevel.wsl.ts",
	"truthiness.wsl.ts",
	"try_catch.wsl.ts",
	"try_exits.wsl.ts",
	"try_exits_nested.wsl.ts",
	"try_finally.wsl.ts",
	"try_nested.wsl.ts",
	"types.wsl.ts",
	"uncaught_closure.wsl.ts",
	"uncaught_empty.wsl.ts",
	"uncaught_nested.wsl.ts",
	"uncaught_subclass_named.wsl.ts",
	"uncaught_toplevel.wsl.ts",
	"undefined.wsl.ts",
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
// and the tasks of WSL-I-0004, WSL-I-0005 and WSL-I-0006 done so far: in particular, none of the
// constructs that they leave out may slip in.
func TestAllowListIsTheSlice(t *testing.T) {
	for _, k := range []ast.Kind{
		ast.KindEnumDeclaration, ast.KindClassExpression, ast.KindClassStaticBlockDeclaration,
		ast.KindImportDeclaration, ast.KindExportDeclaration,
		ast.KindHeritageClause, ast.KindDecorator,
		ast.KindPrivateIdentifier,
		ast.KindFunctionExpression,
		ast.KindEmptyStatement,
		ast.KindAmpersandAmpersandEqualsToken, ast.KindBarBarEqualsToken,
		ast.KindCommaToken,
		ast.KindAnyKeyword, ast.KindOptionalType, ast.KindRestType, ast.KindNonNullExpression,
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
		for file, content := range map[string]string{"tsconfig.json": tsconfigForTests, "main.wsl.ts": string(src)} {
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
