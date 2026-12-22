package subset

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Data shapes (WSL-T-0031): interfaces and type aliases with only
// properties, object type literals, object literals with plain and
// shorthand properties, and property reads and writes. Whether a type is a
// data shape, and its struct, is the type mapping's decision
// (typemap.Mapper, shape.go); the checks here reject the syntax that has no
// lowering yet and report a declared shape that does not map at its
// declaration. Assigning one shape to a shape with different properties
// (WSL-A-0003 rule 5) is reported by the lowering, which sees every place a
// value flows into a slot of another representation.

// interfaceDeclaration allows an interface with property and method
// signatures: no type parameters, and an extends clause only of the
// program's interfaces and type aliases (see heritage). If its members are
// supported, its type must map (an interface without properties does
// not): a data shape, or with a method a behavioural interface (see
// ifaces.go).
func (v *validator) interfaceDeclaration(n *ast.Node) bool {
	d := n.AsInterfaceDeclaration()
	if v.c.SymbolAtLocation(n.Name()).IsClass() {
		v.deferred++ // merged into a class, which reports it
		return false
	}
	switch {
	case len(n.TypeParameters()) > 0:
		return v.reject(n.Name(), "Generic interfaces are not supported yet.")
	case !v.heritage(n):
		return false
	}
	if mods := n.Modifiers(); mods != nil {
		v.walkAll(mods.Nodes)
	}
	// A member that refers to a declared type without a representation
	// defers to its declaration, which may be this one (a recursive
	// type): only a member's own diagnostic stops the check of the type.
	reported := len(v.diags)
	if d.Members != nil {
		v.walkAll(d.Members.Nodes)
	}
	if len(v.diags) == reported {
		t := v.c.DeclaredTypeOfSymbol(v.c.SymbolAtLocation(n.Name()))
		v.checkType(n.Name(), nil, describe("interface", n.Name()), t, false, false)
	}
	return false
}

// typeAliasDeclaration allows a type alias without type parameters. Its
// type is checked where it is written (a type literal checks itself) and
// where the alias is used, except that an alias of a type that has no
// representation at all, as a value or as a result, is reported here, so
// that its uses need not be.
func (v *validator) typeAliasDeclaration(n *ast.Node) bool {
	if len(n.TypeParameters()) > 0 {
		return v.reject(n.Name(), "Generic type aliases are not supported yet.")
	}
	if mods := n.Modifiers(); mods != nil {
		v.walkAll(mods.Nodes)
	}
	reported := len(v.diags) // as in interfaceDeclaration
	v.walk(n.Type())
	if len(v.diags) == reported {
		if t := v.c.DeclaredTypeOfSymbol(v.c.SymbolAtLocation(n.Name())); !v.declaredTypeMaps(t) {
			v.checkType(n.Name(), nil, describe("type alias", n.Name()), t, false, false)
		}
	}
	return false
}

// declaredTypeMaps reports whether t, the type a type alias or interface
// declares, has a representation as a value or as a function's result.
func (v *validator) declaredTypeMaps(t tsc.Type) bool {
	if _, err := v.m.ValueOf(t); err == nil {
		return true
	}
	_, err := v.m.Result(t)
	return err == nil
}

// typeLiteral checks an object type literal ({ x: number; y?: string }):
// its members (property signatures only), then that it maps to a data
// shape.
func (v *validator) typeLiteral(n *ast.Node) bool {
	m := v.mark()
	v.walkChildren(n)
	if !v.since(m) {
		v.checkType(n, nil, "the object type", v.c.TypeAtLocation(n), false, false)
	}
	return false
}

// propertySignature allows a property p: T, p?: T or readonly p: T with a
// plain name and a type annotation. An optional property's type must not
// include undefined (p?: T | undefined): under exactOptionalPropertyTypes
// it could then be both missing and present holding undefined, which
// weasel-ts does not represent yet (WSL-A-0003, as amended).
func (v *validator) propertySignature(n *ast.Node) bool {
	p := n.AsPropertySignatureDeclaration()
	name := n.Name()
	if !ast.IsIdentifier(name) {
		return v.propertyName(name)
	}
	if name.Text() == "__proto__" {
		return v.reject(name, msgProtoProperty)
	}
	if p.Type == nil {
		return v.reject(n, "A property without a type annotation is not supported.")
	}
	if mods := n.Modifiers(); mods != nil {
		v.walkAll(mods.Nodes)
	}
	m := v.mark()
	v.walk(p.Type)
	if v.since(m) || p.PostfixToken == nil || p.PostfixToken.Kind != ast.KindQuestionToken {
		return false
	}
	s := v.c.SymbolAtLocation(name)
	if t := v.c.NonMissingTypeOfSymbol(s); hasUndefined(t) {
		v.report(diag.UnsupportedType, n, "The optional property '%s?: %s' is not supported yet: an optional property may not have undefined in its type, as it could then be both missing and present holding undefined. Write '%s?: %s' instead, and leave the property out where it would be undefined.", name.Text(), v.str(t), name.Text(), v.str(v.withoutUndefined(t)))
	}
	return false
}

// hasUndefined reports whether t is undefined or a union with undefined.
func hasUndefined(t tsc.Type) bool {
	if t.Kind() == tsc.KindUndefined {
		return true
	}
	for _, m := range t.UnionMembers() {
		if m.Kind() == tsc.KindUndefined {
			return true
		}
	}
	return false
}

// withoutUndefined returns the union t without undefined, if that leaves one
// type, for messages; else t.
func (v *validator) withoutUndefined(t tsc.Type) tsc.Type {
	var rest []tsc.Type
	for _, m := range t.UnionMembers() {
		if m.Kind() != tsc.KindUndefined {
			rest = append(rest, m)
		}
	}
	if len(rest) == 1 {
		return rest[0]
	}
	return t
}

// readonlyModifier allows readonly on a property signature, a class's field
// and a parameter property; readonly T[] is a type operator (see
// typeOperator). tsc rejects writes to a readonly property.
func (v *validator) readonlyModifier(n *ast.Node) bool {
	if p := n.Parent; p != nil && (p.Kind == ast.KindPropertySignature || p.Kind == ast.KindPropertyDeclaration || p.Kind == ast.KindIndexSignature ||
		p.Kind == ast.KindParameter && p.Parent != nil && p.Parent.Kind == ast.KindConstructor) {
		return true
	}
	return v.reject(n, "'readonly' is supported only on properties of interfaces and object types, and on fields of classes, yet.")
}

// objectLiteral checks an object literal: plain properties (x: e) and
// shorthand properties ({ x }) only, which the allow-list decides as its
// members are walked, and a type that is a data shape, unless the type is
// decided by its context: a variable declaration (whose type is checked) or
// a contextual type that maps to a data shape (the lowering builds the
// struct of the contextual type, so that an optional property may be left
// out). The literal of a dictionary is checked by dictLiteral.
func (v *validator) objectLiteral(n *ast.Node) bool {
	if v.isDictLiteral(n) {
		return v.dictLiteral(n)
	}
	m := v.mark()
	v.walkChildren(n)
	if v.since(m) {
		return false
	}
	if _, ok := v.literalIface(n); ok {
		for _, p := range n.AsObjectLiteralExpression().Properties.Nodes {
			if p.Kind == ast.KindSpreadAssignment {
				return v.reject(p, "Spreading into an object literal whose type is a behavioural interface (one with methods) is not supported yet: write its properties.")
			}
		}
		return false
	}
	if p := n.Parent; p != nil && p.Kind == ast.KindVariableDeclaration && p.Initializer() == n {
		return false
	}
	if ctx := v.c.ContextualType(n); !ctx.IsZero() {
		if r, err := v.m.Of(ctx); err == nil && (r.Kind() == typemap.KindStruct || r.Kind() == typemap.KindNullish && r.Elem().Kind() == typemap.KindStruct) {
			return false
		}
		if v.isUnion(ctx) && v.unionLiteralMember(n, ctx) {
			// The lowering builds the struct of the member it is
			// written for (see the lowering's literalMember).
			return false
		}
	}
	v.checkType(n, nil, "the object literal", v.typeOf(n), false, false)
	return false
}

// propertyAssignment allows x: e in an object literal, with a plain name.
func (v *validator) propertyAssignment(n *ast.Node) bool {
	if !ast.IsIdentifier(n.Name()) {
		return v.propertyName(n.Name())
	}
	if n.Name().Text() == "__proto__" {
		return v.reject(n.Name(), msgProtoProperty)
	}
	v.walk(n.Initializer())
	return false
}

// msgProtoProperty rejects a property named __proto__.
const msgProtoProperty = "A property named '__proto__' is not supported: in an object literal, '__proto__: v' sets the object's prototype rather than creating a property, and reading 'o.__proto__' reads the prototype."

// propertyName rejects a property name that is not an identifier: a
// string or numeric literal, or a computed name (which the allow-list
// reports).
func (v *validator) propertyName(name *ast.Node) bool {
	if name.Kind == ast.KindComputedPropertyName {
		v.walk(name)
		return false
	}
	return v.reject(name, "Property names other than identifiers are supported only in the object literal of a dictionary, one of a type such as 'Record<string, number>', yet.")
}

// shorthandPropertyAssignment allows { x } in an object literal, where x is
// a variable, parameter or function of the program (not a library global
// such as NaN: write NaN: NaN).
func (v *validator) shorthandPropertyAssignment(n *ast.Node) bool {
	if n.Name().Text() == "__proto__" {
		return v.reject(n.Name(), msgProtoProperty)
	}
	s := v.c.ShorthandAssignmentValueSymbol(n)
	if s.IsZero() || isLibrary(s) {
		return v.reject(n, "A shorthand property is supported only for a variable, parameter or function of the program: write '%s: %s' instead.", n.Name().Text(), n.Name().Text())
	}
	if isCatchBinding(s) {
		return v.reject(n, "A catch binding (of type 'unknown') cannot be the value of a property yet.")
	}
	return false
}

// shapeMember checks the property access n (o.p) of a value of a data shape:
// a read, or a write, which tsc has checked (readonly included). The
// receiver is walked.
func (v *validator) shapeMember(n *ast.Node) bool {
	v.walk(n.Expression())
	return false
}

// isShape reports whether t is a data shape (one with a struct), possibly
// null or undefined.
func (v *validator) isShape(t tsc.Type) bool {
	r, err := v.m.ValueOf(t)
	if err != nil {
		return false
	}
	if r.Kind() == typemap.KindNullish {
		r = r.Elem()
	}
	return r.Kind() == typemap.KindStruct
}
