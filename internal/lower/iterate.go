package lower

import (
	"go/ast"
	"go/token"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Iterables (WSL-T-0047): the operands of for…of, spread, Array.from,
// new Map, new Set and Object.fromEntries (objectfuncs.go), which consume their values at once (WSL-I-0006
// decision C). iterate lowers such an operand, an array, a map, a set, a
// string or a call of keys(), values(), entries() or Object.entries, to a Go
// iterator
// (rtsrc/rt/iterate.go), so that there is no iterator object, and an entry
// stays two values until something needs the tuple:
//
//	for (const [i, x] of xs.entries())   for i, x := range xs.Entries()
//	[...m.keys()]                        rt.NewArray[string](rt.Collect(m.Keys())...)
//	[...m]                               rt.NewArray[*T](rt.Collect(rt.Joined(m.Entries(), func(k K, v V) *T { … }))...)
//	Array.from(s, (x, i) => …)           rt.ArrayFrom(s.Values(), func(x T, i float64) U { … })
//	Array.from(m, ([k, v]) => …)         rt.ArrayFromPairs(m.Entries(), func(k K, v V, _ float64) U { … })
//	Array.from({ length: n }, (_, i) => …)  rt.ArrayFromLength(n, func(i float64) U { … })
//	new Map(m), new Map(xs.entries())    rt.MapFrom(m.Entries()), rt.MapFrom(xs.Entries())
//	for (… of Object.entries(d))         for k, v := range d.Pairs()
//	new Set("abc")                       rt.SetFrom(rt.StrValues("abc"))
//	new Set(s)                           rt.SetCopy(s)
//
// The iterators are live, and read nothing before the consumer does. A
// spread is a call that reads all its values (rt.Collect, Array.Spread), so
// it keeps its place among the operands around it (see operands).

// iterable is a lowered operand that yields values, or pairs.
type iterable struct {
	// seq is an iter.Seq of values of the representation elem, or, if
	// pairs, an iter.Seq2 of the elements key and elem of pairs, which
	// JavaScript yields as tuples of the representation entry.
	seq              ast.Expr
	pairs            bool
	key, elem, entry typemap.Rep
	// array is the array whose elements seq yields, and set the set whose
	// values it yields, if it is one.
	array, set *value
}

// iteratorCall returns the receiver and the method if n is a call of keys(),
// values() or entries() of an array, a map or a set.
func (l *lowerer) iteratorCall(n *tsast.Node) (*tsast.Node, string, bool) {
	n = skipParens(n)
	if n.Kind != tsast.KindCallExpression {
		return nil, "", false
	}
	callee := skipParens(n.Expression())
	if callee.Kind != tsast.KindPropertyAccessExpression {
		return nil, "", false
	}
	name := callee.Name().Text()
	if name != "keys" && name != "values" && name != "entries" {
		return nil, "", false
	}
	r, err := l.m.ValueOf(l.typeAt(callee.Expression()))
	if err != nil || r.Kind() != typemap.KindArray && !isCollection(r) {
		return nil, "", false
	}
	return callee.Expression(), name, true
}

// iterate lowers e, an operand that is consumed at once. It reports false,
// having reported an internal error, for a value that is not iterable, which
// the validator has rejected.
func (l *lowerer) iterate(e *tsast.Node) (iterable, bool) {
	member := ""
	src := e
	if recv, name, ok := l.iteratorCall(e); ok {
		src, member = recv, name
	}
	if name, ok := l.a.objectFunction(skipParens(e)); ok && name == "entries" {
		return l.dictPairs(skipParens(e))
	}
	v := l.expr(src)
	r := v.rep
	pairs := func(key, elem, entry typemap.Rep) (iterable, bool) {
		return iterable{seq: methodCall(v.x, "Entries"), pairs: true, key: key, elem: elem, entry: entry}, true
	}
	switch k := r.Kind(); {
	case k == typemap.KindArray && member == "keys":
		return iterable{seq: methodCall(v.x, "Keys"), elem: typemap.Float64}, true
	case k == typemap.KindArray && member == "entries":
		return pairs(typemap.Float64, r.Elem(), l.yielded(e))
	case k == typemap.KindArray:
		return iterable{seq: methodCall(v.x, "Values"), elem: r.Elem(), array: &v}, true
	case k == typemap.KindMap && member == "keys":
		return iterable{seq: methodCall(v.x, "Keys"), elem: r.Key()}, true
	case k == typemap.KindMap && member == "values":
		return iterable{seq: methodCall(v.x, "Values"), elem: r.Elem()}, true
	case k == typemap.KindMap:
		return pairs(r.Key(), r.Elem(), l.m.EntryOf(r))
	case k == typemap.KindSet && member == "entries":
		return pairs(r.Elem(), r.Elem(), l.yielded(e))
	case k == typemap.KindSet:
		return iterable{seq: methodCall(v.x, "Values"), elem: r.Elem(), set: &v}, true
	case k == typemap.KindString:
		return iterable{seq: rtCall("StrValues", v.x), elem: typemap.String}, true
	}
	l.internal(e, "iterating a value of representation %s", r.Describe())
	return iterable{}, false
}

// yielded returns the representation of the values that the operand e
// yields, from its type.
func (l *lowerer) yielded(e *tsast.Node) typemap.Rep {
	t := l.typeAt(skipParens(e))
	if _, _, ok := l.iteratorCall(e); ok {
		if args := l.c.TypeArguments(t); len(args) > 0 {
			return l.valueRepOf(args[0], e)
		}
	}
	switch r := l.valueRepOf(t, e); r.Kind() {
	case typemap.KindArray, typemap.KindSet:
		return r.Elem()
	case typemap.KindMap:
		return l.m.EntryOf(r)
	}
	return typemap.String
}

// single returns a Go iter.Seq of the values of it converted to the
// representation to, each pair as a new tuple. node is where a value that
// does not convert is reported.
func (l *lowerer) single(it iterable, to typemap.Rep, node *tsast.Node) ast.Expr {
	switch {
	case it.pairs:
		return rtCall("Joined", it.seq, l.pairFunc(it, []ast.Expr{l.goType(to, node)}, node, func(k, v value) []ast.Expr {
			return []ast.Expr{l.convert(l.joined(it, k, v, to, node), to, node).x}
		}))
	case it.elem.Fits(to):
		return it.seq
	}
	return rtCall("Mapped", it.seq, l.converter(it.elem, to, node))
}

// joined returns the pair k, v of it as a new tuple: of the representation
// to if that is a tuple of two elements, as nothing else refers to the new
// tuple yet, else of the representation JavaScript's entry has.
func (l *lowerer) joined(it iterable, k, v value, to typemap.Rep, node *tsast.Node) value {
	rep := it.entry
	if t := present(to).Present(); t.Tuple() != nil && len(t.Tuple().Fields()) == 2 {
		rep = t
	}
	f := rep.Tuple().Fields()
	return value{x: newTuple(rep, []ast.Expr{l.convert(k, f[0].Rep, node).x, l.convert(v, f[1].Rep, node).x}), rep: rep}
}

// paired returns a Go iter.Seq2 of the pairs that it yields, converted to
// the representations key and elem: of the elements of its values where they
// are tuples of two. It is the operand of new Map.
func (l *lowerer) paired(it iterable, key, elem typemap.Rep, node *tsast.Node) ast.Expr {
	return l.pairedWith(it, key, elem, node, func(k value) value { return l.convert(k, key, node) })
}

// pairedWith is paired with the conversion toKey of the keys, which it does
// not call for keys of the representation key.
func (l *lowerer) pairedWith(it iterable, key, elem typemap.Rep, node *tsast.Node, toKey func(value) value) ast.Expr {
	results := func() []ast.Expr { return []ast.Expr{l.goType(key, node), l.goType(elem, node)} }
	if it.pairs {
		if it.key.Fits(key) && it.elem.Fits(elem) {
			return it.seq
		}
		return rtCall("MappedPairs", it.seq, l.pairFunc(it, results(), node, func(k, v value) []ast.Expr {
			return []ast.Expr{toKey(k).x, l.convert(v, elem, node).x}
		}))
	}
	return rtCall("Parted", it.seq, l.tupleFunc(it.elem, results(), node, func(k, v value) []ast.Expr {
		return []ast.Expr{toKey(k).x, l.convert(v, elem, node).x}
	}))
}

// pairFunc returns a Go function of the two elements of a pair of it, whose
// results, of the Go types results, body makes of them.
func (l *lowerer) pairFunc(it iterable, results []ast.Expr, node *tsast.Node, body func(k, v value) []ast.Expr) *ast.FuncLit {
	defer l.enter()()
	k, v := l.scope.Fresh("k"), l.scope.Fresh("v")
	return funcOf([]*ast.Field{
		{Names: []*ast.Ident{ident(k)}, Type: l.goType(it.key, node)},
		{Names: []*ast.Ident{ident(v)}, Type: l.goType(it.elem, node)},
	}, results, body(value{x: ident(k), rep: it.key, pure: true}, value{x: ident(v), rep: it.elem, pure: true}))
}

// tupleFunc is pairFunc for a function of a tuple of two elements, of the
// representation rep.
func (l *lowerer) tupleFunc(rep typemap.Rep, results []ast.Expr, node *tsast.Node, body func(k, v value) []ast.Expr) *ast.FuncLit {
	defer l.enter()()
	e := l.scope.Fresh("e")
	t := rep.Tuple()
	if t == nil || len(t.Fields()) != 2 {
		l.internal(node, "an entry of representation %s", rep.Describe())
		return funcOf(nil, nil, nil)
	}
	field := func(i int) value {
		f := t.Fields()[i]
		return value{x: &ast.SelectorExpr{X: ident(e), Sel: ident(f.GoName)}, rep: f.Rep, pure: true}
	}
	return funcOf([]*ast.Field{{Names: []*ast.Ident{ident(e)}, Type: l.goType(rep, node)}}, results, body(field(0), field(1)))
}

// funcOf returns the Go function literal func(params) (results) { return
// values }.
func funcOf(params []*ast.Field, results, values []ast.Expr) *ast.FuncLit {
	res := &ast.FieldList{}
	for _, t := range results {
		res.List = append(res.List, &ast.Field{Type: t})
	}
	return &ast.FuncLit{
		Type: &ast.FuncType{Params: &ast.FieldList{List: params}, Results: res},
		Body: &ast.BlockStmt{List: []ast.Stmt{&ast.ReturnStmt{Results: values}}},
	}
}

// --- for…of and patterns over pairs ---

// pairPattern binds the array pattern p, which destructures the entries of a
// loop or the first parameter of a callback, to the two elements of a pair,
// of the representations reps, without building the tuple. It returns the
// Go variables that hold them ("" for one that is not used), which the
// caller declares, and the statements that bind the rest of the pattern.
func (l *lowerer) pairPattern(p *pattern, reps [2]typemap.Rep) ([2]string, []ast.Stmt) {
	var names [2]string
	read := func(i int) value {
		if names[i] == "" {
			names[i] = l.scope.Fresh([]string{"k", "v"}[i])
		}
		return value{x: ident(names[i]), rep: reps[i], pure: true}
	}
	var prefix []ast.Stmt
	elems := make([]value, 2)
	for i, e := range p.elems {
		if e.rest {
			for j := i; j < 2; j++ {
				elems[j] = read(j)
			}
			break
		}
		if i > 1 || e.hole {
			continue
		}
		if e.decl != nil && e.def == nil {
			// A plain name is the variable itself.
			sym := l.a.symbolOf(e.decl)
			if reps[i].Fits(l.declaredRep(sym, e.decl)) && !l.a.ahead[sym] && !l.a.crossClause[sym] {
				p.elems[i].hole = true
				if len(l.a.refs[sym]) == 0 {
					continue
				}
				name := l.declare(e.decl, false)
				names[i] = name
				if l.a.reads[sym] == 0 {
					prefix = append(prefix, at(l, blank(ident(name)), e.decl))
				}
				continue
			}
		}
		elems[i] = read(i)
	}
	return names, append(prefix, l.destructureFields(p, elems)...)
}

// forOfPairs lowers a for…of loop over the pairs of it, whose variable d is
// a name or a pattern: a pattern [k, v] takes the two elements without
// building the entry, and any other variable gets the entry as a tuple.
func (l *lowerer) forOfPairs(n, d *tsast.Node, it iterable) ast.Stmt {
	body := n.AsForInOrOfStatement().Statement
	var names [2]string
	var prefix []ast.Stmt
	loop := &ast.RangeStmt{X: it.seq}
	if tsast.IsBindingPattern(d.Name()) {
		p := bindingPattern(d.Name())
		if !p.array {
			l.internal(d, "destructuring an entry with an object pattern")
			return &ast.EmptyStmt{}
		}
		names, prefix = l.pairPattern(p, [2]typemap.Rep{it.key, it.elem})
	} else if sym := l.a.symbolOf(d); len(l.a.refs[sym]) > 0 {
		if declared := l.declaredRep(sym, d); !declared.Equal(it.entry) {
			l.internal(d, "the loop variable is %s, the entries %s", declared, it.entry)
		}
		name := l.declare(d, false)
		names = [2]string{l.scope.Fresh("k"), l.scope.Fresh("v")}
		entry := newTuple(it.entry, []ast.Expr{ident(names[0]), ident(names[1])})
		prefix = append(prefix, at(l, assignStmt(ident(name), token.DEFINE, entry), d))
		if l.a.reads[sym] == 0 {
			prefix = append(prefix, at(l, blank(ident(name)), d))
		}
	}
	if names[1] != "" {
		loop.Value = ident(names[1])
		if names[0] == "" {
			names[0] = "_"
		}
	}
	if names[0] != "" {
		loop.Key, loop.Tok = ident(names[0]), token.DEFINE
	}
	defer l.enter()()
	loop.Body = l.body(body, prefix)
	return at(l, loop, n)
}

// --- Array.from ---

// isArrayFrom reports whether callee is Array.from of the standard library.
func (a *analysis) isArrayFrom(callee *tsast.Node) bool {
	callee = skipParens(callee)
	if callee.Kind != tsast.KindPropertyAccessExpression || callee.Name().Text() != "from" {
		return false
	}
	recv := skipParens(callee.Expression())
	return tsast.IsIdentifier(recv) && recv.Text() == "Array" && a.decls[a.c.SymbolAtLocation(recv)] == nil
}

// isArrayFromCall reports whether n is a call of Array.from.
func (l *lowerer) isArrayFromCall(n *tsast.Node) bool {
	return n.Kind == tsast.KindCallExpression && l.a.isArrayFrom(n.Expression())
}

// arrayFrom lowers the call n of Array.from: of an iterable, which it reads
// as f is called for each value, or of { length: n } (lengthOf).
func (l *lowerer) arrayFrom(n *tsast.Node, args []*tsast.Node) value {
	rep := l.arrayFromRep(n)
	if rep.Kind() != typemap.KindArray || len(args) == 0 || len(args) > 2 {
		l.internal(n, "Array.from with %d arguments to %s", len(args), rep.Describe())
		return bad(typemap.ArrayOf(typemap.Float64))
	}
	elem := rep.Elem()
	if lit := skipParens(args[0]); lit.Kind == tsast.KindObjectLiteralExpression {
		return l.arrayFromLength(n, lit, args[1:], rep)
	}
	if len(args) == 1 {
		// The same as [...iterable].
		it, ok := l.iterate(args[0])
		if !ok {
			return bad(rep)
		}
		return value{x: newArray(l.goType(elem, n), []ast.Expr{l.collected(it, elem, args[0]).x}, true), rep: rep, fresh: 1}
	}
	var it iterable
	ok, fn := false, "ArrayFrom"
	vals := l.operands(args, func(i int, e *tsast.Node) value {
		if i == 0 {
			if it, ok = l.iterate(e); !ok {
				return bad(typemap.Float64)
			}
			return value{x: it.seq, rep: it.elem}
		}
		if !ok {
			return bad(typemap.Float64)
		}
		if !it.pairs {
			return l.fromCallback(e, typemap.FuncOf([]typemap.Rep{it.elem, typemap.Float64}, elem))
		}
		if v, ok := l.pairCallback(e, it, elem); ok {
			fn = "ArrayFromPairs"
			return v
		}
		return l.fromCallback(e, typemap.FuncOf([]typemap.Rep{it.entry, typemap.Float64}, elem))
	})
	if !ok {
		return bad(rep)
	}
	it.seq = vals[0].x
	if fn == "ArrayFrom" && it.pairs {
		it.seq = l.single(it, it.entry, args[0])
	}
	return value{x: rtCall(fn, it.seq, vals[1].x), rep: rep, fresh: 1}
}

// arrayFromRep returns the representation of the array that the call n of
// Array.from makes: that of its contextual type, if that is an array type
// that n's own type is assignable to, else of its own type. The two differ
// where tsc infers a narrower type than the one expected (never[][] from
// () => []); nothing else refers to the new array, so it can be of the
// expected type, each element converted.
func (l *lowerer) arrayFromRep(n *tsast.Node) typemap.Rep {
	if r, ok := l.expected[n]; ok {
		return r
	}
	own := l.typeAt(n)
	if ctx := l.c.ContextualType(n); !ctx.IsZero() && l.c.IsTypeAssignableTo(own, ctx) {
		if r, err := l.m.ValueOf(ctx); err == nil && present(r).Kind() == typemap.KindArray {
			return present(r).Present()
		}
	}
	return l.valueRepOf(own, n)
}

// arrayFromElem returns the element type that the context of an Array.from
// expects, if e is a result of the callback written in place for it: e's
// contextual type is the one tsc infers from e itself.
func (l *lowerer) arrayFromElem(e *tsast.Node) (tsc.Type, bool) {
	f := e.Parent
	for f != nil && f.Kind != tsast.KindArrowFunction {
		if tsast.IsFunctionLike(f) {
			return tsc.Type{}, false
		}
		f = f.Parent
	}
	if f == nil {
		return tsc.Type{}, false
	}
	if p := tsast.WalkUpParenthesizedExpressions(e.Parent); p != f && p.Kind != tsast.KindReturnStatement {
		return tsc.Type{}, false
	}
	call := tsast.WalkUpParenthesizedExpressions(f.Parent)
	if !l.isArrayFromCall(call) {
		return tsc.Type{}, false
	}
	ctx := l.c.ContextualType(call)
	if ctx.IsZero() || !l.c.IsArrayType(ctx) {
		return tsc.Type{}, false
	}
	return l.c.ElementTypeOfArrayType(ctx), true
}

// fromCallback lowers the callback e of Array.from to the representation
// want. An arrow function written in place whose parameters fit is lowered
// with want's result, to which its own results are converted where it
// returns them: the element type of the array, from the context, may be wider
// than the type tsc infers from the function (() => [] for a number[][]).
func (l *lowerer) fromCallback(e *tsast.Node, want typemap.Rep) value {
	if f := skipParens(e); f.Kind == tsast.KindArrowFunction && l.paramsFit(f, want) {
		defer l.expectResult(f, want.Result())()
		typ, body := l.functionAs(f, want)
		return value{x: &ast.FuncLit{Type: typ, Body: body}, rep: want}
	}
	return l.callback(e, want)
}

// expectResult is expectLiteral for the expression that is the body of the
// arrow function f, whose result is of the representation rep: its
// contextual type is the one tsc infers for the array's elements, which may
// be narrower ((x) => [x, 1] for a [number, number | null][]).
func (l *lowerer) expectResult(f *tsast.Node, rep typemap.Rep) func() {
	if body := f.Body(); body.Kind != tsast.KindBlock {
		return l.expectLiteral(body, rep)
	}
	return func() {}
}

// paramsFit reports whether the parameters of the arrow function f are
// plain ones, without a default value, of the representations of the first
// parameters of want.
func (l *lowerer) paramsFit(f *tsast.Node, want typemap.Rep) bool {
	params := f.Parameters()
	if len(params) > len(want.Params()) {
		return false
	}
	for i, p := range params {
		d := p.AsParameterDeclaration()
		if d.DotDotDotToken != nil || d.Initializer != nil || d.QuestionToken != nil {
			return false
		}
		if r, err := l.m.ValueOf(l.typeAt(p.Name())); err != nil || !want.Params()[i].Fits(r) {
			return false
		}
	}
	return true
}

// pairCallback lowers the callback e of Array.from over the pairs of it, if
// it is an arrow function written in place that destructures the entry
// (([k, v], i) => …), to a Go function of the two elements and the index,
// so that no tuple is built.
func (l *lowerer) pairCallback(e *tsast.Node, it iterable, result typemap.Rep) (value, bool) {
	f := skipParens(e)
	if f.Kind != tsast.KindArrowFunction || len(f.Parameters()) == 0 {
		return value{}, false
	}
	p := f.Parameters()[0]
	if !tsast.IsBindingPattern(p.Name()) || !l.paramsFit(f, typemap.FuncOf([]typemap.Rep{it.entry, typemap.Float64}, result)) {
		return value{}, false
	}
	pat := bindingPattern(p.Name())
	if !pat.array {
		return value{}, false
	}
	sig := typemap.FuncOf([]typemap.Rep{it.key, it.elem, typemap.Float64}, result)
	defer l.expectResult(f, result)()
	typ, body := l.functionWith(f, sig, func() (*ast.FieldList, []ast.Stmt) {
		// The index first: a default in the pattern cannot refer to it
		// before its declaration.
		index := "_"
		if len(f.Parameters()) > 1 {
			index = l.declare(f.Parameters()[1], false)
		}
		names, prologue := l.pairPattern(pat, [2]typemap.Rep{it.key, it.elem})
		fields := &ast.FieldList{}
		for i, name := range []string{names[0], names[1], index} {
			if name == "" {
				name = "_"
			}
			fields.List = append(fields.List, &ast.Field{Names: []*ast.Ident{ident(name)}, Type: l.goType(sig.Params()[i], p)})
		}
		return fields, prologue
	})
	return value{x: &ast.FuncLit{Type: typ, Body: body}, rep: sig}, true
}

// arrayFromLength lowers Array.from({ length: n }, f), with the object
// literal lit, to rt.ArrayFromLength(n, f'), where f' takes the index alone:
// f's first parameter, which gets undefined, is not used (the validator
// checks it).
func (l *lowerer) arrayFromLength(n, lit *tsast.Node, args []*tsast.Node, rep typemap.Rep) value {
	props := lit.AsObjectLiteralExpression().Properties.Nodes
	if len(props) != 1 || len(args) != 1 {
		l.internal(n, "Array.from of an object literal with %d properties and %d more arguments", len(props), len(args))
		return bad(rep)
	}
	length := props[0].Name()
	if props[0].Kind == tsast.KindPropertyAssignment {
		length = props[0].Initializer()
	}
	want := typemap.FuncOf([]typemap.Rep{typemap.Float64}, rep.Elem())
	vals := l.operands([]*tsast.Node{length, args[0]}, func(i int, e *tsast.Node) value {
		if i == 0 {
			if props[0].Kind == tsast.KindShorthandPropertyAssignment {
				return l.convert(l.referenceTo(l.c.ShorthandAssignmentValueSymbol(props[0]), e), typemap.Float64, e)
			}
			return l.slot(e, typemap.Float64)
		}
		f := skipParens(e)
		if f.Kind != tsast.KindArrowFunction {
			return l.callback(e, want) // a function without parameters
		}
		defer l.expectResult(f, want.Result())()
		typ, body := l.functionWith(f, want, func() (*ast.FieldList, []ast.Stmt) {
			index := "_"
			if len(f.Parameters()) > 1 {
				index = l.declare(f.Parameters()[1], false)
			}
			return &ast.FieldList{List: []*ast.Field{{Names: []*ast.Ident{ident(index)}, Type: ident("float64")}}}, nil
		})
		return value{x: &ast.FuncLit{Type: typ, Body: body}, rep: want}
	})
	return value{x: rtCall("ArrayFromLength", vals[0].x, vals[1].x), rep: rep, fresh: 1}
}

// collected returns the values of it as a new Go slice of the representation
// elem, read when it is evaluated: the lowering of a spread element.
func (l *lowerer) collected(it iterable, elem typemap.Rep, node *tsast.Node) value {
	if it.array != nil {
		return l.spreadValue(*it.array, elem, node)
	}
	return value{x: rtCall("Collect", l.single(it, elem, node)), rep: elem}
}
