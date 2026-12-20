package rt

import (
	"encoding/json"
	"math"
	"slices"
	"strings"
	"testing"
)

// stringCase is a case of testdata/strings.json.
type stringCase struct {
	Op    string
	S     string
	Args  []jsArg
	Out   json.RawMessage
	Error string
	Lone  bool
}

// TestStringTable applies the string methods of testdata/strings.json as
// generated code calls them (includes, startsWith and endsWith are the
// functions of package strings, the comparison s < t is CompareUTF16) and
// compares the result with Node.js's. Where Node.js throws a RangeError,
// the function must throw one with the same message; where Node.js's result
// holds a lone surrogate, it must trap, and only there.
func TestStringTable(t *testing.T) {
	for i, c := range readTable[stringCase](t, "strings.json") {
		args := make([]any, len(c.Args))
		for j, a := range c.Args {
			args[j] = a.value(t)
		}
		str := func(j int) string { return args[j].(string) }
		var out any
		var thrown *Error
		msg, trapped := trapMessage(func() {
			thrown, _ = thrownError(func() {
				switch c.Op {
				case "includes":
					out = strings.Contains(c.S, str(0))
				case "startsWith":
					out = strings.HasPrefix(c.S, str(0))
				case "endsWith":
					out = strings.HasSuffix(c.S, str(0))
				case "compare":
					out = float64(CompareUTF16(c.S, str(0)))
				case "replace":
					out = StrReplace(c.S, str(0), str(1))
				case "replaceAll":
					out = StrReplaceAll(c.S, str(0), str(1))
				case "split":
					out = StrSplit(c.S, str(0)).elems
				case "trim":
					out = StrTrim(c.S)
				case "trimStart":
					out = StrTrimStart(c.S)
				case "trimEnd":
					out = StrTrimEnd(c.S)
				case "repeat":
					out = StrRepeat(c.S, args[0].(float64))
				default:
					t.Fatalf("case %d: unknown op %q", i, c.Op)
				}
			})
		})
		name := c.Op + "(" + describe(c.S)
		for _, a := range args {
			name += ", " + describe(a)
		}
		name += ")"
		switch {
		case c.Error != "":
			if thrown == nil || thrown.String() != c.Error {
				t.Errorf("case %d: %s = %v (exception %v, trap %q), want the exception %q", i, name, out, thrown, msg, c.Error)
			}
			continue
		case c.Lone:
			if !trapped {
				t.Errorf("case %d: %s = %v, want a trap (Node.js's result holds a lone surrogate)", i, name, out)
			}
			continue
		case trapped:
			t.Errorf("case %d: %s traps with %q", i, name, msg)
			continue
		case thrown != nil:
			t.Errorf("case %d: %s throws %v", i, name, thrown)
			continue
		}
		var want any
		switch out.(type) {
		case bool:
			var b bool
			_ = json.Unmarshal(c.Out, &b)
			want = b
		case float64:
			var f float64
			_ = json.Unmarshal(c.Out, &f)
			want = f
		case string, []string:
			var a jsArg
			if err := json.Unmarshal(c.Out, &a); err != nil {
				t.Fatalf("case %d: %v", i, err)
			}
			if a.S != nil {
				want = *a.S
			} else {
				var elems []string
				for _, e := range *a.A {
					elems = append(elems, *e.S)
				}
				if elems == nil {
					elems = []string{}
				}
				want = elems
			}
		}
		if s, ok := out.([]string); ok {
			if w, ok := want.([]string); !ok || !slices.Equal(s, w) {
				t.Errorf("case %d: %s = %q, want %q", i, name, s, want)
			}
		} else if out != want {
			t.Errorf("case %d: %s = %#v, want %#v", i, name, out, want)
		}
	}
}

func TestStrValues(t *testing.T) {
	for _, c := range []struct {
		s    string
		want []string
	}{
		{"", nil},
		{"abc", []string{"a", "b", "c"}},
		{"é😀e\u0301", []string{"é", "😀", "e", "\u0301"}},
		{"👍🏽", []string{"👍", "🏽"}},
		{"a\xffb\xf0\x9f", []string{"a", "\uFFFD", "b", "\uFFFD", "\uFFFD"}},
	} {
		var got []string
		for ch := range StrValues(c.s) {
			got = append(got, ch)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("StrValues(%q) = %q, want %q", c.s, got, c.want)
		}
	}
	n := 0
	for range StrValues("abc") {
		n++
		break
	}
	if n != 1 {
		t.Error("StrValues goes on after break")
	}
}

// TestIsJSSpace checks isJSSpace, which trim uses, against every code point
// that JavaScript's trim removes (Node.js 26: WhiteSpace and
// LineTerminator, with the Unicode space separators of its Unicode
// version).
func TestIsJSSpace(t *testing.T) {
	spaces := []rune{0x9, 0xA, 0xB, 0xC, 0xD, 0x20, 0xA0, 0x1680, 0x2000, 0x2001, 0x2002, 0x2003, 0x2004,
		0x2005, 0x2006, 0x2007, 0x2008, 0x2009, 0x200A, 0x2028, 0x2029, 0x202F, 0x205F, 0x3000, 0xFEFF}
	for r := rune(0); r <= 0x10FFFF; r++ {
		if got, want := isJSSpace(r), slices.Contains(spaces, r); got != want {
			t.Errorf("isJSSpace(U+%04X) = %v, want %v", r, got, want)
		}
	}
}

func TestStrTraps(t *testing.T) {
	for _, c := range []struct {
		f    func()
		want string
	}{
		{func() { StrReplaceAll("a😀", "", "-") }, "replaceAll with an empty search string inserts the replacement between the two UTF-16 code units of a character above U+FFFF, such as U+1F600, which leaves a lone surrogate here, and a weasel-ts string cannot hold one: weasel-ts strings are UTF-8"},
		{func() { StrSplit("a😀", "") }, "split with an empty separator would split the character U+1F600 into its two UTF-16 code units, which a weasel-ts string cannot hold: weasel-ts strings are UTF-8"},
	} {
		msg, ok := trapMessage(c.f)
		if c.want == "" && ok || c.want != "" && msg != c.want {
			t.Errorf("trap %q, want %q", msg, c.want)
		}
	}
	if got := StrReplaceAll("aé", "", "-"); got != "-a-é-" {
		t.Errorf(`StrReplaceAll("aé", "", "-") = %q`, got)
	}
	if got := StrReplace("a😀", "", "-"); got != "-a😀" {
		t.Errorf(`StrReplace("a😀", "", "-") = %q`, got)
	}
}

// thrownError runs f and returns the error it throws, if it throws one.
// A trap or any other panic goes on.
func thrownError(f func()) (e *Error, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			thrown, isThrown := r.(*Thrown)
			if !isThrown {
				panic(r)
			}
			e, ok = thrown.Value.(*Error)
		}
	}()
	f()
	return nil, false
}

// TestRangeErrors checks the RangeErrors that the runtime throws where V8
// does, with V8's messages.
func TestRangeErrors(t *testing.T) {
	for _, c := range []struct {
		f    func()
		want string // "" if f must not throw
	}{
		{func() { StrRepeat("a", -1) }, "RangeError: Invalid count value: -1"},
		{func() { StrRepeat("a", -0.5) }, ""},
		{func() { StrRepeat("a", math.Inf(1)) }, "RangeError: Invalid count value: Infinity"},
		{func() { StrRepeat("a", math.Inf(-1)) }, "RangeError: Invalid count value: -Infinity"},
		{func() { StrRepeat("", 1e300) }, ""},
		{func() { StrRepeat("😀", 1<<28-11) }, "RangeError: Invalid string length"},
		{func() { ToFixed(1, 101) }, "RangeError: toFixed() digits argument must be between 0 and 100"},
		{func() { ToFixed(1, -1) }, "RangeError: toFixed() digits argument must be between 0 and 100"},
		{func() { ToFixed(1, math.Inf(1)) }, "RangeError: toFixed() digits argument must be between 0 and 100"},
		{func() { ToFixed(1, 100.9) }, ""},
		{func() { ToFixed(math.NaN(), 101) }, "RangeError: toFixed() digits argument must be between 0 and 100"},
	} {
		e, ok := thrownError(c.f)
		switch {
		case c.want == "" && ok:
			t.Errorf("threw %q, want no exception", e)
		case c.want != "" && (!ok || e.String() != c.want || !InstanceOfRangeError(e)):
			t.Errorf("threw %v (%v), want %q", e, ok, c.want)
		}
	}
}
