package rtsrc

import (
	"bytes"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// diskFiles returns the names of the non-test .go files in the rt directory.
func diskFiles(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir("rt")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if n := e.Name(); !e.IsDir() && strings.HasSuffix(n, ".go") && !strings.HasSuffix(n, "_test.go") {
			names = append(names, n)
		}
	}
	return names
}

func TestFiles(t *testing.T) {
	files, err := Files()
	if err != nil {
		t.Fatal(err)
	}
	names := slices.Sorted(maps.Keys(files))
	if want := diskFiles(t); !slices.Equal(names, want) {
		t.Errorf("Files() = %v, want the non-test sources %v", names, want)
	}
	for _, required := range []string{"doc.go", "array.go", "opt.go", "number.go", "str.go", "console.go", "main.go"} {
		if _, ok := files[required]; !ok {
			t.Errorf("Files() lacks %s", required)
		}
	}
	for name, data := range files {
		disk, err := os.ReadFile(filepath.Join("rt", name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(data, disk) {
			t.Errorf("embedded %s differs from the file on disk", name)
		}
	}
}

// TestStdlibOnly enforces that package rt imports only the standard library:
// its source is copied into generated modules that have no dependencies. An
// import path from outside the standard library has a dot in its first
// element (a domain name).
func TestStdlibOnly(t *testing.T) {
	files, err := Files()
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for name, src := range files {
		f, err := parser.ParseFile(fset, name, src, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		if f.Name.Name != "rt" {
			t.Errorf("%s: package %s, want rt", name, f.Name.Name)
		}
		for _, imp := range f.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			first, _, _ := strings.Cut(path, "/")
			if strings.Contains(first, ".") {
				t.Errorf("%s imports %q, which is not in the standard library", name, path)
			}
		}
	}
}

// TestStandaloneModule copies Files into a fresh module with a small program,
// builds it with no module proxy and runs it: the runtime must compile on
// its own, without its tests, and Main must give the documented exit codes.
func TestStandaloneModule(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go program")
	}
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go tool not found")
	}
	files, err := Files()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/gen\n\ngo 1.27\n")
	for name, data := range files {
		write(filepath.Join("rt", name), string(data))
	}
	write("main.go", `package main

import (
	"os"

	"example.com/gen/rt"
)

func main() {
	rt.Main(func() {
		xs := rt.NewArray(1.0, 2.0)
		xs.Push(3)
		sum := 0.0
		for x := range xs.Values() {
			sum += x
		}
		rt.ConsoleLog("sum", sum, rt.NumberToString(sum)+"\U0001F600", xs.Get(5))
		if len(os.Args) > 1 {
			xs.Set(7, 0)
		}
	})
}
`)
	exe := filepath.Join(dir, "prog")
	build := exec.Command(goTool, "build", "-o", exe, ".")
	build.Dir = dir
	build.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOPROXY=off", "GOWORK=off", "GOTOOLCHAIN=local", "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	for _, c := range []struct {
		args           []string
		code           int
		stdout, stderr string
	}{
		{nil, 0, "sum 6 6😀 undefined\n", ""},
		{[]string{"trap"}, 70, "sum 6 6😀 undefined\n", "weasel: runtime error: array index 7 out of range for a write (length 3)\n    at main.go:19\n"},
	} {
		cmd := exec.Command(exe, c.args...)
		cmd.Dir = dir // the trap's position is relative to the working directory
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		code := 0
		if exit, ok := err.(*exec.ExitError); ok {
			code = exit.ExitCode()
		} else if err != nil {
			t.Fatal(err)
		}
		if code != c.code || stdout.String() != c.stdout || stderr.String() != c.stderr {
			t.Errorf("prog %v: exit %d, stdout %q, stderr %q; want exit %d, stdout %q, stderr %q",
				c.args, code, stdout.String(), stderr.String(), c.code, c.stdout, c.stderr)
		}
	}
}
