package subset

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Iterables (WSL-T-0047, WSL-I-0006 decision C): arrays, strings, maps and
// sets, and the iterators that keys(), values() and entries() of arrays,
// maps and sets return, are operands of what consumes their values at once:
// for…of, a spread element, the first argument of Array.from, and the
// argument of new Map, new Set and Object.fromEntries. An iterator anywhere else is a value,
// which the subset does not have (WSL2001).

// iteratorMethods are the methods of arrays, maps and sets that return an
// iterator.
var iteratorMethods = map[string]bool{"entries": true, "keys": true, "values": true}

// iteratorTypes are the standard library's types of iterators and of what
// has one.
var iteratorTypes = map[string]bool{
	"ArrayIterator": true, "MapIterator": true, "SetIterator": true, "StringIterator": true,
	"Iterable": true, "IterableIterator": true, "Iterator": true, "IteratorObject": true,
}

// isIteratorType reports whether t is one of iteratorTypes. A value of such
// a type is reported where it comes from: a call (iteratorCall) or an
// annotation (typeReference).
func isIteratorType(t tsc.Type) bool {
	return t.Kind() == tsc.KindObject && iteratorTypes[t.Symbol().Name()] && t.Symbol().IsStandardLibrary()
}

// isIteratorCall reports whether e calls keys(), values() or entries() of an
// array, a map or a set.
func (v *validator) isIteratorCall(e *ast.Node) bool {
	e = ast.SkipParentheses(e)
	if e.Kind != ast.KindCallExpression {
		return false
	}
	callee := ast.SkipParentheses(e.Expression())
	if callee.Kind != ast.KindPropertyAccessExpression || !iteratorMethods[callee.Name().Text()] {
		return false
	}
	t := v.receiverType(callee)
	return v.isArray(t) || v.isCollection(t)
}

// isOperand reports whether the value of n is consumed at once.
func (v *validator) isOperand(n *ast.Node) bool {
	p, c := parentSkippingParens(n)
	if p == nil {
		return false
	}
	switch p.Kind {
	case ast.KindForOfStatement:
		return p.AsForInOrOfStatement().Expression == c
	case ast.KindSpreadElement:
		return true
	case ast.KindCallExpression:
		name, _ := v.objectFunction(p)
		return len(p.Arguments()) > 0 && p.Arguments()[0] == c && (v.isArrayFrom(p) || name == "fromEntries")
	case ast.KindNewExpression:
		callee := ast.SkipParentheses(p.Expression())
		return len(p.Arguments()) > 0 && p.Arguments()[0] == c && ast.IsIdentifier(callee) && isCollectionConstructor(v.c.SymbolAtLocation(callee))
	}
	return false
}

// iteratorCall checks the call n of keys(), values() or entries() (see
// isIteratorCall): that it is an operand, and that its values have a
// representation.
func (v *validator) iteratorCall(n *ast.Node) bool {
	callee := ast.SkipParentheses(n.Expression())
	switch {
	case ast.IsOptionalChain(n):
		v.report(diag.UnsupportedType, n, "An iterator from an optional chain is not supported: test the receiver of '%s' first, and use 'Array.from(…)' where the iterator's values are needed later.", callee.Name().Text())
		return false
	case !v.isOperand(n):
		v.report(diag.UnsupportedType, n, "An iterator as a value is not supported: it can only be consumed at once, by 'for…of', a spread, 'Array.from', 'new Map', 'new Set' or 'Object.fromEntries'. Make an array of its values instead, with 'Array.from(%s)'.", iteratorText(n))
		return false
	}
	m := v.mark()
	v.walk(callee.Expression())
	if v.since(m) {
		return false
	}
	if args := v.c.TypeArguments(v.typeOf(n)); len(args) > 0 {
		v.checkType(n, nil, "the values of '"+callee.Name().Text()+"()'", args[0], false, false)
	}
	return false
}

// iteratorText returns the text of the expression n for a suggestion, or …
// if it is long.
func iteratorText(n *ast.Node) string {
	if s := scanner.GetTextOfNode(n); len(s) <= 40 {
		return s
	}
	return "…"
}

// isIterable reports whether the operand e, which has been walked, is one
// whose values the subset iterates.
func (v *validator) isIterable(e *ast.Node) bool {
	t := v.typeOf(e)
	return v.isArray(t) || v.isString(t) || v.isCollection(t) || v.isIteratorCall(e)
}

// yieldsPairs reports whether the operand e yields entries of two elements:
// a map, entries(), or tuples of two in an array, a set or an iterator.
func (v *validator) yieldsPairs(e *ast.Node) bool {
	t := v.typeOf(e)
	if v.isArray(t) {
		return v.isPair(v.c.ElementTypeOfArrayType(t))
	}
	if name, _ := typemap.CollectionName(t.Symbol()); name == "Map" {
		return true
	}
	if args := v.c.TypeArguments(t); len(args) > 0 && !v.isString(t) {
		return v.isPair(args[0]) // of a set or an iterator
	}
	return false
}

// isSymbolIterator reports whether the element access n is x[Symbol.iterator].
func (v *validator) isSymbolIterator(n *ast.Node) bool {
	a := ast.SkipParentheses(n.AsElementAccessExpression().ArgumentExpression)
	if a.Kind != ast.KindPropertyAccessExpression || a.Name().Text() != "iterator" {
		return false
	}
	g, ok := v.global(ast.SkipParentheses(a.Expression()))
	return ok && g == "Symbol"
}

// --- Array.from ---

// isArrayFrom reports whether n is a call of Array.from.
func (v *validator) isArrayFrom(n *ast.Node) bool {
	callee := ast.SkipParentheses(n.Expression())
	if callee.Kind != ast.KindPropertyAccessExpression || callee.Name().Text() != "from" {
		return false
	}
	g, ok := v.global(ast.SkipParentheses(callee.Expression()))
	return ok && g == "Array"
}

// arrayFrom checks the call n of Array.from: of an iterable, with or without
// a callback, or of an object literal { length: n } with one (see
// arrayFromLength); no thisArg. Type arguments are checked as types.
func (v *validator) arrayFrom(n *ast.Node) bool {
	args := n.Arguments()
	if ast.IsOptionalChain(n) {
		v.report(diag.UnsupportedLibrary, n, "'Array.from' in an optional chain is not supported: 'Array' is never undefined. Write '.' instead of '?.'.")
		return false
	}
	for _, a := range args {
		if a.Kind == ast.KindSpreadElement {
			v.report(diag.UnsupportedLibrary, a, "A spread argument to 'Array.from' is not supported yet.")
			return false
		}
	}
	if len(args) > 2 {
		v.report(diag.UnsupportedLibrary, args[2], "The 'thisArg' argument of 'Array.from' is not supported yet: weasel-ts has no 'this'.")
		return false
	}
	m := v.mark()
	v.walkAll(n.TypeArguments())
	if len(args) == 0 {
		return false // reported by tsc
	}
	t := v.arrayFromType(n)
	if len(args) == 2 && v.mappable(t) {
		// The callback is lowered with the element type of the result, so
		// that '() => []' makes a number[] for a number[][].
		if f := skipConst(args[1]); f.Kind == ast.KindArrowFunction && f.Type() == nil {
			v.contextResult = f
		}
	}
	if lit := skipConst(args[0]); lit.Kind == ast.KindObjectLiteralExpression {
		if !v.arrayFromLength(n, lit) {
			return false
		}
	} else {
		v.walkAll(args)
		if v.since(m) {
			return false
		}
		if t := v.typeOf(args[0]); !v.isIterable(args[0]) {
			switch {
			case v.anyIn(t):
			case isIteratorType(t):
				v.deferred++
			case v.isTuple(t) || v.c.IsTupleType(t):
				v.report(diag.UnsupportedLibrary, args[0], "'Array.from' of a tuple of type '%s' is not supported yet: %s.", v.str(t), tupleAdvice)
			default:
				v.report(diag.UnsupportedLibrary, args[0], "'Array.from' of a value of type '%s' is not supported yet: it takes an array, a string, a map, a set or one of their iterators, or an object literal with only a length, as in 'Array.from({ length: n }, (_, i) => …)'.", v.str(t))
			}
			return false
		}
		if arg := skipConst(args[0]); arg.Kind != ast.KindArrayLiteralExpression && !v.iterableBranches(arg) {
			return false
		}
	}
	if v.since(m) {
		return false
	}
	if !v.anyIn(t) {
		v.checkType(n, nil, "the result of 'Array.from'", t, false, false)
	}
	return false
}

// arrayFromType returns the type of the call n of Array.from, or its
// contextual type if that is an array type that fits and its own type has no
// representation: tsc infers never[][] from '() => []' whatever the context
// expects.
func (v *validator) arrayFromType(n *ast.Node) tsc.Type {
	t := v.typeOf(n)
	if v.isNeverArray(t) {
		if ctx := v.c.ContextualType(n); !ctx.IsZero() && v.isArray(ctx) && v.mappable(ctx) && v.c.IsTypeAssignableTo(t, ctx) {
			return ctx
		}
	}
	return t
}

// isNeverArray reports whether t is never[], the type of [], or an array of
// it.
func (v *validator) isNeverArray(t tsc.Type) bool {
	if !v.isArray(t) {
		return false
	}
	e := v.c.ElementTypeOfArrayType(t)
	return isNever(e) || v.isNeverArray(e)
}

// arrayFromLength checks Array.from({ length: n }, f), with the object
// literal lit, and reports whether nothing was reported. The property length
// must be the only one. JavaScript passes f undefined for each missing
// element, whatever its first parameter's type says, so f must not use that
// parameter; without f the elements would be undefined.
func (v *validator) arrayFromLength(n, lit *ast.Node) bool {
	args := n.Arguments()
	props := lit.AsObjectLiteralExpression().Properties.Nodes
	bad := func(at *ast.Node, format string, a ...any) bool {
		v.report(diag.UnsupportedLibrary, at, format, a...)
		return false
	}
	if len(props) != 1 || props[0].Kind != ast.KindPropertyAssignment && props[0].Kind != ast.KindShorthandPropertyAssignment ||
		!ast.IsIdentifier(props[0].Name()) || props[0].Name().Text() != "length" {
		return bad(args[0], "'Array.from' of an object literal is supported only if 'length' is its only property, as in 'Array.from({ length: n }, (_, i) => …)'.")
	}
	m := v.mark()
	length := props[0].Name()
	if props[0].Kind == ast.KindPropertyAssignment {
		length = props[0].Initializer()
	}
	v.walk(length)
	if v.since(m) {
		return false
	}
	if t := v.typeOf(length); props[0].Kind == ast.KindPropertyAssignment && !v.isNumber(t) {
		if !v.anyIn(t) {
			return bad(length, "A length of type '%s' is not supported: it must be a number.", v.str(t))
		}
		return false
	}
	if len(args) < 2 {
		return bad(n, "'Array.from({ length: n })' without a callback is not supported: every element of the array would be undefined. Give it a callback that makes the elements, as in 'Array.from({ length: n }, () => 0)'.")
	}
	f := skipConst(args[1])
	if f.Kind != ast.KindArrowFunction {
		v.walk(args[1])
		if v.since(m) {
			return false
		}
		if sigs := v.c.CallSignatures(v.typeOf(f)); len(sigs) != 1 || len(sigs[0].Parameters()) > 0 {
			return bad(args[1], "This callback of 'Array.from({ length: n }, …)' is not supported: JavaScript calls it with undefined as its first argument. Write an arrow function that uses only the index, as in '(_, i) => f(i)'.")
		}
		return true
	}
	for i, p := range f.Parameters() {
		d := p.AsParameterDeclaration()
		switch plain := ast.IsIdentifier(p.Name()) && d.DotDotDotToken == nil && d.Initializer == nil && d.QuestionToken == nil; {
		case i == 0 && (!plain || v.isUsed(p, f)):
			return bad(p, "The first parameter of the callback of 'Array.from({ length: n }, …)' must be a name that the callback does not use: it is always undefined, whatever its type says. Use the second one, the index, as in '(_, i) => …'.")
		case i == 0:
			v.unusedParam = p
		case i > 1 || !plain || v.typeOf(p.Name()).Kind() != tsc.KindNumber:
			return bad(p, "This parameter of the callback of 'Array.from({ length: n }, …)' is not supported: the callback takes two, and the second is the index, a number, as in '(_, i) => …'.")
		}
	}
	v.walk(args[1])
	return !v.since(m)
}

// isUsed reports whether the function f refers to its parameter p.
func (v *validator) isUsed(p, f *ast.Node) bool {
	s := v.c.SymbolAtLocation(p.Name())
	used := false
	var visit func(n *ast.Node) bool
	visit = func(n *ast.Node) bool {
		if ast.IsIdentifier(n) && n != p.Name() {
			r := v.c.SymbolAtLocation(n)
			if q := n.Parent; q != nil && q.Kind == ast.KindShorthandPropertyAssignment && q.Name() == n {
				r = v.c.ShorthandAssignmentValueSymbol(q)
			}
			used = used || r == s
		}
		n.ForEachChild(visit)
		return used
	}
	f.ForEachChild(visit)
	return used
}
