package emit

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/rtsrc"
)

// Generate renders u as the main.go of a module to be written to genDir and
// self-checks it, as the package documentation describes. It returns the
// formatted source, or diagnostics, all of them internal errors, if the unit
// cannot be rendered or fails the self-check.
func Generate(u *Unit, genDir string) ([]byte, []diag.Diagnostic) {
	absGenDir, err := filepath.Abs(genDir)
	if err != nil {
		return nil, []diag.Diagnostic{diag.OutputUnusable.Global("Cannot resolve the generation directory '%s': %v", genDir, err)}
	}
	r, err := render(u, absGenDir)
	if err != nil {
		return nil, []diag.Diagnostic{diag.Internal.Global("emitting Go code: %v", err)}
	}
	if ds := selfCheck(u, r, filepath.Join(absGenDir, "main.go")); len(ds) > 0 {
		return nil, ds
	}
	return r.src, nil
}

// Emit generates u's source (see Generate) and writes the module to genDir
// (see WriteModule).
func Emit(u *Unit, genDir string) []diag.Diagnostic {
	src, ds := Generate(u, genDir)
	if len(ds) > 0 {
		return ds
	}
	if err := WriteModule(genDir, src); err != nil {
		return []diag.Diagnostic{diag.OutputUnusable.Global("%v", err)}
	}
	return nil
}

// GoMod returns the generated module's go.mod. The module has no
// dependencies: the runtime is a package inside it.
func GoMod() []byte {
	return fmt.Appendf(nil, "%s\n\nmodule %s\n\ngo %s\n", generatedHeader, ModulePath, GoVersion)
}

// WriteModule writes a generated module to genDir: go.mod, main.go with the
// content mainSrc, and the runtime package in rt/, copied from rtsrc.
//
// The module replaces genDir as a whole, so files left from an earlier
// build do not linger. To keep a mistyped directory from being wiped,
// genDir must not exist, be empty, or be a generation directory written
// before (its go.mod starts with the generated-code header). The new module
// is written next to genDir and renamed into place, so genDir never holds a
// half-written module.
func WriteModule(genDir string, mainSrc []byte) error {
	genDir, err := filepath.Abs(genDir)
	if err != nil {
		return fmt.Errorf("cannot resolve the generation directory: %v", err)
	}
	exists, err := checkGenDir(genDir)
	if err != nil {
		return err
	}
	rt, err := rtsrc.Files()
	if err != nil {
		return fmt.Errorf("cannot read the embedded runtime: %v", err)
	}

	parent := filepath.Dir(genDir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return fmt.Errorf("cannot create the generation directory: %v", err)
	}
	tmp, err := os.MkdirTemp(parent, "."+filepath.Base(genDir)+".new-")
	if err != nil {
		return fmt.Errorf("cannot create the generation directory: %v", err)
	}
	defer os.RemoveAll(tmp) // only left behind if something failed
	if err := os.Chmod(tmp, 0o755); err != nil {
		return fmt.Errorf("cannot create the generation directory: %v", err)
	}

	files := map[string][]byte{"go.mod": GoMod(), "main.go": mainSrc}
	for name, data := range rt {
		files[filepath.Join("rt", name)] = data
	}
	if err := os.Mkdir(filepath.Join(tmp, "rt"), 0o755); err != nil {
		return fmt.Errorf("cannot write the generated module: %v", err)
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if err := os.WriteFile(filepath.Join(tmp, name), files[name], 0o644); err != nil {
			return fmt.Errorf("cannot write the generated module: %v", err)
		}
	}

	old := ""
	if exists {
		old = tmp + ".old"
		if err := os.Rename(genDir, old); err != nil {
			return fmt.Errorf("cannot replace the generation directory '%s': %v", genDir, err)
		}
	}
	if err := os.Rename(tmp, genDir); err != nil {
		if old != "" {
			os.Rename(old, genDir) // put the previous module back
		}
		return fmt.Errorf("cannot move the generated module into '%s': %v", genDir, err)
	}
	if old != "" {
		os.RemoveAll(old)
	}
	return nil
}

// checkGenDir reports whether genDir exists, and an error if it exists but
// is not something WriteModule may replace: a non-directory, or a non-empty
// directory without a generated go.mod.
func checkGenDir(genDir string) (exists bool, err error) {
	info, err := os.Stat(genDir)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("cannot use the generation directory: %v", err)
	}
	if !info.IsDir() {
		return false, fmt.Errorf("the generation directory '%s' exists and is not a directory", genDir)
	}
	entries, err := os.ReadDir(genDir)
	if err != nil {
		return false, fmt.Errorf("cannot use the generation directory: %v", err)
	}
	if len(entries) == 0 || isGenerated(filepath.Join(genDir, "go.mod")) {
		return true, nil
	}
	return false, fmt.Errorf("the generation directory '%s' is not empty and was not written by weasel; refusing to replace it", genDir)
}

// isGenerated reports whether the file at path starts with the
// generated-code header.
func isGenerated(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	line, _ := bufio.NewReader(f).ReadBytes('\n')
	return bytes.Equal(bytes.TrimRight(line, "\r\n"), []byte(generatedHeader))
}
