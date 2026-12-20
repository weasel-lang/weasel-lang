package harness_test

import (
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/harness"
)

func TestDiff(t *testing.T) {
	tests := []struct {
		name, a, b, want string
	}{
		{"equal", "a\nb\n", "a\nb\n", ""},
		{"change", "a\nb\nc\n", "a\nx\nc\n", "@@ -1,3 +1,3 @@\n a\n-b\n+x\n c\n"},
		{"insert into empty", "", "a\n", "@@ -0,0 +1 @@\n+a\n"},
		{"delete all", "a\nb\n", "", "@@ -1,2 +0,0 @@\n-a\n-b\n"},
		{"no final newline", "a\nb", "a\nb\n", "@@ -1,2 +1,2 @@\n a\n-b\n\\ No newline at end of file\n+b\n"},
		{"invisible", "a \n", "a\n", "@@ -1 +1 @@\n-\"a \"\n+a\n"},
		{"carriage return", "a\r\n", "a\n", "@@ -1 +1 @@\n-\"a\\r\"\n+a\n"},
		{
			"two hunks",
			"1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n11\n12\n",
			"1\nx\n3\n4\n5\n6\n7\n8\n9\n10\ny\n12\n",
			"@@ -1,5 +1,5 @@\n 1\n-2\n+x\n 3\n 4\n 5\n@@ -8,5 +8,5 @@\n 8\n 9\n 10\n-11\n+y\n 12\n",
		},
		{
			"one hunk when close",
			"1\n2\n3\n4\n5\n6\n7\n8\n",
			"1\nx\n3\n4\n5\n6\ny\n8\n",
			"@@ -1,8 +1,8 @@\n 1\n-2\n+x\n 3\n 4\n 5\n 6\n-7\n+y\n 8\n",
		},
		{"insert in middle", "a\nc\n", "a\nb\nc\n", "@@ -1,2 +1,3 @@\n a\n+b\n c\n"},
	}
	for _, tt := range tests {
		got := harness.Diff("old", tt.a, "new", tt.b)
		want := tt.want
		if want != "" {
			want = "--- old\n+++ new\n" + want
		}
		if got != want {
			t.Errorf("%s: Diff =\n%s\nwant\n%s", tt.name, got, want)
		}
	}
}

// TestDiffLarge checks that very different large texts still produce a
// diff, as one replacement.
func TestDiffLarge(t *testing.T) {
	var a, b strings.Builder
	for i := range 3000 {
		a.WriteString("a" + strings.Repeat("x", i%7) + "\n")
		b.WriteString("b" + strings.Repeat("y", i%5) + "\n")
	}
	d := harness.Diff("old", a.String(), "new", b.String())
	if !strings.HasPrefix(d, "--- old\n+++ new\n@@ -1,3000 +1,3000 @@\n-a\n") || strings.Count(d, "\n+b") != 3000 {
		t.Errorf("diff starts:\n%s", d[:min(len(d), 200)])
	}
}
