package names_test

import (
	"go/token"
	"testing"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/names"
)

func TestBase(t *testing.T) {
	tests := []struct {
		ts       string
		exported bool
		want     string
	}{
		// Exported top-level declarations are capitalised; others keep
		// their name.
		{"sum", true, "Sum"},
		{"sum", false, "sum"},
		{"Sum", true, "Sum"},
		{"Sum", false, "Sum"},
		{"camelCase", true, "CamelCase"},
		{"über", true, "Über"},
		{"ǆx", true, "Ǆx"}, // the dz digraph has an upper-case form
		{"_id", true, "X_id"},
		{"日本", true, "X日本"},
		{"日本", false, "日本"},
		{"ßeta", true, "Xßeta"},
		// Go keywords.
		{"func", false, "func_"},
		{"type", false, "type_"},
		{"range", false, "range_"},
		{"map", false, "map_"},
		{"chan", false, "chan_"},
		{"go", false, "go_"},
		{"select", false, "select_"},
		{"fallthrough", false, "fallthrough_"},
		{"interface", false, "interface_"},
		{"type", true, "Type"},
		// Predeclared identifiers.
		{"len", false, "len_"},
		{"string", false, "string_"},
		{"int", false, "int_"},
		{"nil", false, "nil_"},
		{"any", false, "any_"},
		{"error", false, "error_"},
		{"iota", false, "iota_"},
		{"min", false, "min_"},
		{"clear", false, "clear_"},
		{"len", true, "Len"},
		// Names that generated code relies on.
		{"rt", false, "rt_"},
		{"main", false, "main_"},
		{"init", false, "init_"},
		{"_", false, "__"},
		{"main", true, "Main"},
		// Characters Go does not allow.
		{"$", false, "_x24_"},
		{"$el", false, "_x24_el"},
		{"a$b", false, "a_x24_b"},
		{"$el", true, "X_x24_el"},
		{"a\u200db", false, "a_x200d_b"}, // zero width joiner
		{"e\u0301", false, "e_x301_"},    // combining acute accent
		{"\u216bx", false, "_x216b_x"},   // ROMAN NUMERAL TWELVE, a letter number
		{"x\u0663", false, "x\u0663"},    // ARABIC-INDIC DIGIT THREE after a letter
		{"\u0663", false, "_x663_"},      // … but not first
		{"x1", false, "x1"},
		{"", false, "__"},
		// Escaped forms are not reserved.
		{"len_", false, "len_"},
	}
	for _, tt := range tests {
		if got := names.Base(tt.ts, tt.exported); got != tt.want {
			t.Errorf("Base(%q, %v) = %q, want %q", tt.ts, tt.exported, got, tt.want)
		}
		if got := names.Base(tt.ts, tt.exported); !token.IsIdentifier(got) || got == "_" {
			t.Errorf("Base(%q, %v) = %q is not a valid non-blank Go identifier", tt.ts, tt.exported, got)
		}
		if tt.exported && !token.IsExported(names.Base(tt.ts, true)) {
			t.Errorf("Base(%q, true) = %q is not exported in Go", tt.ts, names.Base(tt.ts, true))
		}
	}
}

func TestReserved(t *testing.T) {
	for _, name := range []string{"break", "var", "bool", "uintptr", "complex128", "recover", "println", "comparable", "rt", "main", "init", "_"} {
		if !names.Reserved(name) {
			t.Errorf("%s must be reserved", name)
		}
	}
	for _, name := range []string{"sum", "Len", "String", "rt_", "fmt", "x"} {
		if names.Reserved(name) {
			t.Errorf("%s must not be reserved", name)
		}
	}
}

// FuzzBase checks that Base always gives a valid Go identifier that is not
// reserved, exported when asked, and that it is deterministic.
func FuzzBase(f *testing.F) {
	for _, seed := range []string{"sum", "$", "len", "_", "日本", "a\u200db", "\u216b", "x$1", "\xff"} {
		f.Add(seed, false)
		f.Add(seed, true)
	}
	f.Fuzz(func(t *testing.T, ts string, exported bool) {
		got := names.Base(ts, exported)
		if !token.IsIdentifier(got) || names.Reserved(got) {
			t.Fatalf("Base(%q, %v) = %q is not a valid unreserved Go identifier", ts, exported, got)
		}
		if exported && !token.IsExported(got) {
			t.Fatalf("Base(%q, true) = %q is not exported", ts, got)
		}
		if again := names.Base(ts, exported); again != got {
			t.Fatalf("Base(%q, %v) is not deterministic: %q, then %q", ts, exported, got, again)
		}
	})
}

// decl is one Declare call; want is its expected Go name.
type decl struct {
	ts       string
	exported bool
	want     string
}

func declareAll(t *testing.T, s *names.Scope, decls []decl) {
	t.Helper()
	for _, d := range decls {
		if got := s.Declare(d.ts, d.exported); got != d.want {
			t.Errorf("Declare(%q, %v) = %q, want %q", d.ts, d.exported, got, d.want)
		}
	}
}

func TestCollisions(t *testing.T) {
	tests := []struct {
		name  string
		decls []decl
	}{
		{"exported sum and Sum", []decl{{"sum", true, "Sum"}, {"Sum", false, "Sum_2"}}},
		{"Sum and exported sum", []decl{{"Sum", false, "Sum"}, {"sum", true, "Sum_2"}}},
		{"both exported", []decl{{"sum", true, "Sum"}, {"Sum", true, "Sum_2"}}},
		{"three", []decl{{"sum", true, "Sum"}, {"Sum", false, "Sum_2"}, {"Sum_2", false, "Sum_2_2"}}},
		{"suffix taken", []decl{{"Sum_2", false, "Sum_2"}, {"sum", true, "Sum"}, {"Sum", false, "Sum_3"}}},
		{"escape taken", []decl{{"len_", false, "len_"}, {"len", false, "len_2"}}},
		{"escape first", []decl{{"len", false, "len_"}, {"len_", false, "len_2"}}},
		{"sanitized", []decl{{"$", false, "_x24_"}, {"_x24_", false, "_x24_2"}}},
		{"redeclaration", []decl{{"x", false, "x"}, {"x", false, "x"}, {"sum", true, "Sum"}, {"sum", true, "Sum"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Twice, to show that the result depends only on the calls.
			for range 2 {
				declareAll(t, names.NewScope(nil), tt.decls)
			}
		})
	}
}

func TestNestedScopes(t *testing.T) {
	pkg := names.NewScope(nil)
	declareAll(t, pkg, []decl{{"sum", true, "Sum"}, {"len", false, "len_"}, {"x", false, "x"}})

	fn := names.NewScope(pkg)
	if fn.Parent() != pkg || pkg.Parent() != nil {
		t.Fatal("Parent")
	}
	declareAll(t, fn, []decl{
		// A local Sum would hide the package's Sum (TypeScript sum).
		{"Sum", false, "Sum_2"},
		// So would a local len_ hide len_ (TypeScript len).
		{"len_", false, "len_2"},
		// Shadowing the same TypeScript name is what TypeScript does too.
		{"x", false, "x"},
		{"len", false, "len_"},
		{"total", false, "total"},
	})

	block := names.NewScope(fn)
	declareAll(t, block, []decl{{"Sum", false, "Sum_2"}, {"sum", false, "sum"}, {"total", false, "total"}})

	lookups := []struct {
		scope *names.Scope
		ts    string
		want  string
		ok    bool
	}{
		{block, "sum", "sum", true},
		{fn, "sum", "Sum", true},
		{pkg, "sum", "Sum", true},
		{block, "Sum", "Sum_2", true},
		{block, "len_", "len_2", true},
		{block, "len", "len_", true},
		{pkg, "total", "", false},
		{block, "missing", "", false},
	}
	for _, l := range lookups {
		if got, ok := l.scope.Lookup(l.ts); got != l.want || ok != l.ok {
			t.Errorf("Lookup(%q) = %q, %v; want %q, %v", l.ts, got, ok, l.want, l.ok)
		}
	}

	// Siblings do not see each other.
	other := names.NewScope(pkg)
	declareAll(t, other, []decl{{"total", false, "total"}})
}

func TestFreshAndReserve(t *testing.T) {
	pkg := names.NewScope(nil)
	pkg.Reserve("math")
	pkg.Reserve("math") // twice is the same
	declareAll(t, pkg, []decl{{"math", false, "math_2"}, {"tmp", false, "tmp"}})

	fn := names.NewScope(pkg)
	if got := fn.Fresh("tmp"); got != "tmp_2" {
		t.Errorf("Fresh(tmp) = %q, want tmp_2: tmp is the package's", got)
	}
	if got := fn.Fresh("tmp"); got != "tmp_3" {
		t.Errorf("second Fresh(tmp) = %q, want tmp_3", got)
	}
	if got := fn.Fresh("len"); got != "len_" {
		t.Errorf("Fresh(len) = %q, want len_", got)
	}
	if got := fn.Fresh("i"); got != "i" {
		t.Errorf("Fresh(i) = %q, want i", got)
	}
	// A declaration cannot take a compiler name, not even by shadowing.
	declareAll(t, fn, []decl{{"tmp_2", false, "tmp_2_2"}, {"i", false, "i_2"}})
	inner := names.NewScope(fn)
	declareAll(t, inner, []decl{{"i", false, "i_2"}, {"math", false, "math_2"}})
	if got := inner.Fresh("i"); got != "i_3" {
		t.Errorf("Fresh(i) in a nested scope = %q, want i_3", got)
	}
	// The package's own declaration of tmp keeps working.
	if got, _ := inner.Lookup("tmp"); got != "tmp" {
		t.Errorf("Lookup(tmp) = %q, want tmp", got)
	}
	// Reserve does not steal a name already declared.
	pkg.Reserve("tmp")
	if got, _ := pkg.Lookup("tmp"); got != "tmp" {
		t.Errorf("Lookup(tmp) after Reserve = %q, want tmp", got)
	}
}
