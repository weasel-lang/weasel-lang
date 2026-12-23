package diag

import (
	"regexp"
	"strings"
	"testing"
)

func TestFormat(t *testing.T) {
	tests := []struct {
		d    Diagnostic
		want string
	}{
		{
			Diagnostic{File: "main.wsl.ts", Line: 2, Col: 7, Code: "TS2322", Category: Error, Message: "Type 'string' is not assignable to type 'number'."},
			"main.wsl.ts(2,7): error TS2322: Type 'string' is not assignable to type 'number'.",
		},
		{
			RequiredOption.At("tsconfig.json", 3, 19, "Compiler option '%s' must be set to true.", "strict"),
			"tsconfig.json(3,19): error WSL1001: Compiler option 'strict' must be set to true.",
		},
		{
			Diagnostic{Code: "TS2318", Category: Error, Message: "Cannot find global type 'Array'."},
			"error TS2318: Cannot find global type 'Array'.",
		},
		{
			MultipleSourceFiles.Global("two files"),
			"error WSL1002: two files",
		},
		{
			Diagnostic{File: "a.ts", Line: 1, Col: 1, Code: "TS6133", Category: Warning, Message: "first\n  second"},
			"a.ts(1,1): warning TS6133: first\n  second",
		},
	}
	for _, tt := range tests {
		if got := Format(tt.d); got != tt.want {
			t.Errorf("Format:\n got %q\nwant %q", got, tt.want)
		}
		if got := tt.d.String(); got != tt.want {
			t.Errorf("String:\n got %q\nwant %q", got, tt.want)
		}
	}
}

func TestFormatAll(t *testing.T) {
	ds := []Diagnostic{
		Internal.Global("a"),
		Internal.At("x.ts", 1, 2, "b"),
	}
	want := "error WSL9001: a\nx.ts(1,2): error WSL9001: b\n"
	if got := FormatAll(ds); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if FormatAll(nil) != "" {
		t.Error("FormatAll(nil) must be empty")
	}
}

func TestRelativeTo(t *testing.T) {
	d := Diagnostic{File: "/work/proj/src/main.wsl.ts", Line: 1, Col: 1}
	if got := d.RelativeTo("/work/proj").File; got != "src/main.wsl.ts" {
		t.Errorf("got %q, want src/main.wsl.ts", got)
	}
	if got := d.RelativeTo("/work/other").File; got != "../proj/src/main.wsl.ts" {
		t.Errorf("got %q, want ../proj/src/main.wsl.ts", got)
	}
	if got := (Diagnostic{}).RelativeTo("/work"); got.File != "" {
		t.Errorf("a diagnostic without a file gained one: %q", got.File)
	}
}

func TestCategoryString(t *testing.T) {
	for c, want := range map[Category]string{Error: "error", Warning: "warning", Suggestion: "suggestion", Message: "message"} {
		if c.String() != want {
			t.Errorf("%d: got %q, want %q", int(c), c.String(), want)
		}
	}
}

func TestInternal(t *testing.T) {
	if !Internal.Global("x").IsInternal() || !SelfCheck.Global("x").IsInternal() {
		t.Error("WSL9xxx diagnostics must be internal")
	}
	if RequiredOption.Global("x").IsInternal() || (Diagnostic{Code: "TS9001"}).IsInternal() {
		t.Error("only WSL9xxx diagnostics are internal")
	}
	if HasInternal([]Diagnostic{RequiredOption.Global("x")}) || !HasInternal([]Diagnostic{RequiredOption.Global("x"), GoBuild.Global("y")}) {
		t.Error("HasInternal")
	}
}

func TestHasErrors(t *testing.T) {
	if HasErrors(nil) {
		t.Error("HasErrors(nil)")
	}
	if HasErrors([]Diagnostic{{Category: Warning}}) {
		t.Error("a warning is not an error")
	}
	if !HasErrors([]Diagnostic{{Category: Warning}, {Category: Error}}) {
		t.Error("missed the error")
	}
}

// TestRegistry checks that every code is well formed, documented, in a
// range of the numbering scheme, and found by Lookup.
func TestRegistry(t *testing.T) {
	codes := Codes()
	if len(codes) == 0 {
		t.Fatal("no codes registered")
	}
	ranges := regexp.MustCompile(`^WSL[129][0-9]{3}$`)
	for i, c := range codes {
		if !ranges.MatchString(c.ID) {
			t.Errorf("%s is outside the WSL1xxx, WSL2xxx and WSL9xxx ranges", c.ID)
		}
		if strings.TrimSpace(c.Description) == "" {
			t.Errorf("%s has no description", c.ID)
		}
		if i > 0 && codes[i-1].ID >= c.ID {
			t.Errorf("Codes is not sorted: %s before %s", codes[i-1].ID, c.ID)
		}
		if got, ok := Lookup(c.ID); !ok || got != c {
			t.Errorf("Lookup(%s) = %v, %v", c.ID, got, ok)
		}
	}
	if _, ok := Lookup("WSL0000"); ok {
		t.Error("Lookup found an unregistered code")
	}
	for _, c := range []Code{RequiredOption, MultipleSourceFiles, InvalidProjectPath, OutputUnusable,
		UnsupportedType, UnsupportedSyntax, UnsupportedLibrary, AnyType, Eval, FunctionConstructor, TypeAssertion, NonNullAssertion, LooseEquality, StaleNarrowing,
		Internal, SelfCheck, GoBuild, NotImplemented} {
		if _, ok := Lookup(c.ID); !ok {
			t.Errorf("%s is not registered", c.ID)
		}
	}
}

func TestRegisterRejectsBadCodes(t *testing.T) {
	for _, id := range []string{"WSL1001", "WSL01", "TS1001", "WSL0123"} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("register(%q) did not panic", id)
				}
			}()
			register(id, "test")
		}()
	}
}
