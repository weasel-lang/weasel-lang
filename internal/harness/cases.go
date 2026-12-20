package harness

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
)

// StandardTSConfig is the tsconfig.json a single-file case is compiled with.
// It sets the options the subset requires, and makes tsc emit modern ES
// module JavaScript, so that the reference run sees the program as written:
// no downlevelling, and `export` kept (the case's package.json declares ES
// modules to Node.js).
const StandardTSConfig = `{
    "compilerOptions": {
        "strict": true,
        "exactOptionalPropertyTypes": true,
        "noUncheckedIndexedAccess": true,
        "target": "esnext",
        "module": "esnext"
    }
}
`

// packageJSON is written to a case's project directory, unless the case has
// its own, so that Node.js loads the emitted .js files as ES modules.
const packageJSON = `{"type": "module"}` + "\n"

// Case is a test program: a single weasel source file or a directory.
type Case struct {
	// Name is the file name without .wsl.ts, or the directory name. It
	// names the subtest.
	Name string
	// Path is the path of the .wsl.ts file or the directory.
	Path string
	// Dir reports whether the case is a directory, which holds its own
	// tsconfig.json and source files.
	Dir bool
}

// Cases returns the cases in dir, ordered by name: each name.wsl.ts file
// and each subdirectory. Other files, such as golden files and .d.ts files,
// and names starting with "." or "_" are ignored. It is an error for dir not
// to exist, and for it to hold a TypeScript file name.ts that is neither a
// weasel source file nor a declaration file: weasel source files end in
// .wsl.ts (WSL-A-0006), and such a file would otherwise be skipped without
// a word.
func Cases(dir string) ([]Case, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("reading the cases: %w", err)
	}
	var cases []Case
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
			continue
		}
		path := filepath.Join(dir, name)
		switch {
		case e.IsDir():
			cases = append(cases, Case{Name: name, Path: path, Dir: true})
		case strings.HasSuffix(name, tsc.SourceSuffix):
			cases = append(cases, Case{Name: strings.TrimSuffix(name, tsc.SourceSuffix), Path: path})
		case strings.HasSuffix(name, ".ts") && !strings.HasSuffix(name, ".d.ts"):
			return nil, fmt.Errorf("%s is not a case: weasel source files end in %s; rename it to %s",
				path, tsc.SourceSuffix, strings.TrimSuffix(name, ".ts")+tsc.SourceSuffix)
		}
	}
	slices.SortFunc(cases, func(a, b Case) int { return strings.Compare(a.Name, b.Name) })
	for i := 1; i < len(cases); i++ {
		if cases[i].Name == cases[i-1].Name {
			return nil, fmt.Errorf("two cases named %q in %s: %s and %s", cases[i].Name, dir, cases[i-1].Path, cases[i].Path)
		}
	}
	return cases, nil
}

// Prepare copies the case into workDir/Name, the case's project directory,
// and returns that directory's absolute path, with symbolic links resolved
// so that it matches the paths tsc reports. A single-file case gets
// StandardTSConfig; a directory case keeps its own tsconfig.json. Either gets
// a package.json declaring ES modules unless it has one.
func (c Case) Prepare(workDir string) (string, error) {
	root, err := filepath.Abs(workDir)
	if err == nil {
		root, err = filepath.EvalSymlinks(root)
	}
	if err != nil {
		return "", fmt.Errorf("preparing case %s: %w", c.Name, err)
	}
	project := filepath.Join(root, c.Name)
	if err := os.MkdirAll(project, 0o755); err != nil {
		return "", fmt.Errorf("preparing case %s: %w", c.Name, err)
	}
	if c.Dir {
		err = copyTree(c.Path, project)
	} else {
		var src []byte
		src, err = os.ReadFile(c.Path)
		if err == nil {
			err = writeFiles(project, map[string]string{
				filepath.Base(c.Path): string(src),
				"tsconfig.json":       StandardTSConfig,
			})
		}
	}
	if err == nil {
		if _, serr := os.Stat(filepath.Join(project, "package.json")); errors.Is(serr, fs.ErrNotExist) {
			err = writeFiles(project, map[string]string{"package.json": packageJSON})
		}
	}
	if err != nil {
		return "", fmt.Errorf("preparing case %s: %w", c.Name, err)
	}
	return project, nil
}

func writeFiles(dir string, files map[string]string) error {
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// copyTree copies the regular files and directories under src into dst.
func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		switch {
		case d.IsDir():
			return os.MkdirAll(target, 0o755)
		case d.Type().IsRegular():
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			return os.WriteFile(target, data, 0o644)
		}
		return fmt.Errorf("%s is neither a file nor a directory", path)
	})
}
