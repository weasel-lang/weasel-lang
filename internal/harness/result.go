package harness

import (
	"fmt"
	"strings"
	"time"
)

// ProblemKind says what is wrong with a case.
type ProblemKind string

// The kinds of problem the harness reports.
const (
	// BuildFailed: the native compilation reported errors (in a
	// conformance or golden case).
	BuildFailed ProblemKind = "native build failed"
	// ReferenceFailed: the program could not be emitted to JavaScript or
	// run on Node.js, for example because tsc reports errors in it.
	ReferenceFailed ProblemKind = "reference failed"
	// TimedOut: a program ran longer than the timeout and was killed.
	TimedOut ProblemKind = "timed out"
	// Trapped: the native program stopped with a weasel runtime trap.
	Trapped ProblemKind = "runtime trap"
	// StdoutDiffers, StderrDiffers and ExitCodeDiffers: the native program
	// and Node.js disagree.
	StdoutDiffers   ProblemKind = "stdout differs"
	StderrDiffers   ProblemKind = "stderr differs"
	ExitCodeDiffers ProblemKind = "exit code differs"
	// UncaughtDiffers: the native program ended with an uncaught
	// exception, and Node.js's standard error does not report the same
	// error name and message; or Node.js ended with an uncaught exception
	// and the native program did not.
	UncaughtDiffers ProblemKind = "uncaught error differs"
	// MissingDiagnostic: a rejection case's expected diagnostic was not
	// reported.
	MissingDiagnostic ProblemKind = "missing diagnostic"
	// UnexpectedDiagnostic: a rejection case got a diagnostic it does not
	// expect.
	UnexpectedDiagnostic ProblemKind = "unexpected diagnostic"
	// ExecutableProduced: a rejection case compiled to an executable.
	ExecutableProduced ProblemKind = "executable produced"
	// BadCase: the case itself is malformed, such as a rejection case
	// without expectations.
	BadCase ProblemKind = "bad case"
	// VetFailed: go vet reports problems in the generated Go module of a
	// conformance case (with Config.Vet).
	VetFailed ProblemKind = "go vet failed"
	// GoldenDiffers: the generated Go differs from the golden file.
	GoldenDiffers ProblemKind = "golden file differs"
	// GoldenMissing: the golden file does not exist.
	GoldenMissing ProblemKind = "golden file missing"
)

// Problem is one thing wrong with a case.
type Problem struct {
	Kind ProblemKind
	// Detail explains the problem; for a difference, it is a diff. It may
	// span several lines.
	Detail string
}

func (p Problem) String() string {
	if p.Detail == "" {
		return string(p.Kind)
	}
	if strings.Contains(p.Detail, "\n") {
		return string(p.Kind) + ":\n" + indent(p.Detail)
	}
	return string(p.Kind) + ": " + p.Detail
}

// Outcome is what a run of a program did.
type Outcome struct {
	Stdout, Stderr string
	// ExitCode is the exit code, or 128 plus the signal number if the
	// program was killed by a signal, or -1 if it timed out.
	ExitCode int
	// TimedOut reports that the program was killed at the timeout.
	TimedOut bool
	// Duration is how long the program ran.
	Duration time.Duration
}

// Result is the verdict on a case.
type Result struct {
	// Case is the case's name.
	Case string
	// Problems lists what is wrong; none means the case passed.
	Problems []Problem
	// Native and Reference are the runs of a conformance case: the native
	// executable and Node.js. Either is nil if it did not run.
	Native, Reference *Outcome
	// Diagnostics are the native compiler's diagnostics, formatted with
	// file names relative to the case's project directory.
	Diagnostics string
	// Generated is the generated main.go of a golden case.
	Generated []byte
}

// Passed reports whether the case has no problems.
func (r *Result) Passed() bool { return len(r.Problems) == 0 }

// Has reports whether the result has a problem of kind k.
func (r *Result) Has(k ProblemKind) bool {
	for _, p := range r.Problems {
		if p.Kind == k {
			return true
		}
	}
	return false
}

func (r *Result) add(k ProblemKind, format string, args ...any) {
	r.Problems = append(r.Problems, Problem{Kind: k, Detail: fmt.Sprintf(format, args...)})
}

// String reports the result: "ok", or every problem, and then the
// compiler's diagnostics, if any.
func (r *Result) String() string {
	if r.Passed() {
		return r.Case + ": ok"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %d problem(s)\n", r.Case, len(r.Problems))
	for _, p := range r.Problems {
		b.WriteString(p.String())
		if !strings.HasSuffix(p.String(), "\n") {
			b.WriteByte('\n')
		}
	}
	if r.Diagnostics != "" {
		b.WriteString("diagnostics of the native compilation:\n")
		b.WriteString(indent(r.Diagnostics))
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// indent indents every line of s by four spaces.
func indent(s string) string {
	var b strings.Builder
	for line := range strings.Lines(s) {
		b.WriteString("    ")
		b.WriteString(line)
	}
	if !strings.HasSuffix(s, "\n") {
		b.WriteByte('\n')
	}
	return b.String()
}

// maxReportLines is the most lines of a diff or of output that a problem
// shows.
const maxReportLines = 400

// limitLines returns s cut after its first n lines, with a note saying how
// many lines were left out.
func limitLines(s string, n int) string {
	i, lines := 0, 0
	for i < len(s) && lines < n {
		j := strings.IndexByte(s[i:], '\n')
		if j < 0 {
			return s
		}
		i += j + 1
		lines++
	}
	if i >= len(s) {
		return s
	}
	return s[:i] + fmt.Sprintf("... %d more line(s) not shown\n", strings.Count(s[i:], "\n")+boolInt(!strings.HasSuffix(s, "\n")))
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
