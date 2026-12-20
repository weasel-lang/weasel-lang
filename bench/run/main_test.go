package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseSizes(t *testing.T) {
	src := "// A program.\n// sizes: small=20 large=38\nconst N = 38;\n"
	sizes, err := parseSizes(src)
	if err != nil {
		t.Fatal(err)
	}
	if sizes["small"] != "20" || sizes["large"] != "38" || len(sizes) != 2 {
		t.Errorf("parseSizes = %v", sizes)
	}
	if sizes, err := parseSizes("console.log(1);\n"); sizes != nil || err != nil {
		t.Errorf("without a sizes comment: %v, %v", sizes, err)
	}
	if _, err := parseSizes("// sizes: small=1\nconst M = 1;\n"); err == nil {
		t.Error("a sizes comment without 'const N' is accepted")
	}
}

func TestSetN(t *testing.T) {
	for _, c := range []struct{ src, n, want string }{
		{"const N = 38;\nf(N);\n", "20", "const N = 20;\nf(N);\n"},
		{"const N = 38\n", "20", "const N = 20\n"},
		{"const N = 38;\n", "", "const N = 38;\n"},
		{"const NN = 38;\n", "20", "const NN = 38;\n"},
	} {
		if got := setN(c.src, c.n); got != c.want {
			t.Errorf("setN(%q, %q) = %q, want %q", c.src, c.n, got, c.want)
		}
	}
}

func TestMedian(t *testing.T) {
	if got := median([]time.Duration{3, 1, 2}); got != 2 {
		t.Errorf("odd: %v", got)
	}
	if got := median([]time.Duration{4, 1, 3, 2}); got != 2 {
		t.Errorf("even: %v", got) // (2+3)/2 in integer nanoseconds
	}
}

// Every benchmark program has a hand-written Go version, and the two agree
// on whether they have a size.
func TestEveryProgramHasAGoVersion(t *testing.T) {
	ts, err := filepath.Glob("../ts/*.wsl.ts")
	if err != nil || len(ts) == 0 {
		t.Fatalf("no programs: %v", err)
	}
	for _, path := range ts {
		name := filepath.Base(path[:len(path)-len(".wsl.ts")])
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		sizes, err := parseSizes(string(src))
		if err != nil {
			t.Errorf("%s: %v", path, err)
		}
		goSrc, err := os.ReadFile(filepath.Join("../go", name, "main.go"))
		if err != nil {
			t.Errorf("%s has no Go version: %v", path, err)
			continue
		}
		if hasN := constN.Match(goSrc); hasN != (sizes != nil) {
			t.Errorf("%s has sizes: %v, but its Go version has 'const N': %v", path, sizes != nil, hasN)
		}
	}
}
