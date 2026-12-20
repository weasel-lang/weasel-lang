package harness_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/harness"
)

func writeTree(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCases(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"b.wsl.ts":               "",
		"b.go":                   "",
		"a/tsconfig.json":        "{}",
		"types.d.ts":             "",
		"types.wsl.d.ts":         "",
		"notes.md":               "",
		".hidden.ts":             "",
		"_draft.ts":              "",
		"c.wsl.ts":               "",
		".gitkeep":               "",
		"a/main.ts":              "",
		"_helpers/tsconfig.json": "",
	})
	cases, err := harness.Cases(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range cases {
		got = append(got, c.Name+map[bool]string{true: "/", false: ""}[c.Dir])
	}
	if strings.Join(got, " ") != "a/ b c" {
		t.Errorf("Cases = %v, want [a/ b c]", got)
	}

	writeTree(t, dir, map[string]string{"c/tsconfig.json": "{}"})
	if _, err := harness.Cases(dir); err == nil || !strings.Contains(err.Error(), `two cases named "c"`) {
		t.Errorf("duplicate names: %v", err)
	}
	if err := os.RemoveAll(filepath.Join(dir, "c")); err != nil {
		t.Fatal(err)
	}

	// A plain name.ts is an error, not a file skipped without a word.
	writeTree(t, dir, map[string]string{"d.ts": ""})
	if _, err := harness.Cases(dir); err == nil || !strings.Contains(err.Error(), "rename it to d.wsl.ts") {
		t.Errorf("a plain .ts file: %v", err)
	}
	if _, err := harness.Cases(filepath.Join(dir, "missing")); err == nil {
		t.Error("a missing directory: no error")
	}
}

func TestPrepare(t *testing.T) {
	src := t.TempDir()
	writeTree(t, src, map[string]string{
		"one.wsl.ts":          "console.log(1);\n",
		"dir/tsconfig.json":   `{"compilerOptions": {"strict": true}}`,
		"dir/src/main.wsl.ts": "console.log(2);\n",
		"own/tsconfig.json":   "{}",
		"own/package.json":    `{"type": "commonjs"}`,
	})
	read := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	work := t.TempDir()

	project, err := harness.Case{Name: "one", Path: filepath.Join(src, "one.wsl.ts")}.Prepare(work)
	if err != nil {
		t.Fatal(err)
	}
	if resolved, _ := filepath.EvalSymlinks(filepath.Join(work, "one")); project != resolved {
		t.Errorf("project = %s, want %s", project, resolved)
	}
	if read(filepath.Join(project, "one.wsl.ts")) != "console.log(1);\n" || read(filepath.Join(project, "tsconfig.json")) != harness.StandardTSConfig ||
		!strings.Contains(read(filepath.Join(project, "package.json")), `"module"`) {
		t.Error("a single-file case was not prepared as expected")
	}

	project, err = harness.Case{Name: "dir", Path: filepath.Join(src, "dir"), Dir: true}.Prepare(work)
	if err != nil {
		t.Fatal(err)
	}
	if read(filepath.Join(project, "src", "main.wsl.ts")) != "console.log(2);\n" || !strings.Contains(read(filepath.Join(project, "tsconfig.json")), "strict") {
		t.Error("a directory case was not copied")
	}

	project, err = harness.Case{Name: "own", Path: filepath.Join(src, "own"), Dir: true}.Prepare(work)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read(filepath.Join(project, "package.json")), "commonjs") {
		t.Error("the case's own package.json was replaced")
	}
}

func TestParseExpectations(t *testing.T) {
	src := "// @expect WSL1001\n  //@expect TS2322 @line 7\nconst x = 1;\n// a comment\n"
	exps, err := harness.ParseExpectations("main.wsl.ts", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	want := []harness.Expectation{
		{Code: "WSL1001", File: "main.wsl.ts", DeclaredAt: 1},
		{Code: "TS2322", File: "main.wsl.ts", Line: 7, DeclaredAt: 2},
	}
	if len(exps) != len(want) || exps[0] != want[0] || exps[1] != want[1] {
		t.Errorf("ParseExpectations = %+v, want %+v", exps, want)
	}
	for _, bad := range []string{
		"// @expect\n",
		"// @expect wsl1001\n",
		"// @expect WSL1001 @line\n",
		"// @expect WSL1001 @line 0\n",
		"// @expect WSL1001 @line x\n",
		"// @expect WSL1001 @col 3\n",
		"// @expect WSL1001 WSL1002\n",
		"const x = 1; // @expect TS2322\n",
		"/* @expect TS2322 */\n",
		"// @expected TS2322\n",
	} {
		if _, err := harness.ParseExpectations("main.wsl.ts", []byte("\n"+bad)); err == nil || !strings.HasPrefix(err.Error(), "main.wsl.ts:2: ") {
			t.Errorf("%q: error %v", bad, err)
		}
	}
}
