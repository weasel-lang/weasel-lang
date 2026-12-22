package subset

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Validate checks every user source file of p against the subset and returns
// a diagnostic for each violation, sorted by file and position. It must only
// be called on a program that tsc reported no errors for: the checker's
// answers about a program with errors cannot be relied on.
func Validate(p *tsc.Program) []diag.Diagnostic {
	v := &validator{
		c:            p.Checker(),
		m:            typemap.New(p.Checker()),
		defineFields: p.UseDefineForClassFields(),
		safeFrom:     map[*ast.Node]int{},
		unassigned:   map[*ast.Node][]string{},
	}
	v.collectSubclasses(p.UserFiles())
	v.files = p.UserFiles()
	v.collectLiterals(p.UserFiles())
	for _, f := range p.UserFiles() {
		v.walkChildren(f.AsNode())
	}
	slices.SortStableFunc(v.diags, func(a, b diag.Diagnostic) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Col, b.Col))
	})
	return v.diags
}

// validator walks the syntax tree and collects diagnostics.
type validator struct {
	c     *tsc.Checker
	m     *typemap.Mapper
	diags []diag.Diagnostic
	// deferred counts the places where a problem was left unreported
	// because it is reported elsewhere, such as a reference to a type that
	// the program declares (the declaration is rejected). Like a
	// diagnostic, it stops dependent checks (see mark and since).
	deferred int
	// denials counts the diagnostics of deny rules.
	denials int
	// defineFields reports that the program's class fields have
	// JavaScript's semantics (see tsc.Program.UseDefineForClassFields).
	defineFields bool
	// safeFrom and unassigned hold, for each constructor, where in its
	// body the new object has all its fields, and the fields it must
	// assign before (see constructorSafety).
	safeFrom   map[*ast.Node]int
	unassigned map[*ast.Node][]string
	// subclasses holds, for each class of the program, the classes that
	// extend it directly (see collectSubclasses).
	subclasses map[tsc.Symbol][]tsc.Symbol
	// classes holds the program's classes, and literals its object
	// literals whose type is a behavioural interface (see
	// collectLiterals).
	classes  []tsc.Symbol
	literals []ifaceLiteral
	// files are the program's files; writes holds the properties it
	// assigns through behavioural interfaces, with the interfaces (see
	// assignedThrough).
	files  []*ast.SourceFile
	writes map[string][]tsc.Type
	// unusedParam is the callback parameter that parameter accepts
	// whatever its type (see arrayFromLength).
	unusedParam *ast.Node
	// contextResult is the arrow function whose result function accepts as a
	// never[] ('() => []'), because it is lowered with the result type of
	// its context (see arrayFrom).
	contextResult *ast.Node
}

// walk validates n and, unless it is rejected, its subtree. Deny rules come
// first, so that their specific diagnostic wins over "not supported yet";
// then the allow-list.
func (v *validator) walk(n *ast.Node) {
	if n == nil {
		return
	}
	if v.deny(n) {
		return
	}
	e, ok := allowList[n.Kind]
	if !ok {
		v.unsupported(n)
		return
	}
	if e.check != nil && !e.check(v, n) {
		return
	}
	v.walkChildren(n)
}

// walkChildren walks each child of n, in source order.
func (v *validator) walkChildren(n *ast.Node) {
	n.ForEachChild(func(c *ast.Node) bool {
		v.walk(c)
		return false
	})
}

// walkAll walks each of nodes.
func (v *validator) walkAll(nodes []*ast.Node) {
	for _, n := range nodes {
		v.walk(n)
	}
}

// mark returns a mark for since.
func (v *validator) mark() int { return len(v.diags) + v.deferred }

// since reports whether anything was reported (or deferred) since mark m.
func (v *validator) since(m int) bool { return v.mark() > m }

// report adds a diagnostic with code at n's position.
func (v *validator) report(code diag.Code, n *ast.Node, format string, args ...any) {
	p := tsc.PositionOf(n)
	v.diags = append(v.diags, code.At(p.File, p.Line, p.Col, format, args...))
}

// reject reports n as a construct that is not supported yet (WSL2002) and
// returns false, so that a check can end with it and skip n's subtree.
func (v *validator) reject(n *ast.Node, format string, args ...any) bool {
	v.report(diag.UnsupportedSyntax, n, format, args...)
	return false
}

// unsupported reports a node whose kind is not on the allow-list.
func (v *validator) unsupported(n *ast.Node) {
	code := diag.UnsupportedSyntax
	if ast.IsTypeNode(n) {
		code = diag.UnsupportedType
	}
	v.report(code, n, "%s.", unsupportedMessage(n.Kind))
}

// --- Checker helpers ---

// typeOf returns the type of an expression, narrowed at its location.
func (v *validator) typeOf(n *ast.Node) tsc.Type { return v.c.TypeAtLocation(n) }

// str renders t as tsc does.
func (v *validator) str(t tsc.Type) string { return v.c.TypeToString(t) }

// baseKind returns the kind of t with literal types widened to their
// primitive: number for 1 or 1 | 2, boolean for true.
func (v *validator) baseKind(t tsc.Type) tsc.TypeKind {
	return v.c.BaseTypeOfLiteralType(t).Kind()
}

func (v *validator) isNumber(t tsc.Type) bool  { return v.baseKind(t) == tsc.KindNumber }
func (v *validator) isString(t tsc.Type) bool  { return v.baseKind(t) == tsc.KindString }
func (v *validator) isBoolean(t tsc.Type) bool { return v.baseKind(t) == tsc.KindBoolean }

// isPrimitive reports whether t is number, string or boolean, or a literal
// type or union of literals of one of them.
func (v *validator) isPrimitive(t tsc.Type) bool {
	return v.isNumber(t) || v.isString(t) || v.isBoolean(t)
}

// isMixed reports whether t is a mixed union of primitives (string | number,
// with null or undefined too, …), a Go any.
func (v *validator) isMixed(t tsc.Type) bool {
	r, err := v.m.ValueOf(t)
	return err == nil && r.Kind() == typemap.KindMixed
}

// isPrintable reports whether console.log prints a value of type t as the
// runtime does: a type whose representation is a primitive, null or
// undefined, one of these that may be null or undefined, an array of
// printable elements, a map or a set of printable keys and values, a dictionary of printable
// values, or an object (a data shape, or a class instance,
// whose private fields are not printed) of printable properties, either of
// which may be null or undefined itself. A function or an error
// inside an object is not printable: Node.js prints a function's name and
// an error's stack. A value of a class may be an object of any of its
// subclasses, which prints with its own fields.
func (v *validator) isPrintable(t tsc.Type) bool {
	r, err := v.m.ValueOf(t)
	return err == nil && v.inspectableRep(r, map[any]bool{})
}

// maskable reports whether the runtime can be told which of the absent
// values in a value of representation r are null (see typemap.Rep.NullMask).
func maskable(r typemap.Rep) bool {
	_, ok := r.NullMask()
	return ok
}

// inspectableRep reports whether r is printable (see isPrintable); seen
// holds the shapes and classes being checked, which a recursive shape
// meets again.
func (v *validator) inspectableRep(r typemap.Rep, seen map[any]bool) bool {
	switch r.Kind() {
	case typemap.KindOpt, typemap.KindNullish, typemap.KindArray, typemap.KindMap, typemap.KindSet, typemap.KindDict:
		for _, e := range r.Elems() {
			if !v.inspectableRep(e, seen) {
				return false
			}
		}
		return maskable(r)
	case typemap.KindStruct:
		s := r.Shape()
		if seen[s] {
			return true
		}
		seen[s] = true
		for _, f := range s.Fields() {
			if !v.inspectableRep(f.Rep, seen) {
				return false
			}
		}
		return true
	case typemap.KindTuple:
		s := r.Tuple()
		if seen[s] {
			return true
		}
		seen[s] = true
		for _, f := range s.Fields() {
			if !v.inspectableRep(f.Rep, seen) {
				return false
			}
		}
		return true
	case typemap.KindClass:
		c := r.Class()
		if c.IsError() {
			// Node.js prints an error with its stack trace.
			return false
		}
		if seen[c] {
			return true
		}
		seen[c] = true
		for _, f := range c.Fields() {
			if !f.Hidden && !v.inspectableRep(f.Rep, seen) {
				return false
			}
		}
		for _, d := range v.subclasses[c.Symbol()] {
			if dr, err := v.m.Of(v.c.DeclaredTypeOfSymbol(d)); err == nil && !v.inspectableRep(dr, seen) {
				return false
			}
		}
		return true
	case typemap.KindIface:
		return v.ifacePrintable(r.Iface(), seen) == ""
	case typemap.KindUnion:
		for _, m := range r.Union().Members() {
			if !v.inspectableRep(m, seen) {
				return false
			}
		}
		return true
	}
	return printableRep(r)
}

// printableRep reports whether r is a primitive, null or undefined, or an
// optional value, array or tuple of these: a value that String() converts as
// the runtime does. (A recursive tuple is not: it may hold itself.)
func printableRep(r typemap.Rep) bool {
	switch r.Kind() {
	case typemap.KindFloat64, typemap.KindString, typemap.KindBool, typemap.KindMixed,
		typemap.KindUndefined, typemap.KindNull, typemap.KindNullOrUndefined:
		return true
	case typemap.KindOpt, typemap.KindNullish, typemap.KindArray:
		return printableRep(r.Elem())
	case typemap.KindTuple:
		if r.Tuple().Recursive() {
			return false
		}
		for _, f := range r.Tuple().Fields() {
			if !printableRep(f.Rep) {
				return false
			}
		}
		return true
	}
	return false
}

// anyIn reports whether any of ts is the type any or unknown, and if so
// counts a deferred problem. A value of type any comes from a declaration or
// a library call that is reported itself (the deny rule for any, or "not
// supported yet"). A value of type unknown comes from a catch binding,
// whose reference is reported where it is used as anything but the operand
// of instanceof or throw (catchBindingReference), or from a declaration of
// that type, which is reported itself. So the operand-type checks skip
// both rather than report the same problem again.
func (v *validator) anyIn(ts ...tsc.Type) bool {
	for _, t := range ts {
		if k := t.Kind(); k == tsc.KindAny || k == tsc.KindUnknown {
			v.deferred++
			return true
		}
	}
	return false
}

// isArray reports whether t is T[], readonly T[] or Array<T>.
func (v *validator) isArray(t tsc.Type) bool { return v.c.IsArrayType(t) }

// isFunction reports whether t is a type with call signatures.
func (v *validator) isFunction(t tsc.Type) bool { return len(v.c.CallSignatures(t)) > 0 }

// mappable reports whether the type mapping has a representation for the
// value type t.
func (v *validator) mappable(t tsc.Type) bool {
	_, err := v.m.ValueOf(t)
	return err == nil
}

// isLibrary reports whether a symbol comes from the TypeScript library (or
// another declaration file) rather than from the program's own source: all
// its declarations are in declaration files, or it has none (as the
// intrinsic undefined and arguments).
func isLibrary(s tsc.Symbol) bool {
	for _, d := range s.Declarations() {
		if f := ast.GetSourceFileOfNode(d); f != nil && !f.IsDeclarationFile {
			return false
		}
	}
	return true
}

// global returns the name of the library global that n refers to, if n is an
// identifier that refers to one (such as console, Math or eval).
func (v *validator) global(n *ast.Node) (string, bool) {
	if n == nil || !ast.IsIdentifier(n) || ast.IsDeclarationName(n) {
		return "", false
	}
	s := v.c.SymbolAtLocation(n)
	if s.IsZero() || !isLibrary(s) {
		return "", false
	}
	return n.Text(), true
}

// --- Syntax helpers ---

// parentSkippingParens returns n's parent, skipping parentheses, together
// with the child of that parent that contains n.
func parentSkippingParens(n *ast.Node) (parent, child *ast.Node) {
	child = n
	parent = n.Parent
	for parent != nil && parent.Kind == ast.KindParenthesizedExpression {
		child = parent
		parent = parent.Parent
	}
	return parent, child
}

// isCallee reports whether n is the function expression of a call.
func isCallee(n *ast.Node) bool {
	p := n.Parent
	return p != nil && p.Kind == ast.KindCallExpression && p.Expression() == n
}

// isWriteTarget reports whether n is assigned to: the left operand of an
// assignment or compound assignment, or the operand of ++ or --.
func isWriteTarget(n *ast.Node) bool {
	p, c := parentSkippingParens(n)
	if p == nil {
		return false
	}
	switch p.Kind {
	case ast.KindBinaryExpression:
		b := p.AsBinaryExpression()
		return b.Left == c && ast.IsAssignmentOperator(b.OperatorToken.Kind)
	case ast.KindPrefixUnaryExpression:
		op := p.AsPrefixUnaryExpression().Operator
		return op == ast.KindPlusPlusToken || op == ast.KindMinusMinusToken
	case ast.KindPostfixUnaryExpression:
		return true
	}
	return false
}

// describe returns a short description of a declaration's name for
// messages, such as "variable 'x'".
func describe(kind string, name *ast.Node) string {
	if name != nil && ast.IsIdentifier(name) {
		return fmt.Sprintf("%s '%s'", kind, name.Text())
	}
	return kind
}
