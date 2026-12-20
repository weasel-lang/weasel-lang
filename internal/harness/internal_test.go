package harness

import (
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/rtsrc/rt"
)

// TestTrapConstants keeps the harness's idea of a trap in step with the
// runtime.
func TestTrapConstants(t *testing.T) {
	if trapExitCode != rt.TrapExitCode {
		t.Errorf("trapExitCode = %d, rt.TrapExitCode = %d", trapExitCode, rt.TrapExitCode)
	}
	if uncaughtExitCode != rt.UncaughtExitCode {
		t.Errorf("uncaughtExitCode = %d, rt.UncaughtExitCode = %d", uncaughtExitCode, rt.UncaughtExitCode)
	}
}

func TestMatchExpectations(t *testing.T) {
	d := func(code, file string, line int) diag.Diagnostic {
		return diag.Diagnostic{Code: code, File: file, Line: line, Col: 1, Message: "m"}
	}
	exps := []Expectation{
		{Code: "WSL2001", File: "main.wsl.ts", Line: 3},
		{Code: "WSL2001"},
		{Code: "TS2322", File: "main.wsl.ts", Line: 5},
	}
	tests := []struct {
		name                string
		ds                  []diag.Diagnostic
		missing, unexpected string
	}{
		{"exact", []diag.Diagnostic{d("WSL2001", "main.wsl.ts", 7), d("WSL2001", "main.wsl.ts", 3), d("TS2322", "main.wsl.ts", 5)}, "", ""},
		{"global", []diag.Diagnostic{d("WSL2001", "", 0), d("WSL2001", "main.wsl.ts", 3), d("TS2322", "main.wsl.ts", 5)}, "", ""},
		{"wrong line", []diag.Diagnostic{d("WSL2001", "main.wsl.ts", 3), d("TS2322", "main.wsl.ts", 6), d("WSL2001", "main.wsl.ts", 1)}, "TS2322", "TS2322"},
		{"wrong file", []diag.Diagnostic{d("WSL2001", "other.wsl.ts", 3), d("WSL2001", "main.wsl.ts", 3), d("TS2322", "main.wsl.ts", 5)}, "", ""},
		{"wrong file twice", []diag.Diagnostic{d("WSL2001", "other.wsl.ts", 3), d("WSL2001", "other.wsl.ts", 3), d("TS2322", "main.wsl.ts", 5)}, "WSL2001", "WSL2001"},
		{"extra", []diag.Diagnostic{d("WSL2001", "main.wsl.ts", 3), d("WSL2001", "main.wsl.ts", 3), d("TS2322", "main.wsl.ts", 5), d("WSL2001", "main.wsl.ts", 3)}, "", "WSL2001"},
		{"none", nil, "WSL2001 WSL2001 TS2322", ""},
	}
	for _, tt := range tests {
		missing, unexpected := matchExpectations(exps, tt.ds)
		var m, u []string
		for _, e := range missing {
			m = append(m, e.Code)
		}
		for _, d := range unexpected {
			u = append(u, d.Code)
		}
		if strings.Join(m, " ") != tt.missing || strings.Join(u, " ") != tt.unexpected {
			t.Errorf("%s: missing %v, unexpected %v; want %q and %q", tt.name, m, u, tt.missing, tt.unexpected)
		}
	}
}

func TestUncaughtReport(t *testing.T) {
	for _, tt := range []struct {
		stderr string
		code   int
		want   []string // nil: not an uncaught exception
	}{
		{"Uncaught TypeError: boom\n    at main.wsl.ts:3\n", 1, []string{"TypeError: boom"}},
		{"Uncaught Error\n", 1, []string{"Error"}},
		{"Uncaught RangeError: multi\nline\n    at main.wsl.ts:1\n", 1, []string{"RangeError: multi", "line"}},
		{"Uncaught x\nwarning\nUncaught TypeError: boom\n    at main.wsl.ts:3\n", 1, []string{"TypeError: boom"}},
		{"Uncaught TypeError: boom\n    at main.wsl.ts:3\n", 70, nil},
		{"weasel: runtime error: boom\n", 1, nil},
		{"", 1, nil},
	} {
		got, ok := uncaughtReport(&Outcome{Stderr: tt.stderr, ExitCode: tt.code})
		if ok != (tt.want != nil) || !slices.Equal(got, tt.want) {
			t.Errorf("uncaughtReport(%q, %d) = %q, %v; want %q", tt.stderr, tt.code, got, ok, tt.want)
		}
	}
}

func TestLimitLines(t *testing.T) {
	for _, tt := range []struct {
		s    string
		n    int
		want string
	}{
		{"", 2, ""},
		{"a\nb\n", 2, "a\nb\n"},
		{"a\nb", 2, "a\nb"},
		{"a\nb\nc\n", 2, "a\nb\n... 1 more line(s) not shown\n"},
		{"a\nb\nc\nd", 2, "a\nb\n... 2 more line(s) not shown\n"},
	} {
		if got := limitLines(tt.s, tt.n); got != tt.want {
			t.Errorf("limitLines(%q, %d) = %q, want %q", tt.s, tt.n, got, tt.want)
		}
	}
}
