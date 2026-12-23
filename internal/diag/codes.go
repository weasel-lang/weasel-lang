package diag

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Code is a registered weasel-ts diagnostic code.
type Code struct {
	// ID is the code as printed, such as "WSL1001".
	ID string
	// Description says what the code means, for documentation and for the
	// rejection tests. It is not the message of a particular diagnostic,
	// which usually names the construct or option involved.
	Description string
}

// The registered codes. See the package documentation for the numbering
// scheme. Add new codes here, in numeric order.
var (
	// RequiredOption: a compiler option the subset depends on is not
	// enabled. The message names the option.
	RequiredOption = register("WSL1001", "A compiler option that weasel-ts requires is not enabled.")

	// MultipleSourceFiles: the program has more than one user source file.
	// Multi-module programs are not supported yet.
	MultipleSourceFiles = register("WSL1002", "The program has more than one source file; only single-file programs are supported.")

	// InvalidProjectPath: the path given for the tsconfig.json cannot be
	// resolved to a file path.
	InvalidProjectPath = register("WSL1003", "The project path cannot be resolved.")

	// OutputUnusable: the generation directory or the executable cannot be
	// written, or the go command cannot be run. The message says which and
	// why. This is a problem with the environment or the command line, not a
	// bug in weasel-ts.
	OutputUnusable = register("WSL1004", "The generation directory or output cannot be written, or the go command cannot be run.")

	// NotWeaselSource: a file of the project, such as a root file from the
	// tsconfig's "files" or "include", is not a weasel source file. weasel
	// source files end in '.wsl.ts' (WSL-A-0006); a file of the project that
	// does not (main.ts, a .js file) is rejected, and so is a declaration
	// file of the project (.d.ts, .wsl.d.ts), which weasel programs do not
	// support yet. Declaration files of the standard library and of
	// node_modules (@types) are not affected. The diagnostic is at the start
	// of the file, and the message names it.
	NotWeaselSource = register("WSL1005", "A file of the program is not a weasel source file: weasel source files end in '.wsl.ts'.")

	// UnsupportedType: a type that has no Go representation yet (see
	// internal/typemap and WSL-A-0003). The diagnostic points at the use
	// site, and the message names the TypeScript type as tsc writes it.
	//
	// WSL2001 is the first code of the subset range. The subset validator
	// (WSL-T-0006) continues the WSL2xxx numbering after it.
	UnsupportedType = register("WSL2001", "A type is not supported yet: it has no Go representation in weasel-ts.")

	// UnsupportedSyntax: a construct outside the subset's allow-list (see
	// internal/subset), such as a class declaration, a 'var' declaration, a
	// bitwise operator, or an operator applied to operand types the subset
	// does not support. The message names the construct.
	UnsupportedSyntax = register("WSL2002", "A language construct is not supported yet: it is outside the subset weasel-ts compiles.")

	// UnsupportedLibrary: a global or member of the TypeScript standard
	// library that the subset does not support, such as Math.floor,
	// "s".toUpperCase() or parseInt. The message names it.
	UnsupportedLibrary = register("WSL2003", "A standard library global or member is not supported yet.")

	// The deny rules: constructs that never belong in the subset, whatever
	// the lowering supports (WSL-V-0001 "Reject rather than guess",
	// WSL-A-0003 "Rejected in the MVP"). Each message suggests a rewrite.

	// AnyType: the type any, written or inferred (as for the result of
	// JSON.parse).
	AnyType = register("WSL2004", "The type 'any' is not allowed, written or inferred.")

	// Eval: a call of, or reference to, the global eval.
	Eval = register("WSL2005", "Calls to 'eval' are not allowed.")

	// FunctionConstructor: new Function(...), Function(...), or a reference
	// to the global Function.
	FunctionConstructor = register("WSL2006", "The 'Function' constructor is not allowed.")

	// TypeAssertion: an 'as T' or '<T>x' type assertion other than 'as
	// const'.
	TypeAssertion = register("WSL2007", "Type assertions other than 'as const' are not allowed.")

	// NonNullAssertion: a non-null assertion x!.
	NonNullAssertion = register("WSL2008", "Non-null assertions are not allowed.")

	// LooseEquality: '==' or '!=' other than between operands of the same
	// primitive type.
	LooseEquality = register("WSL2009", "'==' and '!=' are not allowed except between operands of the same primitive type.")

	// StaleNarrowing: a variable used as the type that a test or an
	// assignment has narrowed it to, after a call that may have assigned it.
	StaleNarrowing = register("WSL2010", "A narrowed variable that a call may have changed cannot be used as its narrowed type.")

	// Internal: a bug in weasel-ts or an unexpected failure inside the
	// TypeScript compiler.
	Internal = register("WSL9001", "Internal compiler error.")

	// SelfCheck: the generated Go code failed the emitter's go/types
	// self-check. The diagnostic points at the TypeScript position that the
	// faulty Go code was generated from, where one is known.
	SelfCheck = register("WSL9002", "Internal compiler error: the generated Go code does not type-check.")

	// GoBuild: go build failed on a generated module that passed the
	// self-check. The message carries the go command's output.
	GoBuild = register("WSL9003", "Internal compiler error: go build failed on the generated Go module.")

	// NotImplemented: a compiler stage that the program needs does not exist
	// yet.
	NotImplemented = register("WSL9004", "A compiler stage that the program needs is not implemented yet.")
)

var (
	registry = map[string]Code{}
	codeID   = regexp.MustCompile(`^WSL[1-9][0-9]{3}$`)
)

// register adds a code to the registry. It panics on a malformed or
// duplicate ID, so a mistake fails every test at package initialization.
func register(id, description string) Code {
	if !codeID.MatchString(id) {
		panic(fmt.Sprintf("diag: malformed code %q", id))
	}
	if _, dup := registry[id]; dup {
		panic(fmt.Sprintf("diag: code %s registered twice", id))
	}
	c := Code{ID: id, Description: description}
	registry[id] = c
	return c
}

// Lookup returns the registered code with the given ID.
func Lookup(id string) (Code, bool) {
	c, ok := registry[id]
	return c, ok
}

// Codes returns every registered code, ordered by ID.
func Codes() []Code {
	cs := make([]Code, 0, len(registry))
	for _, c := range registry {
		cs = append(cs, c)
	}
	slices.SortFunc(cs, func(a, b Code) int { return strings.Compare(a.ID, b.ID) })
	return cs
}

// At returns an error diagnostic with this code at a 1-based line and UTF-16
// column of file.
func (c Code) At(file string, line, col int, format string, args ...any) Diagnostic {
	return Diagnostic{
		File:     file,
		Line:     line,
		Col:      col,
		Code:     c.ID,
		Category: Error,
		Message:  fmt.Sprintf(format, args...),
	}
}

// Global returns an error diagnostic with this code and no location.
func (c Code) Global(format string, args ...any) Diagnostic {
	return Diagnostic{Code: c.ID, Category: Error, Message: fmt.Sprintf(format, args...)}
}
