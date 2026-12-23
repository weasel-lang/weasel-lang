package tsc_test

import (
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
)

// TestIdentifiersAndPositions checks Program.Identifiers and PositionOf on
// the clean fixture.
func TestIdentifiersAndPositions(t *testing.T) {
	p, ds := load(t, "clean")
	if len(ds) != 0 {
		t.Fatalf("want no diagnostics, got:\n%s", formatted(ds))
	}
	// total: declared on line 2, then total += x (4), total += first (8)
	// and the template literal (10).
	ids := p.Identifiers("total")
	var got []tsc.Position
	for _, id := range ids {
		if !ast.IsIdentifier(id) || id.Text() != "total" {
			t.Fatalf("Identifiers(total) returned %v %q", id.Kind, id.Text())
		}
		got = append(got, tsc.PositionOf(id))
	}
	want := [][2]int{{2, 5}, {4, 5}, {8, 5}, {10, 23}}
	if len(got) != len(want) {
		t.Fatalf("Identifiers(total): got %d, want %d", len(got), len(want))
	}
	for i, pos := range got {
		if !strings.HasSuffix(pos.File, "/testdata/clean/main.wsl.ts") || pos.Line != want[i][0] || pos.Col != want[i][1] {
			t.Errorf("identifier %d: got %+v, want main.wsl.ts(%d,%d)", i, pos, want[i][0], want[i][1])
		}
	}
	if ids := p.Identifiers("missing"); ids != nil {
		t.Errorf("Identifiers(missing) = %d nodes, want none", len(ids))
	}
	if pos := tsc.PositionOf(nil); !pos.IsZero() {
		t.Errorf("PositionOf(nil) = %+v, want the zero Position", pos)
	}
	if got[0].IsZero() {
		t.Error("a real position must not be zero")
	}
}

// TestSignatureQueries checks the queries that the type mapping uses to tell
// function types from other object types and to vet their signatures.
func TestSignatureQueries(t *testing.T) {
	p, ds := load(t, "signatures")
	if len(ds) != 0 {
		t.Fatalf("want no diagnostics, got:\n%s", formatted(ds))
	}
	c := p.Checker()
	typeOf := func(name string) tsc.Type {
		return c.TypeOfSymbol(c.SymbolAtLocation(p.Identifiers(name)[0]))
	}
	tests := []struct {
		name                         string
		calls, constructs, props     int
		index                        bool
		typeParams, this, restParams bool
		params, minArgs              int
		str                          string
	}{
		{name: "plain", calls: 1, params: 2, minArgs: 2, str: "(x: number, y: string) => boolean"},
		{name: "optional", calls: 1, params: 1, minArgs: 0, str: "(x?: number | undefined) => void"},
		{name: "rest", calls: 1, params: 1, minArgs: 0, restParams: true, str: "(...xs: number[]) => void"},
		{name: "generic", calls: 1, params: 1, minArgs: 1, typeParams: true, str: "<T>(x: T) => T"},
		{name: "withThis", calls: 1, params: 0, minArgs: 0, this: true, str: "(this: string) => void"},
		{name: "overloaded", calls: 2, params: 1, minArgs: 1, str: "(x: number) => void"},
		{name: "ctor", constructs: 1},
		{name: "point", props: 2},
		{name: "dict", index: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ty := typeOf(tt.name)
			calls := c.CallSignatures(ty)
			if len(calls) != tt.calls || len(c.ConstructSignatures(ty)) != tt.constructs ||
				len(c.Properties(ty)) != tt.props || c.HasIndexSignatures(ty) != tt.index {
				t.Fatalf("%s: %d call, %d construct signatures, %d properties, index %v",
					c.TypeToString(ty), len(calls), len(c.ConstructSignatures(ty)), len(c.Properties(ty)), c.HasIndexSignatures(ty))
			}
			if tt.calls == 0 {
				return
			}
			sig := calls[0]
			if sig.HasTypeParameters() != tt.typeParams || sig.HasThisParameter() != tt.this || sig.HasRestParameter() != tt.restParams ||
				len(sig.Parameters()) != tt.params || sig.MinArgumentCount() != tt.minArgs {
				t.Errorf("%s: type params %v, this %v, rest %v, %d params, min %d",
					c.SignatureToString(sig), sig.HasTypeParameters(), sig.HasThisParameter(), sig.HasRestParameter(), len(sig.Parameters()), sig.MinArgumentCount())
			}
			if got := c.SignatureToString(sig); got != tt.str {
				t.Errorf("SignatureToString: got %q, want %q", got, tt.str)
			}
			if tt.params > 0 {
				want := map[string]string{"plain": "number", "optional": "number | undefined", "rest": "number", "generic": "T", "overloaded": "number"}[tt.name]
				if got := c.TypeToString(c.TypeOfParameter(sig, 0)); got != want {
					t.Errorf("TypeOfParameter(0): got %q, want %q", got, want)
				}
			}
		})
	}

	var zero tsc.Type
	if c.CallSignatures(zero) != nil || c.ConstructSignatures(zero) != nil || c.Properties(zero) != nil || c.HasIndexSignatures(zero) {
		t.Error("queries on the zero Type must be empty")
	}
	var zs tsc.Signature
	if zs.HasTypeParameters() || zs.HasThisParameter() || zs.MinArgumentCount() != 0 || c.SignatureToString(zs) != "<no signature>" || !c.TypeOfParameter(zs, 0).IsZero() {
		t.Error("queries on the zero Signature must be empty")
	}
}

// TestTruthiness checks what a type says about the truthiness of its values.
func TestTruthiness(t *testing.T) {
	p, ds := load(t, "truthiness")
	if len(ds) != 0 {
		t.Fatalf("want no diagnostics, got:\n%s", formatted(ds))
	}
	c := p.Checker()
	for name, want := range map[string]struct{ truthy, falsy bool }{
		"object": {true, false}, "fn": {true, false}, "one": {true, false}, "text": {true, false}, "yes": {true, false},
		"zero": {false, true}, "empty": {false, true}, "no": {false, true}, "undef": {false, true}, "nul": {false, true},
		"num": {false, false}, "str": {false, false},
	} {
		ty := c.TypeOfSymbol(c.SymbolAtLocation(p.Identifiers(name)[0]))
		if ty.IsTruthy() != want.truthy || ty.IsFalsy() != want.falsy {
			t.Errorf("%s (%s): truthy %v, falsy %v; want %v, %v", name, c.TypeToString(ty), ty.IsTruthy(), ty.IsFalsy(), want.truthy, want.falsy)
		}
		if name == "undef" && ty != c.UndefinedType() {
			t.Error("UndefinedType is not the type of a variable of type undefined")
		}
	}
}
