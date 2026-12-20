package subset

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Subclasses of Error (WSL-T-0036): a class of the program may extend the
// standard library's Error, TypeError or RangeError (classDeclaration), and
// its subclasses are classes like any other, which are errors besides
// (typemap.Class.ErrorBase): they may be thrown, caught and narrowed with
// instanceof, and their objects flow into slots of type Error.
//
//   - The members that an error has from the library, message and name,
//     are read as an error's (errorClassMember). The name may be assigned,
//     as this.name = "NotFound", in a statement of a constructor of the
//     class; anywhere else it stays read-only, as for the built-in errors.
//     A class may not declare a member named name, message, stack or
//     cause itself (errorClassMembers).
//   - Where constructing the class runs Error's own constructor with the
//     arguments of new or super(…) (errorConstructorOf), they are those
//     of new Error(…): a message at most (errorArguments).
//   - An error is printed as Node.js prints it with its stack trace, so
//     printing one stays rejected (holdsError, inspectableRep).

// errorMemberNames are the members that an error has from the library,
// which a subclass of Error may not declare: it would change what the
// error's constructor or Node.js's report of it show.
var errorMemberNames = map[string]bool{"name": true, "message": true, "stack": true, "cause": true}

// errorBaseOf returns "Error", "TypeError" or "RangeError" if the class cls
// extends that class of the standard library, directly or through classes
// of the program, else "".
func (v *validator) errorBaseOf(cls tsc.Symbol) string {
	for k, i := cls, 0; !k.IsZero() && i < 1000; i++ {
		base, _ := v.c.BaseClass(k)
		if name, ok := typemap.ErrorName(base); ok {
			return name
		}
		if base.IsZero() || !base.IsClass() || isLibrary(base) {
			return ""
		}
		k = base
	}
	return ""
}

// errorConstructorOf returns the name of the library's error constructor
// ("Error", "TypeError" or "RangeError") that new C(…) of the class cls
// calls with its own arguments: cls and the classes it extends up to that
// library class declare no constructor, so each has JavaScript's implicit
// one, which passes its arguments on. It reports false otherwise.
func (v *validator) errorConstructorOf(cls tsc.Symbol) (string, bool) {
	for k, i := cls, 0; !k.IsZero() && i < 1000; i++ {
		if hasConstructor(k) {
			return "", false
		}
		base, _ := v.c.BaseClass(k)
		if name, ok := typemap.ErrorName(base); ok {
			return name, true
		}
		if base.IsZero() || !base.IsClass() || isLibrary(base) {
			return "", false
		}
		k = base
	}
	return "", false
}

// hasConstructor reports whether the class declaration of cls declares a
// constructor with a body.
func hasConstructor(cls tsc.Symbol) bool {
	decl := cls.ClassDeclaration()
	if decl == nil {
		return false
	}
	for _, m := range decl.Members() {
		if m.Kind == ast.KindConstructor && m.Body() != nil {
			return true
		}
	}
	return false
}

// isErrorValue reports whether t is an error that cannot be null or
// undefined: an Error, TypeError or RangeError (see isError), or an object
// of a subclass of one of them.
func (v *validator) isErrorValue(t tsc.Type) bool {
	if v.isError(t) {
		return true
	}
	r, err := v.m.ValueOf(t)
	return err == nil && r.Kind() == typemap.KindClass && r.Class().IsError() && r.Absent().IsZero()
}

// isErrorClassRep reports whether r is an object of a subclass of Error,
// which may be null or undefined.
func isErrorClassRep(r typemap.Rep) bool {
	if r.Kind() == typemap.KindNullish {
		r = r.Elem()
	}
	return r.Kind() == typemap.KindClass && r.Class().IsError()
}

// errorClassMembers checks that the subclass of Error declared by n
// declares no instance member (a parameter property included) named as one
// of errorMemberNames.
func (v *validator) errorClassMembers(n *ast.Node) {
	check := func(name *ast.Node) {
		if name == nil || !ast.IsIdentifier(name) || !errorMemberNames[name.Text()] {
			return
		}
		what := "A member named '" + name.Text() + "'"
		if name.Text() == "name" {
			v.report(diag.UnsupportedSyntax, name, "%s in a subclass of Error is not supported yet: assign the error's name in the constructor instead, as in 'this.name = \"NotFound\"'.", what)
			return
		}
		v.report(diag.UnsupportedSyntax, name, "%s in a subclass of Error is not supported: the error has it from Error, and redeclaring it would change what its constructor or Node.js's report of an uncaught error show.", what)
	}
	for _, m := range n.Members() {
		if m.Kind == ast.KindConstructor {
			for _, p := range m.Parameters() {
				if ast.IsParameterPropertyDeclaration(p, m) {
					check(p.Name())
				}
			}
			continue
		}
		if !ast.HasStaticModifier(m) {
			check(m.Name())
		}
	}
}

// errorClassMember checks the property access n on an object of cls, a
// subclass of Error, of a member that the class has from the library: the
// name may be assigned as this.name = … (see isNameAssignment), and
// otherwise the access is checked as on any error (errorMember).
func (v *validator) errorClassMember(n *ast.Node, member string) bool {
	if member == "name" && isWriteTarget(n) {
		if !v.isNameAssignment(n) {
			v.report(diag.UnsupportedLibrary, n, "Assigning the name of an error is supported only as a statement 'this.name = …' in a constructor of a subclass of Error: elsewhere an error keeps the name it was created with.")
			return false
		}
		v.walk(n.Expression())
		return false
	}
	return v.errorMember(n, member)
}

// isNameAssignment reports whether the write target n (x.name) is assigned
// by a statement this.name = e of a constructor of a subclass of Error,
// outside nested functions, which sets the error's name as JavaScript does:
// an own property name, which the uncaught report shows (Node.js reads the
// name when it first formats the stack, which is when it reports it).
func (v *validator) isNameAssignment(n *ast.Node) bool {
	if ast.SkipParentheses(n.Expression()).Kind != ast.KindThisKeyword {
		return false
	}
	p, c := parentSkippingParens(n)
	if p == nil || p.Kind != ast.KindBinaryExpression {
		return false
	}
	b := p.AsBinaryExpression()
	if b.Left != c || b.OperatorToken.Kind != ast.KindEqualsToken {
		return false
	}
	stmt := p.Parent
	for stmt != nil && stmt.Kind == ast.KindParenthesizedExpression {
		stmt = stmt.Parent
	}
	if stmt == nil || stmt.Kind != ast.KindExpressionStatement {
		return false
	}
	member, arrows := enclosingMember(n)
	return member != nil && member.Kind == ast.KindConstructor && len(arrows) == 0 && v.errorBaseOf(v.enclosingClass(n)) != ""
}

// errorArguments checks the arguments of a call of the library's error
// constructor name, by new Error(…) or by the constructor of a subclass
// that passes its arguments on (see errorConstructorOf): no argument, or a
// message, which is a string, or undefined or a string that may be
// undefined (both no message, as in JavaScript). The options argument
// (with its cause) and spread arguments are not supported yet. what names
// the call in the messages.
func (v *validator) errorArguments(args []*ast.Node, what string) {
	for i, a := range args {
		switch {
		case a.Kind == ast.KindSpreadElement:
			v.report(diag.UnsupportedLibrary, a, "A spread argument to '%s' is not supported yet.", what)
			return
		case i > 0:
			v.report(diag.UnsupportedLibrary, a, "The options argument of '%s' (an error's cause) is not supported yet: pass the message only.", what)
			return
		}
	}
	if len(args) == 0 {
		return
	}
	m := v.mark()
	v.walk(args[0])
	if v.since(m) {
		return
	}
	t := v.typeOf(args[0])
	if v.anyIn(t) {
		return
	}
	if r, err := v.m.ValueOf(t); err != nil || !isMessage(r) {
		v.report(diag.UnsupportedLibrary, args[0], "A message of type '%s' for '%s' is not supported yet: it must be a string, or undefined for none.", v.str(t), what)
	}
}
