package diag

import (
	"fmt"
	"path/filepath"
	"strings"
)

// Category is the severity of a diagnostic. The names match tsc's.
type Category int

// The diagnostic categories, as tsc defines them.
const (
	Error Category = iota
	Warning
	Suggestion
	Message
)

// String returns the category's name as tsc prints it: "error", "warning",
// "suggestion" or "message".
func (c Category) String() string {
	switch c {
	case Error:
		return "error"
	case Warning:
		return "warning"
	case Suggestion:
		return "suggestion"
	case Message:
		return "message"
	}
	return fmt.Sprintf("Category(%d)", int(c))
}

// Diagnostic is one message about the user's program, from tsc or from
// weasel-ts.
//
// A diagnostic without a location (global and some option diagnostics) has an
// empty File, and Line and Col are 0.
type Diagnostic struct {
	// File is the path of the file the diagnostic is in, with '/' separators,
	// or "" if it has no location. Paths from the tsc adapter are absolute;
	// use RelativeTo to shorten them for display.
	File string
	// Line is the 1-based line number.
	Line int
	// Col is the 1-based column, counted in UTF-16 code units as tsc does.
	Col int
	// Code is the diagnostic code with its prefix, such as "TS2322" or
	// "WSL1001".
	Code string
	// Category is the severity.
	Category Category
	// Message is the message text. A message that tsc builds from a chain of
	// messages spans several lines: each continuation line starts with two
	// spaces per level of nesting, exactly as tsc prints it.
	Message string
}

// HasLocation reports whether the diagnostic points at a file.
func (d Diagnostic) HasLocation() bool { return d.File != "" }

// IsError reports whether the diagnostic is in the Error category.
func (d Diagnostic) IsError() bool { return d.Category == Error }

// IsInternal reports whether the diagnostic reports an internal error: a
// WSL9xxx code, which means a bug or a missing piece in weasel-ts rather than
// a problem in the user's program.
func (d Diagnostic) IsInternal() bool { return strings.HasPrefix(d.Code, "WSL9") }

// RelativeTo returns a copy of d whose File is relative to dir (with '/'
// separators), as tsc shows file names relative to the current directory. If
// File has no relative form from dir, or is empty, d is returned unchanged.
func (d Diagnostic) RelativeTo(dir string) Diagnostic {
	if d.File == "" {
		return d
	}
	rel, err := filepath.Rel(filepath.FromSlash(dir), filepath.FromSlash(d.File))
	if err != nil {
		return d
	}
	d.File = filepath.ToSlash(rel)
	return d
}

// String formats d as Format does.
func (d Diagnostic) String() string { return Format(d) }

// Format formats a diagnostic the way tsc does with --pretty false, without
// a trailing newline:
//
//	file(line,col): error CODE: message
//	error CODE: message                  (no location)
func Format(d Diagnostic) string {
	var b strings.Builder
	if d.File != "" {
		fmt.Fprintf(&b, "%s(%d,%d): ", d.File, d.Line, d.Col)
	}
	fmt.Fprintf(&b, "%s %s: %s", d.Category, d.Code, d.Message)
	return b.String()
}

// FormatAll formats each diagnostic with Format and ends each with a newline,
// which is tsc's output for a list of diagnostics.
func FormatAll(ds []Diagnostic) string {
	var b strings.Builder
	for _, d := range ds {
		b.WriteString(Format(d))
		b.WriteByte('\n')
	}
	return b.String()
}

// HasInternal reports whether any diagnostic in ds is an internal error
// (see Diagnostic.IsInternal).
func HasInternal(ds []Diagnostic) bool {
	for _, d := range ds {
		if d.IsInternal() {
			return true
		}
	}
	return false
}

// HasErrors reports whether any diagnostic in ds is an error.
func HasErrors(ds []Diagnostic) bool {
	for _, d := range ds {
		if d.IsError() {
			return true
		}
	}
	return false
}
