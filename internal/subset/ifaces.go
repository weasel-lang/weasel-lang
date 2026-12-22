package subset

import (
	"fmt"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Behavioural interfaces (WSL-T-0037): interfaces, type aliases of object
// types and object type literals that declare methods, which the type
// mapping makes Go interfaces (typemap.Iface), and object literals with
// methods. The checks here:
//
//   - allow method signatures (m(x: T): R) with a plain name, not optional
//     (m?(): R), not generic, and not one of reservedMemberNames;
//   - allow an interface to extend the program's interfaces and type
//     aliases (not a class, nor a generic type);
//   - allow methods in object literals (m() { … }), checked as functions,
//     without 'this' (see thisKeyword) or 'super';
//   - on a value of a behavioural interface, allow calling a method, never
//     reading or assigning one (WSL-I-0005 decision D), and reading and
//     assigning a data property, except as the target of a destructuring
//     assignment;
//   - allow printing such a value only where every object it may hold can
//     be printed (see ifacePrintable).
//
// Whether a class's object can be a value of an interface (the Go names
// and types of its members) is the lowering's decision: it sees every
// place a value flows into a slot.

// methodSignature checks a method signature of an interface or object
// type: a plain name, not a reserved member name, not optional, not
// generic; its parameters and result type are checked where the type is
// mapped (the interface's declaration or the type literal).
func (v *validator) methodSignature(n *ast.Node) bool {
	name := n.Name()
	switch {
	case !ast.IsIdentifier(name):
		return v.propertyName(name)
	case n.PostfixToken() != nil && n.PostfixToken().Kind == ast.KindQuestionToken:
		return v.reject(n, "Optional methods ('%s?(): …') are not supported yet: declare the method as required, or a property holding a function, as in '%s?: (…) => …'.", name.Text(), name.Text())
	case len(n.TypeParameters()) > 0:
		return v.reject(n, "Generic methods are not supported yet.")
	}
	if why, ok := reservedMemberNames[name.Text()]; ok {
		return v.reject(name, "A method named '%s' is not supported: %s, which weasel-ts does not reproduce.", name.Text(), why)
	}
	v.walkAll(n.Parameters())
	v.walk(n.Type())
	return false
}

// literalMethod checks a method of an object literal: a plain name, not a
// reserved member name, not optional, and then as a function.
func (v *validator) literalMethod(n *ast.Node) bool {
	name := n.Name()
	switch {
	case !ast.IsIdentifier(name):
		return v.propertyName(name)
	case n.PostfixToken() != nil && n.PostfixToken().Kind == ast.KindQuestionToken:
		return v.reject(n, "Optional methods are not supported yet.")
	case name.Text() == "__proto__":
		return v.reject(name, msgProtoProperty)
	}
	if why, ok := reservedMemberNames[name.Text()]; ok {
		return v.reject(name, "A method named '%s' is not supported: %s, which weasel-ts does not reproduce.", name.Text(), why)
	}
	return v.function(n)
}

// heritage checks the extends clause of an interface: each type it extends
// is an interface or type alias of the program, named without type
// arguments. A class is not, nor is a library type.
func (v *validator) heritage(n *ast.Node) bool {
	d := n.AsInterfaceDeclaration()
	if d.HeritageClauses == nil {
		return true
	}
	for _, clause := range d.HeritageClauses.Nodes {
		for _, t := range clause.AsHeritageClause().Types.Nodes {
			var e *ast.Node
			switch t.Kind {
			case ast.KindTypeReference:
				e = t.AsTypeReferenceNode().TypeName
			case ast.KindExpressionWithTypeArguments:
				e = t.Expression()
			}
			if e == nil || !ast.IsIdentifier(e) || len(t.TypeArguments()) > 0 {
				return v.reject(t, "An interface may extend only interfaces and type aliases of the program, named without type arguments, yet.")
			}
			s := v.c.SymbolAtLocation(e)
			if s.IsZero() || isLibrary(s) || s.IsClass() {
				return v.reject(t, "Extending '%s' is not supported yet: an interface may extend only interfaces and type aliases of the program, not classes or library types.", e.Text())
			}
		}
	}
	return true
}

// ifaceMember checks the property access n on a value of the behavioural
// interface i: a method is only called (decision D), never assigned; a data
// property is read or assigned (tsc checks readonly), not as the target of
// a destructuring assignment.
func (v *validator) ifaceMember(n *ast.Node, i *typemap.Iface) bool {
	name := n.Name()
	if !ast.IsIdentifier(name) {
		return v.reject(n, "Private names are not supported here.")
	}
	m, ok := i.Member(name.Text())
	switch {
	case !ok:
		return v.reject(n, "The property '%s' of type '%s' is not supported.", name.Text(), v.str(v.receiverType(n)))
	case m.Method && isWriteTarget(n):
		return v.reject(n, "Assigning the method '%s' is not supported: weasel-ts calls a method through the object's Go method, which the program cannot replace. Declare a property holding a function instead, as in '%s: (…) => …'.", name.Text(), name.Text())
	case m.Method && !isCalleeSkippingParens(n):
		return v.reject(n, msgMethodValue, scanner.GetTextOfNode(n.Expression()), name.Text())
	case !m.Method && ast.IsAssignmentTarget(n) && !isWriteTarget(n):
		return v.reject(n, "Assigning the property '%s' of a behavioural interface in a destructuring pattern is not supported yet: assign it on its own.", name.Text())
	}
	v.walk(n.Expression())
	return false
}

// ifaceOf returns the behavioural interface of t, possibly null or
// undefined.
func (v *validator) ifaceOf(t tsc.Type) (*typemap.Iface, bool) {
	r, err := v.m.ValueOf(t)
	if err != nil {
		return nil, false
	}
	if r.Kind() == typemap.KindNullish {
		r = r.Elem()
	}
	return r.Iface(), r.Kind() == typemap.KindIface
}

// literalIface returns the behavioural interface whose struct the lowering
// builds for the object literal n: that of its contextual type, or of its
// own type (see the lowering's literalRep).
func (v *validator) literalIface(n *ast.Node) (*typemap.Iface, bool) {
	if ctx := v.c.ContextualType(n); !ctx.IsZero() {
		if r, err := v.m.Of(ctx); err == nil {
			if r.Kind() == typemap.KindNullish {
				r = r.Elem()
			}
			if r.Kind() == typemap.KindStruct || r.Kind() == typemap.KindDict {
				return nil, false
			}
			if r.Kind() == typemap.KindIface {
				return r.Iface(), true
			}
		}
	}
	if r, err := v.m.Of(v.typeOf(n)); err == nil && r.Kind() == typemap.KindIface {
		return r.Iface(), true
	}
	return nil, false
}

// collectLiterals records the object literals of the files whose type is
// a behavioural interface, for ifacePrintable.
func (v *validator) collectLiterals(files []*ast.SourceFile) {
	var visit func(n *ast.Node) bool
	visit = func(n *ast.Node) bool {
		if n.Kind == ast.KindObjectLiteralExpression && !ast.IsAssignmentTarget(n) {
			if i, ok := v.literalIface(n); ok {
				v.literals = append(v.literals, ifaceLiteral{node: n, iface: i})
			}
		}
		if n.Kind == ast.KindClassDeclaration && n.Name() != nil {
			v.classes = append(v.classes, v.c.SymbolAtLocation(n.Name()))
		}
		n.ForEachChild(visit)
		return false
	}
	for _, f := range files {
		f.AsNode().ForEachChild(visit)
	}
}

// ifaceLiteral is an object literal whose type is a behavioural interface.
type ifaceLiteral struct {
	node  *ast.Node
	iface *typemap.Iface
}

// ifacePrintable returns why a value of the behavioural interface i cannot
// be printed, or "": it may hold an object of every class of the program
// that TypeScript lets be assigned to i, and of every object literal whose
// type it lets be (more than flows into it, but never less), and each must
// be printable. A literal's method prints as [Function: m], so its name
// must be known (Checker.StaticFunctionName); a property holding a
// function does not print, as for data shapes.
func (v *validator) ifacePrintable(i *typemap.Iface, seen map[any]bool) string {
	if seen[i] {
		return ""
	}
	seen[i] = true
	for _, cls := range v.classes {
		t := v.c.DeclaredTypeOfSymbol(cls)
		if !v.c.IsTypeAssignableTo(t, i.Type()) {
			continue
		}
		r, err := v.m.Of(t)
		if err != nil {
			continue // reported at the class
		}
		if !v.inspectableRep(r, seen) {
			return fmt.Sprintf("it may hold an object of the class '%s', which cannot be printed", cls.Name())
		}
	}
	for _, lit := range v.literals {
		if lit.iface != i && !v.c.IsTypeAssignableTo(lit.iface.Type(), i.Type()) {
			continue
		}
		pos := tsc.PositionOf(lit.node)
		written := map[string]bool{}
		for _, p := range lit.node.AsObjectLiteralExpression().Properties.Nodes {
			if p.Name() == nil || !ast.IsIdentifier(p.Name()) {
				continue
			}
			m, ok := lit.iface.Member(p.Name().Text())
			if !ok {
				continue
			}
			written[m.Name] = true
			_, _, known := v.c.StaticFunctionName(p)
			switch {
			case m.Method && !known:
				return fmt.Sprintf("it may hold the object literal at line %d, whose method '%s' holds a function whose name is not known before the program runs (Node.js prints it); write the method in the literal, as in '%s(…) { … }'", pos.Line, m.Name, m.Name)
			case m.Method:
			case m.Rep.Kind() == typemap.KindFunc && (!known || v.assignedThrough(m.Name, lit.iface.Type())):
				return fmt.Sprintf("it may hold the object literal at line %d, whose property '%s' holds a function whose name is not known before the program runs (Node.js prints it): it is not written in the literal as a method or an arrow function, or the program assigns the property through an interface", pos.Line, m.Name)
			case m.Rep.Kind() == typemap.KindFunc:
			case !v.inspectableRep(m.Rep, seen):
				return fmt.Sprintf("it may hold the object literal at line %d, whose property '%s' cannot be printed (an error, or a function inside a value, is not)", pos.Line, m.Name)
			}
		}
		for _, m := range lit.iface.Members() {
			switch {
			case m.Method || written[m.Name] || !m.Optional:
			case m.Rep.Kind() == typemap.KindFunc && v.assignedThrough(m.Name, lit.iface.Type()):
				return fmt.Sprintf("it may hold the object literal at line %d, whose property '%s', which the program assigns through an interface, holds a function whose name is not known before the program runs (Node.js prints it)", pos.Line, m.Name)
			case m.Rep.Kind() == typemap.KindFunc:
			case !v.inspectableRep(m.Rep, seen):
				return fmt.Sprintf("it may hold the object literal at line %d, whose property '%s' cannot be printed (an error, or a function inside a value, is not)", pos.Line, m.Name)
			}
		}
	}
	return ""
}

// assignedThrough reports whether the program assigns the property name
// (i.x = v, i.x += v, i.x++) through a value of a behavioural interface
// that may hold an object of type t: one that TypeScript lets t be
// assigned to. An object literal's property holding a function prints as
// the function its literal gives it only where the program never assigns
// it so.
func (v *validator) assignedThrough(name string, t tsc.Type) bool {
	if v.writes == nil {
		v.writes = map[string][]tsc.Type{}
		var visit func(n *ast.Node) bool
		visit = func(n *ast.Node) bool {
			if n.Kind == ast.KindPropertyAccessExpression && ast.IsIdentifier(n.Name()) && (isWriteTarget(n) || ast.IsAssignmentTarget(n)) {
				if recv := v.c.NonNullableType(v.typeOf(n.Expression())); typemap.IsBehavioural(v.c, recv) {
					v.writes[n.Name().Text()] = append(v.writes[n.Name().Text()], recv)
				}
			}
			n.ForEachChild(visit)
			return false
		}
		for _, f := range v.files {
			f.AsNode().ForEachChild(visit)
		}
	}
	for _, recv := range v.writes[name] {
		if v.c.IsTypeAssignableTo(t, recv) {
			return true
		}
	}
	return false
}

// reportUnprintableIface reports the console argument e of type t if it
// holds a value of a behavioural interface that cannot be printed (see
// ifacePrintable), and reports whether it did.
func (v *validator) reportUnprintableIface(e *ast.Node, t tsc.Type) bool {
	r, err := v.m.ValueOf(t)
	if err != nil {
		return false
	}
	for r.Kind() == typemap.KindArray || r.Kind() == typemap.KindNullish || r.Kind() == typemap.KindOpt {
		r = r.Elem()
	}
	if r.Kind() != typemap.KindIface {
		return false
	}
	why := v.ifacePrintable(r.Iface(), map[any]bool{})
	if why == "" {
		return false
	}
	v.report(diag.UnsupportedLibrary, e, "Printing a value of type '%s' is not supported yet: %s.", v.str(t), why)
	return true
}

// isIface reports whether t is a behavioural interface, possibly null or
// undefined.
func (v *validator) isIface(t tsc.Type) bool {
	_, ok := v.ifaceOf(t)
	return ok
}
