package tsc_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
)

func TestEmitJS(t *testing.T) {
	p, ds := load(t, "sum")
	if p == nil || len(ds) > 0 {
		t.Fatalf("Load:\n%s", formatted(ds))
	}
	files, ds := p.EmitJS(context.Background())
	if len(ds) > 0 {
		t.Fatalf("EmitJS:\n%s", formatted(ds))
	}
	if len(files) != 1 {
		t.Fatalf("EmitJS: want 1 file, got %d: %+v", len(files), files)
	}
	f := files[0]
	if !strings.HasSuffix(f.Path, "/testdata/sum/main.wsl.js") || !strings.HasSuffix(f.Source, "/testdata/sum/main.wsl.ts") {
		t.Errorf("Path = %q, Source = %q", f.Path, f.Source)
	}
	// The types are erased; the module syntax is kept (ES module output).
	if !strings.Contains(f.Text, "export function sum(xs) {") || strings.Contains(f.Text, "number") {
		t.Errorf("unexpected JavaScript:\n%s", f.Text)
	}
	if _, err := os.Stat(filepath.Join("testdata", "sum", "main.wsl.js")); err == nil {
		t.Error("EmitJS wrote main.wsl.js to disk")
	}
}

// TestEmitJSOptions checks that the project's options place and shape the
// output, and that noEmit does not stop it.
func TestEmitJSOptions(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("tsconfig.json", `{"compilerOptions": {"strict": true, "noUncheckedIndexedAccess": true, "exactOptionalPropertyTypes": true,
		"target": "es2022", "module": "esnext", "outDir": "out", "noEmit": true, "sourceMap": true}}`)
	write("main.wsl.ts", "enum E { A = 1 }\nconsole.log(E.A as number);\n")
	p, ds := tsc.Load(context.Background(), dir)
	if p == nil || len(ds) > 0 {
		t.Fatalf("Load:\n%s", diag.FormatAll(ds))
	}
	defer p.Close()
	files, ds := p.EmitJS(context.Background())
	if len(ds) > 0 {
		t.Fatalf("EmitJS:\n%s", diag.FormatAll(ds))
	}
	var names []string
	for _, f := range files {
		names = append(names, strings.TrimPrefix(f.Path, filepath.ToSlash(dir)+"/"))
	}
	if strings.Join(names, " ") != "out/main.wsl.js out/main.wsl.js.map" {
		t.Fatalf("emitted %v, want out/main.wsl.js and its source map", names)
	}
	if !strings.Contains(files[0].Text, "var E;") {
		t.Errorf("the enum was not emitted as JavaScript:\n%s", files[0].Text)
	}
}
