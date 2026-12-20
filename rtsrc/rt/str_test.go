package rt

import (
	"math"
	"slices"
	"strings"
	"testing"
)

func TestStringsTable(t *testing.T) {
	type stringCase struct {
		Units  []uint16
		Length int
		At     []struct {
			Index bitsNumber
			Unit  *uint16
		}
	}
	for _, c := range readTable[stringCase](t, "strings.json") {
		s := StrFromUTF16(c.Units)
		if got := StrLen(s); got != float64(c.Length) {
			t.Errorf("StrLen(%q) = %v, want %d", s, got, c.Length)
		}
		if got := StrToUTF16(s); !slices.Equal(got, c.Units) && !(len(got) == 0 && len(c.Units) == 0) {
			t.Errorf("StrToUTF16(StrFromUTF16(%x)) = %x", c.Units, got)
		}
		for _, at := range c.At {
			i := at.Index.float(t)
			got := StrAt(s, i)
			switch {
			case at.Unit == nil && got.IsSome():
				t.Errorf("StrAt(%q, %v) = %q, want undefined", s, i, got.Value())
			case at.Unit != nil && !got.IsSome():
				t.Errorf("StrAt(%q, %v) = undefined, want unit %#x", s, i, *at.Unit)
			case at.Unit != nil:
				want := StrFromUTF16([]uint16{*at.Unit})
				if got.Value() != want {
					t.Errorf("StrAt(%q, %v) = %q, want %q", s, i, got.Value(), want)
				}
			}
		}
	}
}

// Strings with a lone surrogate, in WTF-8.
const (
	loneHigh = "\xed\xa0\xbd" // U+D83D, the high half of U+1F600
	loneLow  = "\xed\xb8\x80" // U+DE00, the low half of U+1F600
	grin     = "\U0001F600"
)

func TestStrLen(t *testing.T) {
	for _, c := range []struct {
		s    string
		want float64
	}{
		{"", 0},
		{"hello", 5},
		{"é", 1},
		{"日本語", 3},
		{grin, 2},
		{"a" + grin + "b", 4},
		{loneHigh, 1},
		{loneLow, 1},
		{loneHigh + loneLow, 2}, // a pair stored as two halves
		{loneLow + loneHigh, 2},
		{"\xff", 1}, // invalid byte: U+FFFD
	} {
		if got := StrLen(c.s); got != c.want {
			t.Errorf("StrLen(%q) = %v, want %v", c.s, got, c.want)
		}
	}
}

func TestStrAt(t *testing.T) {
	none := "<undefined>"
	for _, c := range []struct {
		s    string
		i    float64
		want string
	}{
		{"abc", 0, "a"},
		{"abc", 2, "c"},
		{"abc", 3, none},
		{"abc", -1, none},
		{"abc", math.Copysign(0, -1), "a"},
		{"abc", 0.5, none},
		{"abc", math.NaN(), none},
		{"abc", math.Inf(1), none},
		{"", 0, none},
		{"aé", 1, "é"},
		{"日本語", 2, "語"},
		{"a" + grin + "b", 1, loneHigh},
		{"a" + grin + "b", 2, loneLow},
		{"a" + grin + "b", 3, "b"},
		{"a" + grin + "b", 4, none},
		{loneHigh + loneLow + "x", 0, loneHigh},
		{loneHigh + loneLow + "x", 1, loneLow},
		{loneHigh + loneLow + "x", 2, "x"},
		{"a" + loneLow, 1, loneLow},
		{"\xffz", 0, "\uFFFD"},
		{"\xffz", 1, "z"},
	} {
		got := none
		if v, ok := StrAt(c.s, c.i).Get(); ok {
			got = v
		}
		if got != c.want {
			t.Errorf("StrAt(%q, %v) = %q, want %q", c.s, c.i, got, c.want)
		}
	}
}

func TestStrASCIINoAlloc(t *testing.T) {
	s := strings.Repeat("hello, world ", 20)
	var n float64
	var at Opt[string]
	allocs := testing.AllocsPerRun(100, func() {
		n = StrLen(s)
		at = StrAt(s, 100)
	})
	if allocs != 0 {
		t.Errorf("StrLen and StrAt on ASCII allocate %v times per run, want 0", allocs)
	}
	if n != 260 || at.Value() != s[100:101] {
		t.Errorf("StrLen = %v, StrAt(100) = %q", n, at.Value())
	}
	// A code point taken whole from a non-ASCII string does not allocate
	// either.
	u := "日本語" + grin
	allocs = testing.AllocsPerRun(100, func() {
		n = StrLen(u)
		at = StrAt(u, 2)
	})
	if allocs != 0 {
		t.Errorf("StrLen and StrAt on non-ASCII allocate %v times per run, want 0", allocs)
	}
}

func TestStrConcat(t *testing.T) {
	for _, c := range []struct{ a, b, want string }{
		{"", "", ""},
		{"ab", "cd", "abcd"},
		{"a" + loneHigh, loneLow + "b", "a" + grin + "b"},
		{loneHigh, loneLow, grin},
		{loneLow, loneHigh, loneLow + loneHigh},
		{loneHigh, "x", loneHigh + "x"},
		{loneHigh, loneHigh, loneHigh + loneHigh},
	} {
		if got := StrConcat(c.a, c.b); got != c.want {
			t.Errorf("StrConcat(%q, %q) = %q, want %q", c.a, c.b, got, c.want)
		}
	}
	// Any number of parts; halves join across empty parts.
	for _, c := range []struct {
		parts []string
		want  string
	}{
		{nil, ""},
		{[]string{"a"}, "a"},
		{[]string{loneHigh}, loneHigh},
		{[]string{"a", "b", "c"}, "abc"},
		{[]string{"x", loneHigh, loneLow, "y"}, "x" + grin + "y"},
		{[]string{loneHigh, "", "", loneLow}, grin},
		{[]string{loneHigh, loneLow, loneHigh, loneLow}, grin + grin},
		{[]string{loneHigh, loneHigh, loneLow}, loneHigh + grin},
		{[]string{"", "", ""}, ""},
	} {
		if got := StrConcat(c.parts...); got != c.want {
			t.Errorf("StrConcat(%q) = %q, want %q", c.parts, got, c.want)
		}
	}
	// Splitting a pair with StrAt and joining the halves gives the pair back.
	s := "x" + grin
	hi, lo := StrAt(s, 1).Value(), StrAt(s, 2).Value()
	if got := StrConcat(StrConcat("x", hi), lo); got != s {
		t.Errorf("joining the halves of %q gives %q", s, got)
	}
}

func TestUTF16RoundTrip(t *testing.T) {
	units := []uint16{'a', 0xD83D, 0xDE00, 0xD800, 'b', 0xDC00, 0xE9, 0xFFFF}
	s := StrFromUTF16(units)
	if want := "a" + grin + "\xed\xa0\x80b\xed\xb0\x80é\uffff"; s != want {
		t.Errorf("StrFromUTF16 = %q, want %q", s, want)
	}
	if got := StrToUTF16(s); !slices.Equal(got, units) {
		t.Errorf("StrToUTF16 = %x, want %x", got, units)
	}
	if got := StrToUTF16(loneHigh + loneLow); !slices.Equal(got, []uint16{0xD83D, 0xDE00}) {
		t.Errorf("StrToUTF16 of separate halves = %x", got)
	}
}

func TestAppendUTF8(t *testing.T) {
	for _, c := range []struct{ s, want string }{
		{"plain é " + grin, "plain é " + grin},
		{"a" + loneHigh + "b", "a\uFFFDb"},
		{loneLow + loneHigh, "\uFFFD\uFFFD"},
		{loneHigh + loneLow, grin},
		{"\xff", "\uFFFD"},
	} {
		if got := string(appendUTF8(nil, c.s)); got != c.want {
			t.Errorf("appendUTF8(%q) = %q, want %q", c.s, got, c.want)
		}
	}
}

func TestBoolToString(t *testing.T) {
	if BoolToString(true) != "true" || BoolToString(false) != "false" {
		t.Error("BoolToString")
	}
}
