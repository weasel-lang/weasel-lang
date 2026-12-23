package lower

import (
	"go/ast"
	"go/token"
	"strconv"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Optional, default and rest parameters, spread, and function adapters.
//
// An optional parameter (b?: T) and a parameter with a default value
// (b = e) have the representation of T | undefined in the Go signature
// (typemap.Mapper.SignatureOf): an rt.Opt[T], or for a reference the
// reference, nil being undefined. A call that leaves the argument out passes
// that absent value, as does a call that passes undefined. A default value is
// applied in the callee, at the top of its body, in parameter order, so that
// it is evaluated at each call that needs it and may use the parameters
// before it:
//
//	function f(a: number, b = 2, c = a * b)
//
//	func f(a float64, b_ rt.Opt[float64], c_ rt.Opt[float64]) {
//		b := b_.ValueOr(2)              (a literal default)
//		c, ok := c_.Get()
//		if !ok {
//			c = float64(a * b)
//		}
//
// Inside the function, the parameter has the checker's type, T (the Go
// parameter gets a fresh name and the TypeScript name is a local variable).
// A reference parameter is completed in place: if xs == nil { xs = … }.
//
// A rest parameter (...xs: T[]) is the trailing *rt.Array[T] of a Func that
// HasRest. The caller builds a new array from the remaining arguments,
// rt.NewArray[T](a, b), or rt.NewArray[T]() for none.
//
// A spread element ...xs copies the elements of the array xs when it is
// evaluated (xs.Spread(), or rt.SpreadMap(xs, conv) where the elements are
// converted), so that the array it builds is new: in an array literal, in
// the arguments for a rest parameter, and in the arguments of push,
// console.log and console.error. The runs of other elements are Go slice
// literals, and rt.Concat joins the parts in order:
//
//	[...a, 0, ...b]   rt.NewArray[float64](rt.Concat(a.Spread(), []float64{0}, b.Spread())...)
//	f(1, ...xs)       f(1, rt.NewArray[float64](xs.Spread()...))
//
// A function value whose Go type differs from the function type it flows
// into (TypeScript lets a function with fewer parameters, with optional ones,
// or with a result stand for a function type with more parameters or without
// a result) is wrapped in an adapter: a function literal of the expected
// type that calls it, passing the absent value for the optional parameters
// it does not get (see adapt).

// parameters declares the parameters of the function n with the
// representations of sig (its own signature, or one with more parameters, see
// functionAs) and returns the Go parameter list and the prologue: the
// statements that apply the default values.
func (l *lowerer) parameters(n *tsast.Node, sig typemap.Rep) (*ast.FieldList, []ast.Stmt) {
	params := n.Parameters()
	fields := &ast.FieldList{}
	var prologue []ast.Stmt
	ok := "" // the flag of c, ok := c_.Get(), once declared
	var prev typemap.Rep
	for i, rep := range sig.Params() {
		goName := "_" // a parameter the function does not declare
		at := n
		if i < len(params) {
			p := params[i]
			at = p
			if tsast.IsBindingPattern(p.Name()) {
				var stmts []ast.Stmt
				goName, stmts = l.patternParam(p, rep)
				prologue = append(prologue, stmts...)
			} else if p.Initializer() != nil {
				var stmts []ast.Stmt
				goName, stmts = l.defaultParam(p, rep, &ok)
				prologue = append(prologue, stmts...)
			} else {
				goName = l.declare(p, false)
				if local := l.declaredRep(l.a.symbolOf(p), p); !fitsParam(sig, i, local) {
					l.internal(p, "the parameter has the representation %s in the signature and %s in the function", rep.Describe(), local.Describe())
				}
			}
		}
		// Consecutive parameters of one type share it: func(a, b float64).
		if i > 0 && rep.Like(prev) {
			f := fields.List[len(fields.List)-1]
			f.Names = append(f.Names, ident(goName))
			continue
		}
		fields.List = append(fields.List, &ast.Field{Names: []*ast.Ident{ident(goName)}, Type: l.goType(rep, at)})
		prev = rep
	}
	return fields, prologue
}

// fitsParam reports whether what a caller passes for the parameter i of a
// function of representation sig can be used as a local: a rest parameter,
// which is a new array, if its elements can.
func fitsParam(sig typemap.Rep, i int, local typemap.Rep) bool {
	rep := sig.Params()[i]
	if sig.HasRest() && i == len(sig.Params())-1 && local.Kind() == typemap.KindArray {
		rep, local = rep.Elem(), local.Elem()
	}
	return rep.Fits(local)
}

// defaultParam declares the parameter p, which has a default value and the
// representation rep in the Go signature, and returns the Go name of the
// parameter and the statements that apply the default value where the
// argument is undefined (see the top of this file). *ok is the Go name of
// the flag of rt.Opt.Get, which the first parameter that needs it declares.
func (l *lowerer) defaultParam(p *tsast.Node, rep typemap.Rep, ok *string) (string, []ast.Stmt) {
	sym := l.a.symbolOf(p)
	local := l.declaredRep(sym, p)
	init := p.Initializer()
	name := l.declare(p, false)
	if rep.IsReference() && rep.Fits(local) {
		// The same Go type: complete the parameter in place.
		body := l.deliver(init, sink{kind: sinkStore, rep: local, name: name})
		test := binary(ident(name), token.EQL, ident("nil"))
		return name, []ast.Stmt{at(l, &ast.IfStmt{Cond: test, Body: &ast.BlockStmt{List: body}}, p)}
	}
	goName := l.scope.Fresh(name + "_")
	param := value{x: ident(goName), rep: rep, pure: true}
	var out []ast.Stmt
	isOpt := rep.Kind() == typemap.KindOpt && rep.Absent().Kind() == typemap.KindUndefined
	switch {
	case isOpt && local.Equal(rep.Elem()) && isLiteral(init):
		// b := b_.ValueOr(2)
		v := l.slot(init, local)
		out = append(out, at(l, assignStmt(ident(name), token.DEFINE, methodCall(ident(goName), "ValueOr", v.x)), p))
	case isOpt && local.Equal(rep.Elem()):
		// b, ok := b_.Get(); if !ok { b = … }
		define := *ok == ""
		if define {
			*ok = l.scope.Fresh("ok")
		}
		get := &ast.AssignStmt{Lhs: []ast.Expr{ident(name), ident(*ok)}, Tok: token.DEFINE, Rhs: []ast.Expr{methodCall(ident(goName), "Get")}}
		body := l.deliver(init, sink{kind: sinkStore, rep: local, name: name})
		out = append(out, at(l, get, p), at(l, &ast.IfStmt{Cond: unary(token.NOT, ident(*ok)), Body: &ast.BlockStmt{List: body}}, p))
	default:
		// var b T; if b_ is undefined { b = … } else { b = b_ converted }
		test := l.isAbsent(param, typemap.Undefined, false, token.EQL, p)
		body := l.deliver(init, sink{kind: sinkStore, rep: local, name: name})
		present := l.convert(param, local, p)
		els := &ast.BlockStmt{List: []ast.Stmt{at(l, assignStmt(ident(name), token.ASSIGN, present.x), p)}}
		out = append(out,
			at(l, varDecl(name, l.goType(local, p), nil), p),
			at(l, &ast.IfStmt{Cond: test.x, Body: &ast.BlockStmt{List: body}, Else: els}, p))
	}
	if l.a.reads[sym] == 0 {
		out = append(out, at(l, blank(ident(name)), p))
	}
	return goName, out
}

// patternParam declares the parameter p, whose name is a destructuring
// pattern ({ a, b }: P, or with a default value, [x, y] = [0, 0]), with the
// representation rep in the Go signature, and returns the Go name of the
// parameter and the statements that apply its default value, if it has one,
// and destructure it.
func (l *lowerer) patternParam(p *tsast.Node, rep typemap.Rep) (string, []ast.Stmt) {
	name := l.scope.Fresh("arg")
	var out []ast.Stmt
	v := value{x: ident(name), rep: rep, pure: true}
	if init := p.Initializer(); init != nil {
		if !rep.IsReference() {
			l.internal(p, "a destructured parameter of representation %s", rep.Describe())
			return name, nil
		}
		// The same Go type: complete the parameter in place.
		body := l.deliver(init, sink{kind: sinkStore, rep: rep, name: name})
		test := binary(ident(name), token.EQL, ident("nil"))
		out = append(out, at(l, &ast.IfStmt{Cond: test, Body: &ast.BlockStmt{List: body}}, p))
		v.rep = rep.OrAbsent(typemap.Rep{})
	}
	pat := bindingPattern(p.Name())
	pre, src := l.subSource(pat, v, p)
	out = append(out, pre...)
	return name, append(out, l.destructure(pat, src)...)
}

// --- Calls ---

// callFunc lowers a call of a function value (a function's name, a variable,
// any expression) with the arguments args: the callee first, then the
// arguments, left to right (see operands). A parameter that gets no
// argument gets undefined (it is optional); the arguments for a rest
// parameter, spread elements included, become a new array.
func (l *lowerer) callFunc(n, callee *tsast.Node, args []*tsast.Node) value {
	if v, ok := l.staleCall(n, callee, args); ok {
		return v
	}
	return l.callFuncValue(n, callee, args, l.expr)
}

// callFuncValue is callFunc with the callee lowered by lowerCallee: a
// method of an object (o.m), or a class's constructor function.
func (l *lowerer) callFuncValue(n, callee *tsast.Node, args []*tsast.Node, lowerCallee func(*tsast.Node) value) value {
	var (
		fn     typemap.Rep
		params []typemap.Rep
		fixed  int // the parameters before the rest parameter
	)
	spread := make([]bool, len(args)+1)
	nodes := append([]*tsast.Node{callee}, args...)
	vals := l.operands(nodes, func(i int, e *tsast.Node) value {
		if i == 0 {
			v := lowerCallee(e)
			fn = v.rep
			params = v.rep.Params()
			fixed = len(params)
			if v.rep.HasRest() {
				fixed--
			}
			if v.rep.Kind() != typemap.KindFunc || len(args) > fixed && !v.rep.HasRest() {
				l.internal(e, "calling a value of representation %s with %d arguments", v.rep.Describe(), len(args))
				fn, params, fixed = typemap.Rep{}, make([]typemap.Rep, len(args)), len(args)
			}
			return v
		}
		j := i - 1
		switch {
		case fn.IsZero():
			return l.expr(e)
		case j < fixed && e.Kind == tsast.KindSpreadElement:
			l.internal(e, "a spread argument for a parameter that is not a rest parameter")
			return bad(params[j])
		case j < fixed:
			return l.slot(e, params[j])
		case e.Kind == tsast.KindSpreadElement:
			spread[i] = true
			return l.spreadElems(e, params[fixed].Elem())
		}
		return l.slot(e, params[fixed].Elem())
	})
	call := &ast.CallExpr{Fun: operand(vals[0].x, precPrimary)}
	for j, p := range params[:fixed] {
		if j < len(args) {
			call.Args = append(call.Args, vals[1+j].x)
			continue
		}
		// An optional parameter that gets no argument: undefined.
		call.Args = append(call.Args, l.convert(value{rep: typemap.Undefined, pure: true}, p, n).x)
	}
	if fn.HasRest() {
		elem := params[fixed].Elem()
		first := min(1+fixed, len(vals))
		elems, ellipsis := l.elements(vals[first:], spread[first:], l.goType(elem, n), nil)
		call.Args = append(call.Args, newArray(l.goType(elem, n), elems, ellipsis))
	}
	return value{x: call, rep: fn.Result()}
}

// spreadElems lowers the spread element e (...xs) to a Go []T, a copy of the
// elements of xs converted to the representation elem: xs.Spread(), or
// rt.SpreadMap(xs, func(v S) T { return … }), and for any other iterable
// rt.Collect of an iterator (see iterate.go).
func (l *lowerer) spreadElems(e *tsast.Node, elem typemap.Rep) value {
	it, ok := l.iterate(e.Expression())
	if !ok {
		return bad(elem)
	}
	return l.collected(it, elem, e)
}

// spreadValue is spreadElems for the lowered array src.
func (l *lowerer) spreadValue(src value, elem typemap.Rep, e *tsast.Node) value {
	if src.rep.Kind() != typemap.KindArray {
		l.internal(e, "spreading a value of representation %s", src.rep.Describe())
		return bad(elem)
	}
	src = refit(src, typemap.ArrayOf(elem))
	if src.rep.Elem().Fits(elem) {
		return value{x: methodCall(src.x, "Spread"), rep: elem}
	}
	return value{x: rtCall("SpreadMap", src.x, l.converter(src.rep.Elem(), elem, e)), rep: elem}
}

// elements returns the Go arguments that pass the elements vals (spread[i]
// says vals[i] is a spread, a []T) to a Go variadic function such as
// rt.NewArray or Array.Push, whose elements have the Go type elem: the
// values themselves, or with spreads one []T to pass with '...' (ellipsis):
// the spread itself, or rt.Concat of the spreads and slice literals of the
// other elements, in order. typed, if not nil, gives the Go expression of a
// value that is not a spread.
func (l *lowerer) elements(vals []value, spread []bool, elem ast.Expr, typed func(i int, v value) ast.Expr) ([]ast.Expr, bool) {
	x := func(i int) ast.Expr {
		if typed != nil && !spread[i] {
			return typed(i, vals[i])
		}
		return vals[i].x
	}
	hasSpread := false
	for _, s := range spread {
		hasSpread = hasSpread || s
	}
	if !hasSpread {
		out := make([]ast.Expr, len(vals))
		for i := range vals {
			out[i] = x(i)
		}
		return out, false
	}
	var parts, run []ast.Expr
	flush := func() {
		if len(run) > 0 {
			parts = append(parts, &ast.CompositeLit{Type: &ast.ArrayType{Elt: elem}, Elts: run})
			run = nil
		}
	}
	for i := range vals {
		if spread[i] {
			flush()
			parts = append(parts, x(i))
		} else {
			run = append(run, x(i))
		}
	}
	flush()
	if len(parts) == 1 {
		return parts, true
	}
	return []ast.Expr{rtCall("Concat", parts...)}, true
}

// newArray returns rt.NewArray[elem](elems...), with '...' after the last if
// ellipsis.
func newArray(elem ast.Expr, elems []ast.Expr, ellipsis bool) ast.Expr {
	call := rtGenericCall("NewArray", elem, elems...)
	if ellipsis {
		call.Ellipsis = 1
	}
	return call
}

// --- Adapters ---

// canAdapt reports whether a function of representation from can be wrapped
// in an adapter of representation to (see adapt): each parameter of from gets
// a parameter of to that converts to it, or undefined; a rest parameter of
// from gets the remaining parameters of to, and the elements of to's rest
// parameter, if it has one (to has a rest parameter only if from has one, at
// the same position or before); and the result of from converts to the result
// of to, or to has none.
func canAdapt(from, to typemap.Rep) bool {
	fp, tp := from.Params(), to.Params()
	if to.HasRest() && (!from.HasRest() || len(fp) > len(tp)) {
		return false
	}
	fixed := len(tp) // the parameters of to before its rest parameter
	if to.HasRest() {
		fixed--
		if !convertible(tp[fixed].Elem(), fp[len(fp)-1].Elem()) {
			return false
		}
	}
	for i, p := range fp {
		switch {
		case from.HasRest() && i == len(fp)-1:
			for _, q := range tp[min(i, fixed):fixed] {
				if !convertible(q, p.Elem()) {
					return false
				}
			}
		case i < len(tp):
			if !convertible(tp[i], p) {
				return false
			}
		default:
			if !convertible(typemap.Undefined, p) {
				return false
			}
		}
	}
	switch {
	case to.Result().Kind() == typemap.KindVoid:
		return true
	case from.Result().Kind() == typemap.KindVoid:
		return false
	}
	return convertible(from.Result(), to.Result())
}

// convertible reports whether convert turns a value of representation from
// into one of representation to: with a conversion, or with an adapter.
func convertible(from, to typemap.Rep) bool {
	if _, ok := typemap.Convert(from, to); ok {
		return true
	}
	return from.Kind() == typemap.KindFunc && to.Kind() == typemap.KindFunc && canAdapt(from, to)
}

// adapt wraps the function value v in a function literal of representation
// to, which calls v with its own arguments converted to v's parameters,
// undefined for the optional parameters of v that it has no argument for,
// and a new array for a rest parameter of v (of the remaining arguments,
// and the elements of its own rest parameter); it drops v's result if to has
// none, and converts it otherwise:
//
//	func(x float64) float64 { return inc(x, rt.None[float64]()) }
//
// A function that the literal can name directly (a const or a function
// declaration) is called by its name. Any other value is evaluated once,
// where it stands, and passed to a function that returns the adapter (and
// nil for nil, if it may be absent):
//
//	func(f func(float64, rt.Opt[float64]) float64) func(float64) float64 {
//		return func(x float64) float64 { return f(x, rt.None[float64]()) }
//	}(g)
func (l *lowerer) adapt(v value, to typemap.Rep, node *tsast.Node) value {
	from := v.rep
	if !canAdapt(from, to) {
		l.unsupported(node, "A function of Go type %s where one of type %s is expected is not supported yet: weasel-ts cannot adapt it: a parameter or the result does not convert (an array of one element type is not an array of another), or the expected type has a rest parameter where the function has none. Give the function the parameters and result type of the expected function type.", from.Describe(), to.Describe())
		return bad(to)
	}
	defer l.enter()()
	callee := v.x
	direct := false
	if id, ok := v.x.(*ast.Ident); ok && from.Absent().IsZero() {
		if e := skipParens(node); tsast.IsIdentifier(e) {
			s := l.c.SymbolAtLocation(e)
			direct = l.a.isConst(s) && l.names[s] == id.Name
			callee = id
		}
	}
	var f string
	if !direct {
		f = l.scope.Fresh("f")
		callee = ident(f)
	}

	tp, fp := to.Params(), from.Params()
	names := make([]string, len(tp))
	used := make([]bool, len(tp))
	for i := range tp {
		names[i] = l.scope.Fresh("p" + strconv.Itoa(i))
	}
	arg := func(i int, rep typemap.Rep) ast.Expr {
		used[i] = true
		return l.convert(value{x: ident(names[i]), rep: tp[i], pure: true}, rep, node).x
	}
	fixed := len(tp)
	if to.HasRest() {
		fixed--
	}
	call := &ast.CallExpr{Fun: callee}
	for i, p := range fp {
		switch {
		case from.HasRest() && i == len(fp)-1:
			var (
				vals   []value
				spread []bool
			)
			for j := i; j < fixed; j++ {
				vals, spread = append(vals, value{x: arg(j, p.Elem())}), append(spread, false)
			}
			if to.HasRest() {
				used[fixed] = true
				rest := l.spreadValue(value{x: ident(names[fixed]), rep: tp[fixed], pure: true}, p.Elem(), node)
				vals, spread = append(vals, rest), append(spread, true)
			}
			elem := l.goType(p.Elem(), node)
			elems, ellipsis := l.elements(vals, spread, elem, nil)
			call.Args = append(call.Args, newArray(elem, elems, ellipsis))
		case i < len(tp):
			call.Args = append(call.Args, arg(i, p))
		default:
			call.Args = append(call.Args, l.convert(value{rep: typemap.Undefined, pure: true}, p, node).x)
		}
	}
	var body ast.Stmt
	if to.Result().Kind() == typemap.KindVoid {
		body = &ast.ExprStmt{X: call}
	} else {
		res := l.convert(value{x: call, rep: from.Result()}, to.Result(), node)
		body = &ast.ReturnStmt{Results: []ast.Expr{res.x}}
	}
	lit := &ast.FuncLit{Type: l.goType(to, node).(*ast.FuncType), Body: &ast.BlockStmt{List: []ast.Stmt{body}}}
	for i, field := range lit.Type.Params.List {
		name := "_"
		if used[i] {
			name = names[i]
		}
		field.Names = []*ast.Ident{ident(name)}
	}
	if direct {
		return value{x: lit, rep: to, pure: true}
	}
	// func(f F) T { [if f == nil { return nil }]; return lit }(v)
	var stmts []ast.Stmt
	if !from.Absent().IsZero() {
		stmts = append(stmts, &ast.IfStmt{
			Cond: binary(ident(f), token.EQL, ident("nil")),
			Body: &ast.BlockStmt{List: []ast.Stmt{&ast.ReturnStmt{Results: []ast.Expr{ident("nil")}}}},
		})
	}
	stmts = append(stmts, &ast.ReturnStmt{Results: []ast.Expr{lit}})
	wrapper := &ast.FuncLit{
		Type: &ast.FuncType{
			Params:  &ast.FieldList{List: []*ast.Field{{Names: []*ast.Ident{ident(f)}, Type: l.goType(from, node)}}},
			Results: &ast.FieldList{List: []*ast.Field{{Type: l.goType(to, node)}}},
		},
		Body: &ast.BlockStmt{List: stmts},
	}
	return value{x: &ast.CallExpr{Fun: wrapper, Args: []ast.Expr{v.x}}, rep: to, pure: v.pure}
}
