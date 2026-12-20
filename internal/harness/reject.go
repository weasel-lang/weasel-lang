package harness

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/driver"
)

// Expectation is a diagnostic that a rejection case declares, with a
// comment of its own line:
//
//	// @expect WSL1001
//	// @expect TS2322 @line 3
//
// Without @line, the diagnostic may be anywhere, or have no location. With
// @line N, it must be at line N of the file that holds the comment. Comments
// are read from the case's .ts files (its .wsl.ts files, and any other, such
// as the untagged file of a WSL1005 case) and its tsconfig.json (which allows
// comments), so a diagnostic about a compiler option is declared, with its
// line, in the tsconfig.json of a directory case.
type Expectation struct {
	// Code is the diagnostic code, such as "WSL1001" or "TS2322".
	Code string
	// File is the file the comment is in, relative to the case's project
	// directory, with '/' separators.
	File string
	// Line is the line the diagnostic must be at, in File; 0 means any
	// location.
	Line int
	// DeclaredAt is the line of the comment in File.
	DeclaredAt int
}

func (e Expectation) String() string {
	if e.Line == 0 {
		return fmt.Sprintf("%s anywhere (declared at %s:%d)", e.Code, e.File, e.DeclaredAt)
	}
	return fmt.Sprintf("%s at %s line %d (declared at %s:%d)", e.Code, e.File, e.Line, e.File, e.DeclaredAt)
}

var (
	expectComment = regexp.MustCompile(`^//\s*@expect\b(.*)$`)
	expectCode    = regexp.MustCompile(`^(WSL|TS)[0-9]+$`)
)

// ParseExpectations returns the expectations declared in src, the content of
// the file name (relative to the project, with '/' separators). A comment
// that mentions @expect but does not have the form
// "// @expect CODE [@line N]" on a line of its own is an error, so that a
// mistyped expectation cannot be silently ignored.
func ParseExpectations(name string, src []byte) ([]Expectation, error) {
	var exps []Expectation
	n := 0
	for line := range strings.Lines(string(src)) {
		n++
		if !strings.Contains(line, "@expect") {
			continue
		}
		bad := func(why string) error {
			return fmt.Errorf("%s:%d: %s; want a line of its own: // @expect CODE [@line N]", name, n, why)
		}
		m := expectComment.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			return nil, bad("@expect outside a whole-line // comment")
		}
		f := strings.Fields(m[1])
		if len(f) != 1 && len(f) != 3 {
			return nil, bad("malformed @expect comment")
		}
		if !expectCode.MatchString(f[0]) {
			return nil, bad(fmt.Sprintf("%q is not a diagnostic code such as WSL1001 or TS2322", f[0]))
		}
		e := Expectation{Code: f[0], File: name, DeclaredAt: n}
		if len(f) == 3 {
			l, err := strconv.Atoi(f[2])
			if f[1] != "@line" || err != nil || l < 1 {
				return nil, bad("malformed @line")
			}
			e.Line = l
		}
		exps = append(exps, e)
	}
	return exps, nil
}

// readExpectations reads the expectations of every .ts file and every
// tsconfig*.json file in the project directory.
func readExpectations(project string) ([]Expectation, error) {
	var exps []Expectation
	err := filepath.WalkDir(project, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if path != project && (strings.HasPrefix(name, ".") || name == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".ts") && !(strings.HasPrefix(name, "tsconfig") && strings.HasSuffix(name, ".json")) {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(project, path)
		if err != nil {
			return err
		}
		e, err := ParseExpectations(filepath.ToSlash(rel), src)
		exps = append(exps, e...)
		return err
	})
	return exps, err
}

// RunReject runs a rejection case in workDir, a fresh directory: it builds
// the program through the pipeline, as `weasel build` does, and checks that
// exactly the expected diagnostics are reported (each expectation matches
// one diagnostic, and each diagnostic one expectation) and that no
// executable is produced.
func (cfg Config) RunReject(ctx context.Context, c Case, workDir string) (*Result, error) {
	project, err := c.Prepare(workDir)
	if err != nil {
		return nil, err
	}
	res := &Result{Case: c.Name}
	exps, err := readExpectations(project)
	if err != nil {
		res.add(BadCase, "%v", err)
		return res, nil
	}
	if len(exps) == 0 {
		res.add(BadCase, "the case declares no expected diagnostics; add // @expect CODE [@line N] comments")
		return res, nil
	}

	binDir := filepath.Join(filepath.Dir(project), "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return nil, err
	}
	var ds []diag.Diagnostic
	if err := withBuildSlot(ctx, func() {
		_, ds = cfg.Pipeline.Build(ctx, driver.BuildOptions{Project: project, OutputDir: binDir})
	}); err != nil {
		return nil, err
	}
	res.Diagnostics = formatDiagnostics(ds, project)

	if entries, err := os.ReadDir(binDir); err != nil {
		return nil, err
	} else if len(entries) > 0 {
		res.add(ExecutableProduced, "the build wrote %s to the output directory", entries[0].Name())
	}
	rel := make([]diag.Diagnostic, len(ds))
	for i, d := range ds {
		rel[i] = d.RelativeTo(project)
	}
	missing, unexpected := matchExpectations(exps, rel)
	for _, e := range missing {
		res.add(MissingDiagnostic, "%s", e)
	}
	for _, d := range unexpected {
		res.add(UnexpectedDiagnostic, "%s", diag.Format(d))
	}
	return res, nil
}

// matchExpectations pairs expectations with diagnostics (whose file names
// are relative to the project) and returns those of either left over. An
// expectation with a line matches a diagnostic with its code, file and line;
// one without matches any diagnostic with its code. Diagnostics are offered
// to expectations with a line first, as those are the more particular.
func matchExpectations(exps []Expectation, ds []diag.Diagnostic) (missing []Expectation, unexpected []diag.Diagnostic) {
	used := make([]bool, len(exps))
	find := func(d diag.Diagnostic, withLine bool) bool {
		for i, e := range exps {
			if used[i] || e.Code != d.Code || (e.Line != 0) != withLine {
				continue
			}
			if withLine && (e.File != d.File || e.Line != d.Line) {
				continue
			}
			used[i] = true
			return true
		}
		return false
	}
	for _, d := range ds {
		if !find(d, true) && !find(d, false) {
			unexpected = append(unexpected, d)
		}
	}
	for i, e := range exps {
		if !used[i] {
			missing = append(missing, e)
		}
	}
	slices.SortStableFunc(missing, func(a, b Expectation) int { return strings.Compare(a.File, b.File) })
	return missing, unexpected
}
