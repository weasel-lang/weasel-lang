package rt

import "testing"

func TestAppendUTF8(t *testing.T) {
	for _, c := range []struct{ s, want string }{
		{"", ""},
		{"plain é " + grin, "plain é " + grin},
		{"a\xffb", "a\uFFFDb"},
		{"\xed\xa0\xbd", "\uFFFD\uFFFD\uFFFD"}, // a surrogate is not UTF-8
		{"\xf0\x9f\x98", "\uFFFD\uFFFD\uFFFD"}, // a cut sequence
		{"\uFFFD", "\uFFFD"},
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
