package names

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// keywords are Go's keywords.
var keywords = set(
	"break", "case", "chan", "const", "continue", "default", "defer", "else",
	"fallthrough", "for", "func", "go", "goto", "if", "import", "interface",
	"map", "package", "range", "return", "select", "struct", "switch", "type",
	"var",
)

// predeclared are Go's predeclared identifiers (the universe scope).
var predeclared = set(
	// types
	"any", "bool", "byte", "comparable", "complex64", "complex128", "error",
	"float32", "float64", "int", "int8", "int16", "int32", "int64", "rune",
	"string", "uint", "uint8", "uint16", "uint32", "uint64", "uintptr",
	// constants and the zero value
	"true", "false", "iota", "nil",
	// functions
	"append", "cap", "clear", "close", "complex", "copy", "delete", "imag",
	"len", "make", "max", "min", "new", "panic", "print", "println", "real",
	"recover",
)

// generated are the names that generated code relies on: the runtime
// package's identifier, the entry point, package initializers, and the blank
// identifier.
var generated = set("rt", "main", "init", "_")

func set(names ...string) map[string]bool {
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	return m
}

// Reserved reports whether the Go identifier name is a Go keyword, a
// predeclared identifier, or a name that generated code relies on (rt, main,
// init, _), so that Base escapes it.
func Reserved(name string) bool {
	return keywords[name] || predeclared[name] || generated[name]
}

// Base returns the Go identifier for the TypeScript identifier tsName before
// collisions are resolved (see the package documentation):
//
//   - every rune that a Go identifier cannot hold at its place, such as '$',
//     becomes _xHH_, with HH the rune's code point in lower-case hex;
//   - an exported name gets an upper-case first letter (sum → Sum), or the
//     prefix X if its first rune has no upper case (_id → X_id);
//   - any other name keeps its spelling, except that a reserved one (see
//     Reserved) gets the suffix _ (len → len_, _ → __).
//
// The result is always a valid, non-blank Go identifier that is not a
// keyword.
func Base(tsName string, exported bool) string {
	name := sanitize(tsName)
	if exported {
		return capitalize(name)
	}
	if Reserved(name) {
		return name + "_"
	}
	return name
}

// sanitize replaces each rune that Go does not allow at its place in an
// identifier with _xHH_. Go allows letters and '_' anywhere, and decimal
// digits after the first rune. An empty name becomes _ (and so __ unless
// exported).
func sanitize(name string) string {
	if name == "" {
		return "_"
	}
	var b strings.Builder
	first := true
	for _, r := range name {
		if unicode.IsLetter(r) || r == '_' || (!first && unicode.IsDigit(r)) {
			b.WriteRune(r)
		} else {
			fmt.Fprintf(&b, "_x%02x_", r)
		}
		first = false
	}
	return b.String()
}

// capitalize makes name exported: an upper-case first letter, or the prefix X
// if the first rune has none.
func capitalize(name string) string {
	r, size := utf8.DecodeRuneInString(name)
	if unicode.IsUpper(r) {
		return name
	}
	if up := unicode.ToUpper(r); up != r && unicode.IsUpper(up) {
		return string(up) + name[size:]
	}
	return "X" + name
}

// owner records which TypeScript name a Go name in a Scope stands for.
// Names taken by Reserve and Fresh have no TypeScript name.
type owner struct {
	tsName   string
	compiler bool // taken by Reserve or Fresh
}

// Scope maps the TypeScript names declared in one scope (the package, a
// function, a block) to Go names that are unique in the Go scope and do not
// capture names from the enclosing scopes. Its results depend only on the
// sequence of calls, never on map iteration order.
type Scope struct {
	parent *Scope
	byTS   map[string]string // TypeScript name → Go name, declared here
	used   map[string]owner  // Go name → its owner, declared here
}

// NewScope returns a scope nested in parent, or the package scope if parent
// is nil.
func NewScope(parent *Scope) *Scope {
	return &Scope{parent: parent, byTS: map[string]string{}, used: map[string]owner{}}
}

// Parent returns the enclosing scope, or nil for the package scope.
func (s *Scope) Parent() *Scope { return s.parent }

// Declare declares the TypeScript name tsName in s and returns its Go name.
// exported says whether the declaration is an exported top-level
// declaration. Declaring a name again in the same scope returns the Go name
// it already has.
//
// The Go name is Base(tsName, exported), with the suffix _2, _3, … (or 2, 3,
// … after a trailing _) if that is taken: by another declaration of s, by
// Reserve or Fresh in s or an enclosing scope, or by a different TypeScript
// name in an enclosing scope, which the new name would otherwise shadow.
// Shadowing the same TypeScript name is allowed, since TypeScript shadows it
// too.
//
// Declare every name of a scope before declaring names in its nested scopes,
// as JavaScript's block scoping and hoisting see them: a name declared later
// in an enclosing scope is not checked against the nested scopes.
func (s *Scope) Declare(tsName string, exported bool) string {
	if goName, ok := s.byTS[tsName]; ok {
		return goName
	}
	goName := s.unique(Base(tsName, exported), owner{tsName: tsName})
	s.byTS[tsName] = goName
	return goName
}

// Lookup returns the Go name of the TypeScript name tsName as declared in s or
// the nearest enclosing scope that declares it.
func (s *Scope) Lookup(tsName string) (string, bool) {
	for sc := s; sc != nil; sc = sc.parent {
		if goName, ok := sc.byTS[tsName]; ok {
			return goName, true
		}
	}
	return "", false
}

// Reserve takes the Go name goName in s for the compiler, such as the name of
// an imported package, so that no declaration in s or its nested scopes gets
// it. It does nothing if s already holds goName.
func (s *Scope) Reserve(goName string) {
	if _, ok := s.used[goName]; !ok {
		s.used[goName] = owner{compiler: true}
	}
}

// Fresh returns a new Go name for a compiler temporary in s, based on base
// (escaped as Base escapes a name that is not exported), that no name in s or
// an enclosing scope has, and takes it.
func (s *Scope) Fresh(base string) string {
	return s.unique(Base(base, false), owner{compiler: true})
}

// unique returns candidate, or candidate with the first numeric suffix that
// is free for o, and records it in s.
func (s *Scope) unique(candidate string, o owner) string {
	name := candidate
	sep := "_"
	if strings.HasSuffix(candidate, "_") {
		sep = ""
	}
	for n := 2; s.taken(name, o); n++ {
		name = candidate + sep + strconv.Itoa(n)
	}
	s.used[name] = o
	return name
}

// Taken reports whether the Go name goName is taken in s or an enclosing
// scope: declared, reserved or fresh.
func (s *Scope) Taken(goName string) bool {
	for sc := s; sc != nil; sc = sc.parent {
		if _, ok := sc.used[goName]; ok {
			return true
		}
	}
	return false
}

// taken reports whether goName is unavailable to o in s.
func (s *Scope) taken(goName string, o owner) bool {
	if _, ok := s.used[goName]; ok {
		return true
	}
	for sc := s.parent; sc != nil; sc = sc.parent {
		if prev, ok := sc.used[goName]; ok && (prev.compiler || o.compiler || prev.tsName != o.tsName) {
			return true
		}
	}
	return false
}
