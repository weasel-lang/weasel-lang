package subset

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Unions of object types (WSL-T-0038): discriminated unions of data shapes,
// unions of data shapes told apart with 'in', and unions of classes told
// apart with instanceof. The type mapping decides which unions have a
// representation (typemap.Union) and rejects the discriminated unions whose
// discriminants cannot tell the members apart. Here: the property accesses
// on a union value, 'in', and the type never of exhaustiveness checks.

// unionOf returns the union of object types of t, possibly null or
// undefined.
func (v *validator) unionOf(t tsc.Type) (*typemap.Union, bool) {
	r, err := v.m.ValueOf(t)
	if err != nil {
		return nil, false
	}
	if r.Kind() == typemap.KindNullish {
		r = r.Elem()
	}
	return r.Union(), r.Kind() == typemap.KindUnion
}

// isUnion reports whether t is a union of object types, possibly null or
// undefined.
func (v *validator) isUnion(t tsc.Type) bool {
	_, ok := v.unionOf(t)
	return ok
}

// unionMember checks the property access n on a value of the union u: a
// property that every member has, read (not written: the members may hold
// it in different representations, and a write through the union is
// rarely what a program needs before it narrows the value), or a method
// that every member class has, called. The receiver is walked.
func (v *validator) unionMember(n *ast.Node, u *typemap.Union) bool {
	name := n.Name()
	if !ast.IsIdentifier(name) {
		return v.reject(n, "Private names are not supported here.")
	}
	t := v.c.NonNullableType(v.receiverType(n))
	method, _, why := v.m.UnionMember(u, name.Text(), t)
	switch {
	case why != "":
		return v.reject(n, "Reading '%s' of a value of type '%s' is not supported yet: %s. Narrow the value to one member first, as with a test of its discriminant, 'in' or 'instanceof'.", name.Text(), v.str(t), why)
	case isWriteTarget(n) || ast.IsAssignmentTarget(n):
		return v.reject(n, "Assigning the property '%s' of a value of type '%s' is not supported yet: weasel-ts reads a property of a union through its members. Narrow the value to one member first, as with a test of its discriminant, and assign the property there.", name.Text(), v.str(t))
	case method && !isCalleeSkippingParens(n):
		return v.reject(n, msgMethodValue, scanner.GetTextOfNode(n.Expression()), name.Text())
	}
	v.walk(n.Expression())
	return false
}

// inOperator checks "p" in x: p a string literal, and x an object of a data
// shape or a value of a union of data shapes (not null or undefined, which
// tsc checks), where some member declares p. Where none does, TypeScript
// narrows x to an intersection with Record<"p", unknown>, which has no
// representation; on classes and behavioural interfaces, whose methods are
// properties of their prototypes, 'in' is not supported yet.
func (v *validator) inOperator(n *ast.Node) bool {
	b := n.AsBinaryExpression()
	left := ast.SkipParentheses(b.Left)
	if v.isDict(v.typeOf(b.Right)) {
		return v.inDict(n)
	}
	if left.Kind != ast.KindStringLiteral && left.Kind != ast.KindNoSubstitutionTemplateLiteral {
		return v.reject(b.Left, "'in' is supported only with a string literal as its left operand, as in '\"p\" in x', or on a dictionary.")
	}
	m := v.mark()
	v.walk(b.Right)
	if v.since(m) {
		return false
	}
	t := v.typeOf(b.Right)
	if v.anyIn(t) {
		return false
	}
	r, err := v.m.ValueOf(t)
	if err != nil {
		v.deferred++ // reported where the value comes from
		return false
	}
	var shapes []*typemap.Shape
	switch r.Kind() {
	case typemap.KindStruct:
		shapes = []*typemap.Shape{r.Shape()}
	case typemap.KindUnion:
		for _, mr := range r.Union().Members() {
			if mr.Kind() != typemap.KindStruct {
				v.report(diag.UnsupportedSyntax, n, "'in' on a value of type '%s' is not supported yet: it is supported on objects of data shapes and on unions of them; tell the classes of a union apart with 'instanceof'.", v.str(t))
				return false
			}
			shapes = append(shapes, mr.Shape())
		}
	default:
		v.report(diag.UnsupportedSyntax, n, "'in' on a value of type '%s' is not supported yet: it is supported on objects of data shapes, on unions of them and on dictionaries.", v.str(t))
		return false
	}
	name := left.Text()
	for _, s := range shapes {
		if _, ok := s.Field(name); ok {
			return false
		}
	}
	v.report(diag.UnsupportedSyntax, n, "'\"%s\" in' a value of type '%s' is not supported: no member of the type has a property '%s', so TypeScript narrows the value to an intersection with 'Record<\"%s\", unknown>', which weasel-ts does not support.", name, v.str(t), name, name)
	return false
}

// unionsMayMeet reports whether values of a and b, at least one of them a
// union of object types (without null and undefined), can be the same
// object: a union and an object of one of its members (or of a subclass of
// a member class), a union and an object of a class that every member
// inherits, or two unions that share a member.
func unionsMayMeet(a, b typemap.Rep) bool {
	if a.Kind() != typemap.KindUnion {
		a, b = b, a
	}
	ua := a.Union()
	switch b.Kind() {
	case typemap.KindUnion:
		for _, m := range b.Union().Members() {
			if ua.Covers(m) {
				return true
			}
		}
		for _, m := range ua.Members() {
			if b.Union().Covers(m) {
				return true
			}
		}
	case typemap.KindStruct, typemap.KindClass:
		if ua.Covers(b.Present()) {
			return true
		}
		if c := b.Class(); c != nil {
			// An object of a base class of a member (or of a subclass of
			// one), which may be the same object.
			for _, m := range ua.Members() {
				if mc := m.Class(); mc != nil && (mc.Inherits(c) || c.Inherits(mc)) {
					return true
				}
			}
		}
	}
	return false
}

// isNever reports whether t is never.
func isNever(t tsc.Type) bool { return t.Kind() == tsc.KindNever }

// unionLiteralMember reports whether the object literal n, whose
// contextual type ctx is a union of object types, is written for one of
// its members that is a data shape: the lowering builds that member's
// struct (see the lowering's literalMember).
func (v *validator) unionLiteralMember(n *ast.Node, ctx tsc.Type) bool {
	own := v.typeOf(n)
	for _, mt := range ctx.UnionMembers() {
		if k := mt.Kind(); k == tsc.KindUndefined || k == tsc.KindNull {
			continue
		}
		if r, err := v.m.Of(mt); err == nil && r.Kind() == typemap.KindStruct && v.c.IsTypeAssignableTo(own, mt) {
			return true
		}
	}
	return false
}
