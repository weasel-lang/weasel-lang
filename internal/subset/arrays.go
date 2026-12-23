package subset

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// arrayMethods are the methods of arrays that the subset supports, as
// callees (WSL-T-0023). Every other array member but length is reported as
// not supported yet.
var arrayMethods = map[string]bool{
	"at": true, "concat": true, "every": true, "fill": true, "filter": true, "find": true,
	"findIndex": true, "findLast": true, "findLastIndex": true, "forEach": true,
	"includes": true, "indexOf": true, "join": true, "lastIndexOf": true, "map": true,
	"pop": true, "push": true, "reduce": true, "reverse": true, "shift": true,
	"slice": true, "some": true, "sort": true, "splice": true, "unshift": true,
}

// arrayMethodList names arrayMethods in messages.
const arrayMethodList = "at, concat, every, fill, filter, find, findIndex, findLast, findLastIndex, forEach, includes, indexOf, join, lastIndexOf, map, pop, push, reduce, reverse, shift, slice, some, sort, splice and unshift"

// predicateMethods are the array methods whose callback is a predicate,
// tested for truthiness.
var predicateMethods = map[string]bool{
	"every": true, "filter": true, "find": true, "findIndex": true, "findLast": true,
	"findLastIndex": true, "some": true,
}

// callbackMethods are the array methods that take a callback, followed by
// a thisArg (or, for reduce, an initial value).
var callbackMethods = map[string]bool{
	"every": true, "filter": true, "find": true, "findIndex": true, "findLast": true,
	"findLastIndex": true, "forEach": true, "map": true, "reduce": true, "some": true,
}

// arrayCall checks a call of the array method member (one of arrayMethods),
// beyond what the checker has checked:
//
//   - no callback method takes a thisArg (reduce's second argument is its
//     initial value; without one it throws on an empty array, WSL-T-0015);
//   - spread arguments only where they fill the items of push, unshift and
//     splice;
//   - indexOf, lastIndexOf and includes compare elements, which functions
//     cannot be; join and sort without a comparator convert elements to
//     strings, which needs the elements to have no functions;
//   - a predicate (of filter, some, every and the find family) returns a
//     value whose truthiness is supported (see testable);
//   - concat's arguments are arrays of the receiver's type, or elements
//     that are not arrays: JavaScript spreads every array argument, so an
//     array (or tuple) that would be one element of an array of arrays is
//     rejected;
//   - the call's result has a Go representation (map to void, for one,
//     has none).
func (v *validator) arrayCall(n *ast.Node, member string) bool {
	callee := ast.SkipParentheses(n.Expression())
	args := n.Arguments()
	switch {
	case member == "reduce" && len(args) > 2,
		member != "reduce" && callbackMethods[member] && len(args) > 1:
		v.report(diag.UnsupportedLibrary, args[len(args)-1], "The 'thisArg' argument of '%s' is not supported yet: weasel-ts has no 'this'.", member)
		return false
	}
	for i, a := range args {
		if a.Kind == ast.KindSpreadElement && !(member == "push" || member == "unshift" || member == "splice" && i >= 2) {
			v.report(diag.UnsupportedLibrary, a, "A spread argument to '%s' is not supported yet: spread is supported in the items of push, unshift and splice.", member)
			return false
		}
	}
	m := v.mark()
	v.walk(n.Expression())
	v.walkAll(args)
	if v.since(m) {
		return false
	}
	recvType := v.receiverType(callee)
	recv, err := v.m.ValueOf(recvType)
	if err != nil || recv.Kind() != typemap.KindArray {
		// Reported where the receiver comes from.
		v.deferred++
		return false
	}
	elem := recv.Elem()
	switch {
	case member == "indexOf" || member == "lastIndexOf" || member == "includes":
		if elem.Kind() == typemap.KindFunc || elem.Kind() == typemap.KindNullish && elem.Elem().Kind() == typemap.KindFunc {
			v.report(diag.UnsupportedLibrary, n, "'%s' on an array of functions is not supported: weasel-ts cannot compare functions.", member)
		}
	case member == "join" || member == "sort" && len(args) == 0:
		if !printableRep(elem) {
			v.report(diag.UnsupportedLibrary, n, "'%s' on an array of type '%s' is not supported yet: it converts the elements to strings, and weasel-ts converts numbers, strings, booleans, null, undefined and arrays and tuples of these, not functions or objects.", member, v.str(recvType))
		}
	case member == "concat":
		// JavaScript spreads a tuple too, which is an array there.
		isArray := func(r typemap.Rep) bool { return r.Kind() == typemap.KindArray || r.Kind() == typemap.KindTuple }
		nested := isArray(elem) || elem.Kind() == typemap.KindNullish && isArray(elem.Elem())
		for _, a := range args {
			t := v.typeOf(a)
			r, err := v.m.ValueOf(t)
			switch {
			case err != nil:
			case r.Like(recv) && hasNullish(t):
				v.report(diag.UnsupportedLibrary, a, "'concat' of a value of type '%s' is not supported yet: it is an array that may be absent, which JavaScript spreads or adds as an element depending on its value. Narrow it first.", v.str(t))
			case r.Like(recv):
				// The lowering checks that the arrays inside it may be
				// shared (WSL-A-0003 rule 5).
			case ast.SkipParentheses(a).Kind == ast.KindArrayLiteralExpression && r.Kind() == typemap.KindArray && r.Elem().Kind() == elem.Kind():
				// The lowering builds it for the receiver's elements.
			case nested:
				v.report(diag.UnsupportedLibrary, a, "'concat' of a single element to an array of arrays or tuples is not supported: JavaScript spreads every argument that is an array. Wrap the element in an array, as in 'xss.concat([xs])'.")
			case v.isTuple(t):
				v.report(diag.UnsupportedLibrary, a, "'concat' of a tuple of type '%s' is not supported yet: write an array of its elements instead, as in 'xs.concat([t[0], t[1]])'.", v.str(t))
			case v.isArray(t):
				v.report(diag.UnsupportedLibrary, a, "'concat' of an array of type '%s' to one of type '%s' is not supported yet: the element types must have the same Go representation.", v.str(t), v.str(recvType))
			default:
				if _, ok := typemap.Convert(r, elem); !ok {
					v.report(diag.UnsupportedLibrary, a, "'concat' of a value of type '%s' to an array of type '%s' is not supported yet: it is neither an array of the same type nor an element.", v.str(t), v.str(recvType))
				}
			}
		}
	case predicateMethods[member] && len(args) > 0:
		sigs := v.c.CallSignatures(v.typeOf(args[0]))
		if len(sigs) == 1 {
			if rt := v.c.ReturnTypeOfSignature(sigs[0]); !v.testable(rt) && !v.anyIn(rt) {
				v.report(diag.UnsupportedLibrary, args[0], "A predicate of '%s' that returns '%s' is not supported: it must return a boolean, number or string, or one of these that may be undefined or null.", member, v.str(rt))
			}
		}
	}
	if t := v.typeOf(n); member != "forEach" && !v.mappable(t) && !v.anyIn(t) {
		v.checkType(n, nil, "the result of '"+member+"'", t, false, false)
	}
	return false
}
