package lower

import (
	"go/ast"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// The array methods (WSL-T-0023) lower to the methods and generic functions
// of rt.Array (rtsrc/rt/arraymethods.go):
//
//	xs.push(1, 2)               xs.Push(1, 2)
//	xs.map((x) => x * 2)        rt.ArrayMap(xs, func(x float64, _ float64, _ *rt.Array[float64]) float64 { … })
//	xs.reduce((a, x) => a + x, 0)  rt.ArrayReduce(xs, func(a float64, x float64, …) float64 { … }, 0)
//	xs.reduce((a, x) => a + x)     xs.Reduce(func(a float64, x float64, …) float64 { … })  (TypeError if empty)
//	xs.indexOf(3)               rt.ArrayIndexOf(xs, 3, 0)
//	xs.slice(1)                 xs.Slice(1, math.Inf(1))
//	xs.pop()                    xs.Pop()             (an rt.Opt[T], converted as an index read)
//	xs.sort()                   xs.Sort()            (xs.SortNulls() for elements T | null)
//
// A callback gets the representation func(T, float64, *rt.Array[T]) R: an
// arrow function written in place is lowered with it directly, ignoring the
// parameters it does not declare (see arrowFunction); any other function
// value is adapted (see adapt). A predicate whose result is not a boolean is
// tested for truthiness through rt.Predicate. A method that returns
// T | undefined (at, pop, shift, find, findLast) returns an rt.Opt[T] that
// is converted to the representation of the call's type as an index read
// is (narrowElement). Omitted optional index arguments are passed as the
// runtime expects them: 0 for a start, an index or a fromIndex, +Infinity
// for an end, the fromIndex of lastIndexOf and the deleteCount of splice;
// an argument of type number | undefined passes undefined as the same.

// arrayMethod lowers the call n of the array method member on recv with the
// arguments args: the receiver first, then the arguments left to right (see
// operands).
func (l *lowerer) arrayMethod(n, recv *tsast.Node, member string, args []*tsast.Node) value {
	// The receiver's representation, that of a new array of its elements, and
	// that of the elements.
	var seen, arr, elem typemap.Rep
	nodes := append([]*tsast.Node{recv}, args...)
	spread := make([]bool, len(nodes))
	result := typemap.Void // the representation of the call's result
	if t := l.typeAt(n); t.Kind() != tsc.KindVoid {
		result = l.valueRepOf(t, n)
	}
	vals := l.operands(nodes, func(i int, e *tsast.Node) value {
		if i == 0 {
			v := l.expr(e)
			if v.rep.Kind() != typemap.KindArray {
				l.internal(e, "'%s' on a value of representation %s", member, v.rep.Describe())
				v.rep = typemap.ArrayOf(typemap.Float64)
			}
			elem = v.rep.Elem()
			arr = typemap.ArrayOf(elem)
			seen = v.rep
			return v
		}
		j := i - 1 // the argument's index
		switch member {
		case "push", "unshift", "splice":
			switch {
			case member == "splice" && j < 2:
				return l.indexArg(e, false)
			case e.Kind == tsast.KindSpreadElement:
				spread[i] = true
				return l.spreadElems(e, elem)
			}
			return l.slot(e, elem)
		case "forEach":
			return l.callback(e, typemap.FuncOf(l.callbackParams(elem, seen), typemap.Void))
		case "map":
			return l.callback(e, typemap.FuncOf(l.callbackParams(elem, seen), result.Elem()))
		case "filter", "some", "every", "find", "findLast", "findIndex", "findLastIndex":
			return l.predicate(e, l.callbackParams(elem, seen))
		case "reduce":
			if j == 0 {
				params := append([]typemap.Rep{result}, l.callbackParams(elem, seen)...)
				return l.callback(e, typemap.FuncOf(params, result))
			}
			return l.slot(e, result)
		case "sort":
			v := l.expr(e)
			if v.rep.Kind() == typemap.KindUndefined {
				return v
			}
			return l.callback(e, typemap.FuncOf([]typemap.Rep{elem, elem}, typemap.Float64))
		case "indexOf", "lastIndexOf", "includes", "fill":
			if j == 0 {
				return l.slot(e, elem)
			}
			return l.indexArg(e, member == "fill" && j == 2)
		case "slice":
			return l.indexArg(e, j == 1)
		case "at":
			return l.indexArg(e, false)
		case "join":
			if l.staleRef(e) != nil {
				return value{x: rtCall("SeparatorAny", l.boxedValue(l.open(e), e).x), rep: typemap.String}
			}
			v := l.expr(e)
			switch v.rep.Kind() {
			case typemap.KindUndefined:
				return value{x: strLit(","), rep: typemap.String, pure: true}
			case typemap.KindOpt:
				return value{x: methodCall(v.x, "ValueOr", strLit(",")), rep: typemap.String}
			}
			return l.convert(v, typemap.String, e)
		case "concat":
			if lit := skipParens(e); lit.Kind == tsast.KindArrayLiteralExpression {
				// The parameter's type does not say that it is a T[].
				if l.expected == nil {
					l.expected = map[*tsast.Node]typemap.Rep{}
				}
				l.expected[lit] = arr
				defer delete(l.expected, lit)
			}
			v := refit(l.expr(e), arr)
			if v.rep.Like(arr) {
				if !v.rep.Elem().Fits(elem) {
					l.aliasRule5(e, v.rep, arr)
				}
				return v
			}
			v = l.convert(v, elem, e)
			return value{x: newArray(l.goType(elem, e), []ast.Expr{v.x}, false), rep: arr}
		}
		l.internal(e, "an argument of the array method '%s'", member)
		return l.expr(e)
	})
	xs := vals[0].x
	x := func(j int) ast.Expr { return vals[1+j].x }
	inf := func() ast.Expr { return l.mathCall("Inf", intLit(1)) }
	opt := func(j int, def func() ast.Expr) ast.Expr { // an optional argument
		if j < len(args) {
			return x(j)
		}
		return def()
	}
	zero := func() ast.Expr { return intLit(0) }
	items := func(from int) ([]ast.Expr, bool) {
		from = min(1+from, len(vals))
		return l.elements(vals[from:], spread[from:], l.goType(elem, n), nil)
	}
	variadic := func(call *ast.CallExpr, ellipsis bool) *ast.CallExpr {
		if ellipsis {
			call.Ellipsis = 1
		}
		return call
	}

	switch member {
	case "push", "unshift":
		elems, ellipsis := items(0)
		return value{x: variadic(methodCall(xs, map[string]string{"push": "Push", "unshift": "Unshift"}[member], elems...), ellipsis), rep: typemap.Float64}
	case "splice":
		elems, ellipsis := items(2)
		call := methodCall(xs, "Splice", append([]ast.Expr{opt(0, zero), opt(1, inf)}, elems...)...)
		return value{x: variadic(call, ellipsis), rep: arr, fresh: 1}
	case "forEach":
		return value{x: methodCall(xs, "ForEach", x(0)), rep: typemap.Void}
	case "map":
		return value{x: rtCall("ArrayMap", xs, x(0)), rep: result, fresh: 1}
	case "filter":
		if elem.Fits(result.Elem()) {
			return value{x: methodCall(xs, "Filter", x(0)), rep: result, fresh: 1}
		}
		return value{x: rtCall("ArrayFilterAs", xs, x(0), l.converter(elem, result.Elem(), n)), rep: result, fresh: 1}
	case "some", "every":
		return value{x: methodCall(xs, map[string]string{"some": "Some", "every": "Every"}[member], x(0)), rep: typemap.Bool}
	case "findIndex", "findLastIndex":
		return value{x: methodCall(xs, map[string]string{"findIndex": "FindIndex", "findLastIndex": "FindLastIndex"}[member], x(0)), rep: typemap.Float64}
	case "find", "findLast":
		return l.narrowElement(n, methodCall(xs, map[string]string{"find": "Find", "findLast": "FindLast"}[member], x(0)), elem)
	case "at":
		return l.narrowElement(n, methodCall(xs, "At", x(0)), elem)
	case "pop", "shift":
		return l.narrowElement(n, methodCall(xs, map[string]string{"pop": "Pop", "shift": "Shift"}[member]), elem)
	case "reduce":
		if len(args) == 1 {
			// The overload without an initial value: the result is an
			// element.
			if !elem.Fits(result) {
				l.internal(n, "reduce without an initial value to %s on elements of %s", result.Describe(), elem.Describe())
			}
			return value{x: methodCall(xs, "Reduce", x(0)), rep: result}
		}
		return value{x: rtCall("ArrayReduce", xs, x(0), x(1)), rep: result}
	case "indexOf", "includes":
		fn, rep := "ArrayIndexOf", typemap.Float64
		if member == "includes" {
			fn, rep = "ArrayIncludes", typemap.Bool
		}
		return value{x: rtCall(fn, xs, x(0), opt(1, zero)), rep: rep}
	case "lastIndexOf":
		return value{x: rtCall("ArrayLastIndexOf", xs, x(0), opt(1, inf)), rep: typemap.Float64}
	case "slice":
		return value{x: methodCall(xs, "Slice", opt(0, zero), opt(1, inf)), rep: arr, fresh: 1}
	case "fill":
		return value{x: methodCall(xs, "Fill", x(0), opt(1, zero), opt(2, inf)), rep: arr, fresh: vals[0].fresh}
	case "concat":
		var parts []ast.Expr
		for j := range args {
			parts = append(parts, x(j))
		}
		return value{x: methodCall(xs, "Concat", parts...), rep: arr, fresh: 1}
	case "join":
		return value{x: methodCall(xs, "Join", opt(0, func() ast.Expr { return strLit(",") })), rep: typemap.String}
	case "reverse":
		return value{x: methodCall(xs, "Reverse"), rep: arr, fresh: vals[0].fresh}
	case "sort":
		name := "Sort"
		var cmp []ast.Expr
		if len(args) > 0 && vals[1].rep.Kind() != typemap.KindUndefined {
			name, cmp = "SortFunc", []ast.Expr{x(0)}
		}
		if elem.Absent().Kind() == typemap.KindNull {
			name += "Nulls"
		}
		return value{x: methodCall(xs, name, cmp...), rep: arr, fresh: vals[0].fresh}
	}
	l.internal(n, "unexpected array method '%s'", member)
	return bad(result)
}

// callbackParams returns the parameters JavaScript passes to the callback of
// an array method on an array of representation arr: the element, its index
// and the array.
func (l *lowerer) callbackParams(elem, arr typemap.Rep) []typemap.Rep {
	return []typemap.Rep{elem, typemap.Float64, arr}
}

// callback lowers the function e, passed to an array method, to the
// representation want: an arrow function written in place directly with that
// signature if it fits (see fitsAs), any other function through an adapter
// (see convert).
func (l *lowerer) callback(e *tsast.Node, want typemap.Rep) value {
	if f := skipParens(e); f.Kind == tsast.KindArrowFunction {
		if own := l.signature(f); fitsAs(own, want) {
			typ, body := l.functionAs(f, want)
			return value{x: &ast.FuncLit{Type: typ, Body: body}, rep: want}
		}
	}
	return l.slot(e, want)
}

// predicate lowers the predicate e of an array method, which gets the
// parameters params, to a Go function that returns a bool: e itself if it
// returns a boolean, else rt.Predicate(e, func(r R) bool { … }), which tests
// e's result for truthiness, as JavaScript does.
func (l *lowerer) predicate(e *tsast.Node, params []typemap.Rep) value {
	own := present(l.repOf(l.typeAt(e), e))
	res := own.Result()
	want := typemap.FuncOf(params, typemap.Bool)
	if own.Kind() != typemap.KindFunc || res.Kind() == typemap.KindBool {
		return l.callback(e, want)
	}
	f := l.callback(e, typemap.FuncOf(params, res))
	defer l.enter()()
	r := l.scope.Fresh("r")
	test := l.truthy(value{x: ident(r), rep: res, pure: true}, e, false)
	lit := &ast.FuncLit{
		Type: &ast.FuncType{
			Params:  &ast.FieldList{List: []*ast.Field{{Names: []*ast.Ident{ident(r)}, Type: l.goType(res, e)}}},
			Results: &ast.FieldList{List: []*ast.Field{{Type: ident("bool")}}},
		},
		Body: &ast.BlockStmt{List: []ast.Stmt{&ast.ReturnStmt{Results: []ast.Expr{test}}}},
	}
	return value{x: rtCall("Predicate", f.x, lit), rep: want}
}

// indexArg lowers an index argument of an array method, of type number or
// number | undefined, to a float64: undefined is +Infinity for an end (of
// slice and fill), else 0, which is what the specification makes of it
// (ToIntegerOrInfinity(undefined) is 0: lastIndexOf(x, undefined) searches
// from 0, and splice(s, undefined) deletes nothing).
func (l *lowerer) indexArg(e *tsast.Node, end bool) value {
	if l.staleRef(e) != nil {
		fn := "AnyToNumber" // whose NaN counts as 0
		if end {
			fn = "EndIndexAny"
		}
		return value{x: rtCall(fn, l.boxedValue(l.open(e), e).x), rep: typemap.Float64}
	}
	v := l.expr(e)
	def := func() ast.Expr {
		if end {
			return l.mathCall("Inf", intLit(1))
		}
		return intLit(0)
	}
	switch v.rep.Kind() {
	case typemap.KindUndefined:
		return value{x: def(), rep: typemap.Float64, pure: true}
	case typemap.KindOpt:
		return value{x: methodCall(v.x, "ValueOr", def()), rep: typemap.Float64}
	}
	return l.convert(v, typemap.Float64, e)
}

// converter returns a Go function literal that converts a value of
// representation from to representation to: func(v From) To { return … }.
func (l *lowerer) converter(from, to typemap.Rep, node *tsast.Node) ast.Expr {
	defer l.enter()()
	v := l.scope.Fresh("v")
	conv := l.convert(value{x: ident(v), rep: from, pure: true}, to, node)
	return &ast.FuncLit{
		Type: &ast.FuncType{
			Params:  &ast.FieldList{List: []*ast.Field{{Names: []*ast.Ident{ident(v)}, Type: l.goType(from, node)}}},
			Results: &ast.FieldList{List: []*ast.Field{{Type: l.goType(to, node)}}},
		},
		Body: &ast.BlockStmt{List: []ast.Stmt{&ast.ReturnStmt{Results: []ast.Expr{conv.x}}}},
	}
}
