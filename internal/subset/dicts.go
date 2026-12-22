package subset

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Dictionaries (WSL-T-0048, WSL-I-0006 decisions D and E): the types
// Record<string, V> and { [key: string]: V }, their object literals, reads
// and writes of d[k] and d.k, 'k in d', 'delete d[k]' and
// 'for (const k in d)'. Which types are dictionaries is the type mapping's
// decision (typemap/dict.go).

// protoNames are the names of the properties of Object.prototype, which
// every JavaScript object inherits, as rt.Dict knows them.
var protoNames = map[string]bool{
	"constructor": true, "__defineGetter__": true, "__defineSetter__": true, "hasOwnProperty": true,
	"__lookupGetter__": true, "__lookupSetter__": true, "isPrototypeOf": true, "propertyIsEnumerable": true,
	"toString": true, "valueOf": true, "__proto__": true, "toLocaleString": true,
}

// msgProtoName rejects a key written in the program that is one of
// protoNames, given the name.
const msgProtoName = "The key '%s' of a dictionary is not supported here: every JavaScript object inherits a property of that name from Object.prototype, which this would reach where the dictionary has no such key. Use a 'Map<string, …>', which has only the keys it was given."

// msgDictPattern rejects an object pattern whose source is a dictionary,
// given its type.
const msgDictPattern = "Destructuring a dictionary of type '%s' is not supported yet: read its values one by one, as in 'const a = d.a'."

// isDict reports whether t is a dictionary with a representation, possibly
// with null or undefined.
func (v *validator) isDict(t tsc.Type) bool {
	_, ok := v.dictRep(t)
	return ok
}

func (v *validator) dictRep(t tsc.Type) (typemap.Rep, bool) {
	r, err := v.m.ValueOf(t)
	if err != nil {
		return typemap.Rep{}, false
	}
	if r.Kind() == typemap.KindNullish {
		r = r.Elem()
	}
	return r, r.Kind() == typemap.KindDict
}

// isDictAccess reports whether n is a property or element access on a
// dictionary.
func (v *validator) isDictAccess(n *ast.Node) bool {
	return (n.Kind == ast.KindPropertyAccessExpression || n.Kind == ast.KindElementAccessExpression) && v.isDict(v.receiverType(n))
}

// recordType checks a reference to the type Record<K, V>.
func (v *validator) recordType(n *ast.Node) bool {
	m := v.mark()
	args := n.TypeArguments()
	v.walk(args[1])
	if !v.since(m) {
		v.checkType(n, nil, "the type", v.c.TypeAtLocation(n), false, false)
	}
	if !v.since(m) {
		v.walk(args[0]) // whose own report would say less
	}
	return false
}

// indexSignature allows [key: string]: V in an interface or type literal,
// whose own check reports any other key type, and other members beside it.
func (v *validator) indexSignature(n *ast.Node) bool {
	if p := n.Parent; p == nil || p.Kind != ast.KindInterfaceDeclaration && p.Kind != ast.KindTypeLiteral {
		return v.reject(n, "An index signature in a class is not supported: keep the dictionary in a field, as in 'values: Record<string, number> = {}'.")
	}
	if n.Type() == nil {
		return v.reject(n, "An index signature without a type annotation is not supported.")
	}
	if mods := n.Modifiers(); mods != nil {
		v.walkAll(mods.Nodes)
	}
	v.walk(n.Type())
	return false
}

// dictMember checks the property access n (d.member) on a dictionary.
func (v *validator) dictMember(n *ast.Node, member string) bool {
	if protoNames[member] {
		return v.reject(n, msgProtoName, member)
	}
	v.walk(n.Expression())
	return false
}

// dictIndex checks the element access n (d[k]) on a dictionary: a string, or
// a number, which JavaScript converts to one.
func (v *validator) dictIndex(n *ast.Node) bool {
	return v.dictKey(n.AsElementAccessExpression().ArgumentExpression, true)
}

// dictKey checks the type of k, a key of a dictionary, and, if named, that
// it is not known to be one of protoNames.
func (v *validator) dictKey(k *ast.Node, named bool) bool {
	t := v.typeOf(k)
	if v.anyIn(t) {
		return true
	}
	if !v.isString(t) && !v.isNumber(t) {
		return v.reject(k, "A key of type '%s' is not supported yet: the keys of a dictionary are strings, or numbers, which JavaScript converts to strings.", v.str(t))
	}
	members := t.UnionMembers()
	if members == nil {
		members = []tsc.Type{t}
	}
	for _, m := range members {
		if name := strings.Trim(v.str(m), `"`); named && m.Kind() == tsc.KindStringLiteral && protoNames[name] {
			return v.reject(k, msgProtoName, name)
		}
	}
	return true
}

// inDict checks k in d, where d is a dictionary.
func (v *validator) inDict(n *ast.Node) bool {
	b := n.AsBinaryExpression()
	if t := v.typeOf(b.Right); hasNullish(t) {
		return v.reject(b.Right, "'in' on a value of type '%s' is not supported: it may be null or undefined. Narrow it first.", v.str(t))
	}
	if v.dictKey(b.Left, false) {
		v.walk(b.Left)
	}
	v.walk(b.Right)
	return false
}

// deleteExpression allows delete d[k] and delete d.k on a dictionary.
func (v *validator) deleteExpression(n *ast.Node) bool {
	e := ast.SkipParentheses(n.Expression())
	switch {
	case !ast.IsAccessExpression(e): // tsc rejects it
		return v.reject(n, "'delete' is supported only on a property of a dictionary, as in 'delete d[k]'.")
	case ast.IsOptionalChain(e):
		return v.reject(n, "'delete' of an optional chain is not supported yet: test the receiver first.")
	}
	t := v.receiverType(e)
	if v.anyIn(t) {
		return false
	}
	if !v.isDict(t) {
		if !v.mappable(t) {
			v.deferred++ // as in propertyAccess
			return false
		}
		return v.reject(n, "'delete' on a value of type '%s' is not supported: weasel-ts deletes only the properties of dictionaries (Record<string, V>), as the other objects are Go structs, whose fields are fixed. Assign undefined to a property that may hold it, or use a dictionary or a Map.", v.str(t))
	}
	return true
}

// forInStatement allows for (const k in d) and for (let k in d) over a
// dictionary.
func (v *validator) forInStatement(n *ast.Node) bool {
	s := n.AsForInOrOfStatement()
	if s.Initializer.Kind != ast.KindVariableDeclarationList {
		return v.reject(s.Initializer, "A 'for…in' loop that assigns an existing variable is not supported yet: declare the loop variable with 'const' or 'let'.")
	}
	t := v.typeOf(s.Expression)
	m := v.mark()
	v.walk(s.Expression)
	switch {
	case v.since(m) || v.anyIn(t):
	case v.isArray(t) || v.isTuple(t):
		return v.reject(s.Expression, "A 'for…in' loop over a value of type '%s' is not supported: it would visit the indices as strings. Use 'for…of', over 'xs.entries()' where the indices are needed.", v.str(t))
	case !v.isDict(t):
		return v.reject(s.Expression, "A 'for…in' loop over a value of type '%s' is not supported: only the keys of dictionaries (Record<string, V>) can be iterated.", v.str(t))
	}
	v.walk(s.Initializer)
	v.walk(s.Statement)
	return false
}

// isDictLiteral reports whether the object literal n builds a dictionary:
// its contextual type is one, or that has no representation or is none, and
// its own type is ({ [k]: 1 }).
func (v *validator) isDictLiteral(n *ast.Node) bool {
	if ctx := v.c.ContextualType(n); !ctx.IsZero() {
		if _, err := v.m.ValueOf(ctx); err == nil {
			return v.isDict(ctx)
		}
	}
	return v.isDict(v.typeOf(n))
}

// dictLiteral checks the object literal of a dictionary: properties with
// any name but __proto__, which sets the prototype unless it is computed,
// shorthand properties, methods, and spreads of dictionaries.
func (v *validator) dictLiteral(n *ast.Node) bool {
	for _, p := range n.AsObjectLiteralExpression().Properties.Nodes {
		switch p.Kind {
		case ast.KindPropertyAssignment:
			switch name := p.Name(); {
			case name.Kind == ast.KindComputedPropertyName:
				v.walk(name)
			case name.Text() == "__proto__":
				v.reject(name, msgProtoProperty)
				continue
			case name.Kind == ast.KindStringLiteral || name.Kind == ast.KindNumericLiteral:
				v.walk(name)
			case !ast.IsIdentifier(name):
				v.reject(name, "This kind of property name is not supported yet.")
				continue
			}
			v.walk(p.Initializer())
		case ast.KindSpreadAssignment:
			e := p.Expression()
			m := v.mark()
			v.walk(e)
			if v.since(m) {
				continue
			}
			if t := v.typeOf(e); !v.isDict(t) && !v.anyIn(t) {
				v.report(diag.UnsupportedSyntax, p, "Spreading a value of type '%s' into a dictionary is not supported yet: only dictionaries, which may be null or undefined, can be spread into one. Write its properties one by one.", v.str(t))
			}
		default:
			v.walk(p)
		}
	}
	return false
}

// computedPropertyName allows [k]: v in the object literal of a dictionary.
func (v *validator) computedPropertyName(n *ast.Node) bool {
	p := n.Parent
	if p == nil || p.Kind != ast.KindPropertyAssignment || p.Parent == nil || !v.isDictLiteral(p.Parent) {
		return v.reject(n, "Computed property names are supported only in the object literal of a dictionary, one of a type such as 'Record<string, number>'.")
	}
	return v.dictKey(n.Expression(), false)
}
