package subset

import (
	"fmt"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
)

// Inheritance (WSL-T-0035): a class extends a class that the program
// declares (classDeclaration), its constructor calls super(…) as a
// statement of its own, super.m(…) calls a base class's method and super.x
// reads a base class's getter (superKeyword), and a class's constructor
// does not let a subclass's code see the object before the subclass's
// fields exist (WSL-I-0005 decision E, constructionProblem).
//
// Whether a member may override another (the same kind, the same Go
// representation) is the type mapping's decision (typemap.Class), reported
// at the class declaration.

// collectSubclasses records, for each class that the files declare at
// their top level, the classes that extend it directly.
func (v *validator) collectSubclasses(files []*ast.SourceFile) {
	v.subclasses = map[tsc.Symbol][]tsc.Symbol{}
	for _, f := range files {
		for _, s := range f.Statements.Nodes {
			if s.Kind != ast.KindClassDeclaration || s.Name() == nil {
				continue
			}
			sym := v.c.SymbolAtLocation(s.Name())
			if base, _ := v.c.BaseClass(sym); base.IsClass() && !isLibrary(base) {
				v.subclasses[base] = append(v.subclasses[base], sym)
			}
		}
	}
}

// overriderBelow returns a class that extends cls, directly or not, and
// declares an instance method or accessor named name (not a private name,
// which is each class's own), or the zero Symbol. A redeclared field does
// not count: JavaScript defines it again only after super(…) returns, and
// until then the base's code sees the base's value, as in Go.
func (v *validator) overriderBelow(cls tsc.Symbol, name string) tsc.Symbol {
	for _, d := range v.subclasses[cls] {
		for _, m := range ownMembers(d, name) {
			if m.Kind == ast.KindMethodDeclaration || m.Kind == ast.KindGetAccessor || m.Kind == ast.KindSetAccessor {
				return d
			}
		}
		if o := v.overriderBelow(d, name); !o.IsZero() {
			return o
		}
	}
	return tsc.Symbol{}
}

// ownMembers returns the declarations of the instance members named name
// (as written, "#x" for a private name) of the class declaration of cls: a
// field, a method, or a getter and a setter. A parameter property counts
// as a field.
func ownMembers(cls tsc.Symbol, name string) []*ast.Node {
	decl := cls.ClassDeclaration()
	if decl == nil {
		return nil
	}
	var out []*ast.Node
	for _, m := range decl.Members() {
		if m.Kind == ast.KindConstructor {
			for _, p := range m.Parameters() {
				if ast.IsParameterPropertyDeclaration(p, m) && ast.IsIdentifier(p.Name()) && p.Name().Text() == name {
					out = append(out, p)
				}
			}
			continue
		}
		if n := m.Name(); n != nil && (ast.IsIdentifier(n) || ast.IsPrivateIdentifier(n)) && n.Text() == name && !ast.HasStaticModifier(m) {
			out = append(out, m)
		}
	}
	return out
}

// resolveMember returns the declarations of the instance member named name
// that an object of the class cls has, if no subclass overrides it: cls's
// own, or else the nearest base's.
func (v *validator) resolveMember(cls tsc.Symbol, name string) []*ast.Node {
	for k := cls; !k.IsZero(); {
		if ms := ownMembers(k, name); len(ms) > 0 {
			return ms
		}
		base, _ := v.c.BaseClass(k)
		if !base.IsClass() || isLibrary(base) {
			break
		}
		k = base
	}
	return nil
}

// enclosingClass returns the symbol of the class declaration that contains
// n.
func (v *validator) enclosingClass(n *ast.Node) tsc.Symbol {
	for p := n.Parent; p != nil; p = p.Parent {
		if p.Kind == ast.KindClassDeclaration && p.Name() != nil {
			return v.c.SymbolAtLocation(p.Name())
		}
	}
	return tsc.Symbol{}
}

// enclosingMember returns the class member (constructor, method, accessor
// or field) that contains n, through arrow functions only, and the arrow
// functions in between, innermost first; or nil if n is elsewhere.
func enclosingMember(n *ast.Node) (*ast.Node, []*ast.Node) {
	var arrows []*ast.Node
	for p := n.Parent; p != nil; p = p.Parent {
		switch {
		case p.Kind == ast.KindArrowFunction:
			arrows = append(arrows, p)
		case isClassMember(p):
			return p, arrows
		case ast.IsFunctionLike(p), p.Kind == ast.KindSourceFile, p.Kind == ast.KindClassDeclaration:
			return nil, nil
		}
	}
	return nil, nil
}

// superKeyword checks a use of 'super': a call super(…) that is a
// statement of its own in the body of a constructor (superCall), or the
// object of a property access in an instance member (an arrow function
// inside one included) that calls a method of a base class (super.m(…)),
// or uses its getter or setter (super.x, super.x = v, super.x += v).
func (v *validator) superKeyword(n *ast.Node) bool {
	p, c := parentSkippingParens(n)
	member, arrows := enclosingMember(n)
	switch {
	case p != nil && p.Kind == ast.KindCallExpression && p.Expression() == c:
		return v.superCall(n, p, member, arrows)
	case p == nil || p.Kind != ast.KindPropertyAccessExpression || p.Expression() != c:
		return v.reject(n, "'super' is supported only in a call 'super(…)' in a constructor, and as 'super.m(…)' or 'super.x'.")
	case member == nil || ast.HasStaticModifier(member):
		return v.reject(n, "'super' is supported only in a constructor, an instance method or accessor, and in arrow functions inside them.")
	case member.Kind == ast.KindPropertyDeclaration:
		return v.reject(n, "'super' in a field initializer is not supported yet: call the method in the constructor instead.")
	}
	name := p.Name()
	if !ast.IsIdentifier(name) {
		return v.reject(n, "'super' with a private name is not supported.")
	}
	base, _ := v.c.BaseClass(v.enclosingClass(n))
	decls := v.resolveMember(base, name.Text())
	switch {
	case len(decls) == 0:
		return v.reject(p, "'super.%s' is not supported: only the methods and getters of the base classes are.", name.Text())
	case decls[0].Kind == ast.KindMethodDeclaration && !isCalleeSkippingParens(p):
		return v.reject(p, msgMethodValue, "super", name.Text())
	case decls[0].Kind == ast.KindMethodDeclaration:
	case decls[0].Kind != ast.KindGetAccessor && decls[0].Kind != ast.KindSetAccessor:
		return v.reject(p, "'super.%s' is not supported: '%s' is a field, which is a property of the object, not of the base class (JavaScript reads it as undefined). Use 'this.%s' instead.", name.Text(), name.Text(), name.Text())
	case ast.IsAssignmentTarget(p) && !isWriteTarget(p):
		return v.reject(p, "Assigning 'super.%s' in a destructuring pattern is not supported yet: assign it on its own.", name.Text())
	}
	hasGet, hasSet := false, false
	for _, d := range decls {
		hasGet = hasGet || d.Kind == ast.KindGetAccessor
		hasSet = hasSet || d.Kind == ast.KindSetAccessor
	}
	switch {
	case decls[0].Kind == ast.KindMethodDeclaration:
	case isWriteTarget(p) && !hasSet:
		return v.reject(p, "Assigning 'super.%s', which has a getter but no setter, is not supported.", name.Text())
	case (!isWriteTarget(p) || isCompound(p)) && !hasGet:
		return v.reject(p, "Reading 'super.%s', which has a setter but no getter, is not supported: JavaScript reads it as undefined.", name.Text())
	}
	if member.Kind == ast.KindConstructor && v.hasSubclasses(v.enclosingClass(n)) && (len(arrows) == 0 || !isStoredFunction(arrows[len(arrows)-1], member)) {
		if why := v.constructionProblem(n, v.enclosingClass(n), map[*ast.Node]bool{}); why != "" {
			return v.reject(p, "%s", why)
		}
	}
	return true
}

// superCall checks the call super(…) (call) of a constructor: a statement
// of its own in the constructor's body, so that the lowering can run the
// subclass's field initializers right after it as JavaScript does. No
// statement before it may return: JavaScript throws a ReferenceError for a
// derived constructor that returns without calling super. The arguments
// are checked as a call's, or as those of new Error(…) where the call runs
// Error's own constructor: in a class that extends Error, TypeError or
// RangeError, or through implicit constructors (errorConstructorOf).
func (v *validator) superCall(n, call, member *ast.Node, arrows []*ast.Node) bool {
	stmt := call.Parent
	for stmt != nil && stmt.Kind == ast.KindParenthesizedExpression {
		stmt = stmt.Parent
	}
	if member == nil || member.Kind != ast.KindConstructor || len(arrows) > 0 || stmt == nil ||
		stmt.Kind != ast.KindExpressionStatement || stmt.Parent != member.Body() {
		return v.reject(call, "A 'super(…)' call is supported only as a statement of its own in the constructor's body (not inside a block, another statement or an expression).")
	}
	if len(call.TypeArguments()) > 0 {
		return v.reject(call, "Explicit type arguments are not supported yet.")
	}
	for _, s := range member.Body().Statements() {
		if s == stmt {
			break
		}
		if r := findReturn(s); r != nil {
			v.reject(r, "A 'return' before 'super(…)' is not supported: JavaScript throws a ReferenceError when a subclass's constructor returns without calling 'super'.")
		}
	}
	cls := v.enclosingClass(n)
	base, _ := v.c.BaseClass(cls)
	if _, ok := v.errorConstructorOf(base); ok || isErrorConstructor(base) {
		v.errorArguments(call.Arguments(), "super")
		return false
	}
	v.walkAll(call.Arguments())
	return false
}

// findReturn returns a return statement in the statement s, outside nested
// functions, or nil.
func findReturn(s *ast.Node) *ast.Node {
	var found *ast.Node
	var visit func(n *ast.Node) bool
	visit = func(n *ast.Node) bool {
		switch {
		case found != nil:
			return true
		case n.Kind == ast.KindReturnStatement:
			found = n
			return true
		case ast.IsFunctionLike(n), n.Kind == ast.KindClassDeclaration:
			return false
		}
		n.ForEachChild(visit)
		return found != nil
	}
	visit(s)
	return found
}

// hasSubclasses reports whether a class of the program extends cls.
func (v *validator) hasSubclasses(cls tsc.Symbol) bool {
	return len(v.subclasses[cls]) > 0
}

// constructionProblem returns why the use n of 'this' (or of 'super', as
// the object of super.m) is not supported in code that may run while the
// constructor of the class cls, which has subclasses, runs for an object
// of a subclass, as a message, or "" if it is supported (WSL-I-0005
// decision E). See ctorProblem.
func (v *validator) constructionProblem(n *ast.Node, cls tsc.Symbol, seen map[*ast.Node]bool) string {
	p := v.ctorProblem(n, cls, seen)
	if p == nil {
		return ""
	}
	return capitalize(p.what) + " is not supported here: " + p.why + "."
}

// problem is a use of 'this' that constructionProblem rejects: what
// describes the use, why the reason.
type problem struct{ what, why string }

// ctorProblem returns the problem with the use n of 'this' (or 'super') in
// code that may run while the constructor of the class cls, which has
// subclasses, runs for an object of a subclass, or nil.
//
// JavaScript defines a subclass's fields only when the base class's
// constructor has returned (super(…)), so code that runs during the base's
// constructor and sees the object would see the subclass's fields as
// undefined, or missing, where Go has zero values: an override of a
// method or accessor that the constructor calls, and anything that the
// object is passed to, printed by or stored for. So here 'this' may only
// read or assign a field that does not hold a function, call a method or
// use an accessor that no subclass of cls overrides and whose own body
// passes the same test (checked recursively; seen holds the bodies
// checked), and super.m(…) and super.x likewise.
func (v *validator) ctorProblem(n *ast.Node, cls tsc.Symbol, seen map[*ast.Node]bool) *problem {
	before := fmt.Sprintf("while an object of a subclass of '%[1]s' is being constructed, JavaScript runs the constructor of '%[1]s' before the subclass's fields are defined", cls.Name())
	p, c := parentSkippingParens(n)
	if p == nil || p.Kind != ast.KindPropertyAccessExpression || p.Expression() != c {
		return &problem{
			what: "using 'this' as a value in the constructor",
			why:  "the class '" + cls.Name() + "' has subclasses, and " + before + ", so whatever 'this' is passed to, printed by or stored in could see those fields as undefined, where weasel-ts has zero values (WSL-I-0005 decision E). Use 'this' that way only once the object is constructed",
		}
	}
	name := p.Name().Text()
	var decls []*ast.Node
	switch {
	case n.Kind == ast.KindSuperKeyword:
		base, _ := v.c.BaseClass(v.enclosingClass(n))
		decls = v.resolveMember(base, name)
	case ast.IsPrivateIdentifier(p.Name()):
		decls = ownMembers(v.enclosingClass(n), name)
	default:
		if o := v.overriderBelow(cls, name); !o.IsZero() {
			return &problem{
				what: fmt.Sprintf("using the member '%s' of 'this' in the constructor", name),
				why:  fmt.Sprintf("the class '%[1]s' overrides it, and %[2]s, so the override would see the fields of '%[1]s' as undefined, where weasel-ts has zero values (WSL-I-0005 decision E). Use it once the object is constructed, or do the work in each subclass's constructor", o.Name(), before),
			}
		}
		decls = v.resolveMember(cls, name)
	}
	if len(decls) == 0 {
		return nil
	}
	switch d := decls[0]; d.Kind {
	case ast.KindPropertyDeclaration, ast.KindParameter:
		if t := v.c.TypeOfSymbol(v.c.SymbolAtLocation(p.Name())); len(v.c.CallSignatures(t)) > 0 && !(isWriteTarget(p) && !isCompound(p)) {
			return &problem{
				what: fmt.Sprintf("reading the field '%s', which holds a function, in the constructor", name),
				why:  "the class '" + cls.Name() + "' has subclasses, and " + before + ", so the function could see those fields as undefined, where weasel-ts has zero values (WSL-I-0005 decision E)",
			}
		}
		return nil
	}
	for _, d := range decls {
		if d.Kind == ast.KindGetAccessor && isWriteTarget(p) && !isCompound(p) || d.Kind == ast.KindSetAccessor && !isWriteTarget(p) {
			continue // not run
		}
		inner, at := v.bodyProblem(d, cls, seen)
		if inner == nil {
			continue
		}
		what := "calling the method"
		if d.Kind != ast.KindMethodDeclaration {
			what = "using the accessor"
		}
		recv := "this"
		if n.Kind == ast.KindSuperKeyword {
			recv = "super"
		}
		return &problem{
			what: fmt.Sprintf("%s '%s' of '%s' in the constructor", what, name, recv),
			why:  fmt.Sprintf("it leads to %s (line %d), and %s", strings.TrimSuffix(inner.what, " in the constructor"), tsc.PositionOf(at).Line, inner.why),
		}
	}
	return nil
}

// bodyProblem returns the first problem (see ctorProblem) of the uses of
// 'this' and 'super' in the body of the method or accessor decl, and the
// use, or nil.
func (v *validator) bodyProblem(decl *ast.Node, cls tsc.Symbol, seen map[*ast.Node]bool) (*problem, *ast.Node) {
	if seen[decl] || decl.Body() == nil {
		return nil, nil
	}
	seen[decl] = true
	var found *problem
	var at *ast.Node
	var visit func(n *ast.Node) bool
	visit = func(n *ast.Node) bool {
		switch {
		case found != nil:
			return true
		case n.Kind == ast.KindArrowFunction && isStoredFunction(n, decl):
			return false // stored, not run
		case ast.IsFunctionLike(n) && n.Kind != ast.KindArrowFunction, n.Kind == ast.KindClassDeclaration:
			return false
		case n.Kind == ast.KindThisKeyword || n.Kind == ast.KindSuperKeyword && !isCalleeSkippingParens(n):
			if p := v.ctorProblem(n, cls, seen); p != nil {
				found, at = p, n
			}
			return found != nil
		}
		n.ForEachChild(visit)
		return found != nil
	}
	decl.Body().ForEachChild(visit)
	return found, at
}

// capitalize returns s with its first letter in upper case.
func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
