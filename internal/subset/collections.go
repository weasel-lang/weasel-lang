package subset

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Maps and sets (WSL-T-0046): new Map and new Set, empty or from an array,
// the methods of mapMethods and setMethods, size, and for…of. Their
// iterators (keys(), values(), entries()), and spreading them or building
// them from anything but an array, are not supported yet (WSL-T-0047).

// mapMethods and setMethods are the methods of maps and sets that the
// subset supports, as callees.
var (
	mapMethods = map[string]bool{"clear": true, "delete": true, "forEach": true, "get": true, "has": true, "set": true}
	setMethods = map[string]bool{"add": true, "clear": true, "delete": true, "forEach": true, "has": true,
		"difference": true, "intersection": true, "isDisjointFrom": true, "isSubsetOf": true, "isSupersetOf": true, "symmetricDifference": true, "union": true}
	// iteratorMethods are the methods that return an iterator.
	iteratorMethods = map[string]bool{"entries": true, "keys": true, "values": true}
	// setArgument holds the methods of sets that take a set.
	setArgument = map[string]bool{"difference": true, "intersection": true, "isDisjointFrom": true, "isSubsetOf": true, "isSupersetOf": true, "symmetricDifference": true, "union": true}
)

// The names of mapMethods and setMethods in messages.
const (
	mapMethodList = "clear, delete, forEach, get, has and set"
	setMethodList = "add, clear, delete, forEach, has, difference, intersection, isDisjointFrom, isSubsetOf, isSupersetOf, symmetricDifference and union"
)

// isCollectionConstructor reports whether s is the standard library's Map
// or Set.
func isCollectionConstructor(s tsc.Symbol) bool {
	_, ok := typemap.CollectionName(s)
	return ok
}

// isCollection reports whether t is a map or a set with a representation,
// possibly with null or undefined.
func (v *validator) isCollection(t tsc.Type) bool {
	r, err := v.m.ValueOf(t)
	if err != nil {
		return false
	}
	if r.Kind() == typemap.KindNullish {
		r = r.Elem()
	}
	return r.Kind() == typemap.KindMap || r.Kind() == typemap.KindSet
}

// collectionMethod reports whether member is a supported method of t, a map
// or a set.
func collectionMethod(t tsc.Type, member string) bool {
	if name, _ := typemap.CollectionName(t.Symbol()); name == "Map" {
		return mapMethods[member]
	}
	return setMethods[member]
}

// collectionType checks a reference to the type Map, Set, ReadonlyMap or
// ReadonlySet: its type arguments, then that it has a representation.
func (v *validator) collectionType(n *ast.Node) bool {
	m := v.mark()
	v.walkAll(n.TypeArguments())
	if !v.since(m) {
		v.checkType(n, nil, "the type", v.c.TypeAtLocation(n), false, false)
	}
	return false
}

// newCollection checks new Map(…) and new Set(…) (name): its type
// arguments, its argument, and that the new map or set has a representation,
// from its own type or, where that has none, from its context: new Map()
// without type arguments has the type Map<any, any>. The argument is an
// array: of tuples of two elements for a map, which an array literal of
// array literals is too.
func (v *validator) newCollection(n *ast.Node, name string) bool {
	m := v.mark()
	v.walkAll(n.TypeArguments())
	args := n.Arguments()
	v.walkAll(args)
	if v.since(m) {
		return false
	}
	t := v.typeOf(n)
	if !v.mappable(t) {
		if ctx := v.c.ContextualType(n); !ctx.IsZero() && v.isCollection(ctx) {
			t = ctx
		} else {
			if p, c := parentSkippingParens(n); p != nil && p.Kind == ast.KindVariableDeclaration && p.Initializer() == c {
				return false // reported as the variable's type
			}
			v.checkType(n, nil, "'new "+name+"(…)'", t, false, false)
			return false
		}
	}
	if len(args) == 0 {
		return false
	}
	arg := skipConst(args[0])
	at := v.typeOf(args[0])
	switch {
	case args[0].Kind == ast.KindSpreadElement:
		v.reject(args[0], "A spread argument to 'new %s' is not supported yet.", name)
	case arg.Kind == ast.KindArrayLiteralExpression:
		if name == "Map" {
			v.mapEntries(arg)
		}
	case arg.Kind == ast.KindNullKeyword || ast.IsIdentifier(arg) && arg.Text() == "undefined" && absentOnly(at):
	case hasNullish(at):
		v.reject(arg, "'new %s' of a value of type '%s' is not supported yet: it may be null or undefined. Narrow it first.", name, v.str(at))
	case v.isTuple(at) || v.c.IsTupleType(at):
		v.reject(arg, "'new %s' of a tuple of type '%s' is not supported yet: %s.", name, v.str(at), tupleAdvice)
	case !v.isArray(at):
		v.reject(arg, "'new %s' of a value of type '%s' is not supported yet: only an array can be its argument.", name, v.str(v.c.BaseTypeOfLiteralType(at)))
	case name == "Map" && !v.isPair(v.c.ElementTypeOfArrayType(at)):
		v.reject(arg, "'new Map' of an array of type '%s' is not supported yet: its elements must be tuples [K, V].", v.str(at))
	}
	return false
}

// mapEntries checks the elements of lit, the array literal that is the
// argument of new Map: array literals of two elements, tuples and spreads
// of arrays of tuples.
func (v *validator) mapEntries(lit *ast.Node) {
	for _, e := range lit.Elements() {
		x := skipConst(e)
		if x.Kind == ast.KindArrayLiteralExpression && len(x.Elements()) == 2 && isPlainArrayLiteral(x) {
			continue
		}
		t := v.typeOf(x)
		if x.Kind == ast.KindSpreadElement {
			t = v.c.ElementTypeOfArrayType(v.typeOf(x.Expression()))
		}
		if !v.isPair(t) {
			v.reject(x, "An entry of 'new Map' that is not a tuple [K, V] is not supported yet.")
		}
	}
}

// isPair reports whether t is a tuple type of two elements with a
// representation.
func (v *validator) isPair(t tsc.Type) bool {
	if t.IsZero() {
		return false
	}
	r, err := v.m.ValueOf(t)
	return err == nil && r.Tuple() != nil && len(r.Tuple().Fields()) == 2
}

// skipConst returns e without parentheses and 'as const'.
func skipConst(e *ast.Node) *ast.Node {
	for e.Kind == ast.KindParenthesizedExpression || e.Kind == ast.KindAsExpression {
		e = e.Expression()
	}
	return e
}

// isIteratorCall reports whether e calls keys(), values() or entries() of a
// map or a set, which collectionMember reports.
func (v *validator) isIteratorCall(e *ast.Node) bool {
	e = ast.SkipParentheses(e)
	if e.Kind != ast.KindCallExpression {
		return false
	}
	callee := ast.SkipParentheses(e.Expression())
	return callee.Kind == ast.KindPropertyAccessExpression && iteratorMethods[callee.Name().Text()] && v.isCollection(v.receiverType(callee))
}

// collectionMember checks the member access n (m.member) on t, a map or a
// set: size, read, and the supported methods as callees. It reports whether
// the receiver is to be walked.
func (v *validator) collectionMember(n *ast.Node, t tsc.Type, member string) bool {
	kind, list := "Map", mapMethodList
	if name, _ := typemap.CollectionName(t.Symbol()); name == "Set" {
		kind, list = "Set", setMethodList
	}
	switch {
	case member == "size":
		return true // tsc rejects assigning to it
	case collectionMethod(t, member) && isCallee(n):
		return true
	case collectionMethod(t, member):
		v.report(diag.UnsupportedLibrary, n, "'%s' is supported only when called directly, as in 'm.%s(…)'.", member, member)
	case iteratorMethods[member]:
		v.report(diag.UnsupportedLibrary, n, "The %s method '%s' is not supported yet: iterate the %s itself, with 'for…of' or 'forEach'.", kind, member, kind)
	default:
		v.report(diag.UnsupportedLibrary, n, "The %s property '%s' is not supported yet: the supported ones are size and the methods %s.", kind, member, list)
	}
	return false
}

// collectionCall checks a call of the method member (one of mapMethods or
// setMethods) of a map or a set, beyond what the checker has checked:
// forEach takes no thisArg, no argument is a spread, and the argument of the
// methods that combine two sets is a set whose values, and the result's,
// have the same Go type.
func (v *validator) collectionCall(n *ast.Node, member string) bool {
	args := n.Arguments()
	if member == "forEach" && len(args) > 1 {
		v.report(diag.UnsupportedLibrary, args[1], "The 'thisArg' argument of '%s' is not supported yet: weasel-ts has no 'this'.", member)
		return false
	}
	for _, a := range args {
		if a.Kind == ast.KindSpreadElement {
			v.report(diag.UnsupportedLibrary, a, "A spread argument to '%s' is not supported yet.", member)
			return false
		}
	}
	m := v.mark()
	v.walk(n.Expression())
	v.walkAll(args)
	if v.since(m) || !setArgument[member] || len(args) != 1 {
		return false
	}
	st, at := v.receiverType(ast.SkipParentheses(n.Expression())), v.typeOf(args[0])
	if v.anyIn(at) {
		return false
	}
	set, _ := v.m.ValueOf(st)
	arg, err := v.m.ValueOf(at)
	if err != nil || arg.Kind() != typemap.KindSet {
		v.report(diag.UnsupportedLibrary, args[0], "'%s' with an argument of type '%s' is not supported yet: the argument must be a Set.", member, v.str(at))
		return false
	}
	if !arg.Elem().Equal(set.Elem()) {
		v.report(diag.UnsupportedLibrary, args[0], "'%s' of a value of type '%s' with one of type '%s' is not supported yet: the values of both sets must have the same Go representation.", member, v.str(st), v.str(at))
		return false
	}
	t := v.typeOf(n)
	if ast.IsOptionalChain(n) {
		t = v.c.NonNullableType(t)
	}
	if v.isBoolean(t) {
		return false
	}
	if res, err := v.m.ValueOf(t); err != nil {
		v.checkType(n, nil, "the result of '"+member+"'", t, false, false)
	} else if res.Kind() != typemap.KindSet || !res.Elem().Equal(set.Elem()) {
		v.report(diag.UnsupportedLibrary, n, "'%s' with the result type '%s' is not supported yet: its values must have the same Go representation as those of the sets.", member, v.str(t))
	}
	return false
}
