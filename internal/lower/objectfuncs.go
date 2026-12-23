package lower

import (
	"go/ast"
	"go/token"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// The functions of Object (WSL-T-0049, WSL-I-0006 decision F):
//
//	Object.keys(d)                          rt.NewArray[string](d.Keys()...)
//	Object.values(d)                        rt.NewArray[float64](d.Values()...)
//	Object.entries(d)                       rt.NewArray[*T](rt.Collect(rt.Joined(d.Pairs(), func(k string, v float64) *T { … }))...)
//	for (const [k, v] of Object.entries(d)) for k, v := range d.Pairs()
//	Object.keys(o)                          rt.ObjectKeys(o)
//	Object.fromEntries([["a", 1], [k, v]])  rt.DictOf[float64](rt.Entry[string, float64]{Key: "a", Value: 1}, …)
//	Object.fromEntries(m)                   rt.DictFrom(m.Entries())
//	Object.fromEntries(pairs)               rt.DictFrom(rt.Parted(pairs.Values(), func(e *T) (string, float64) { … }))
//
// The first three make a new array of what the dictionary holds when they
// are called. Where the entries are consumed at once, as the operands of
// iterate.go are, no array and no tuple is built (d.Pairs reads the
// dictionary when it is called too).
//
// Object.keys of a data shape reads the object's own property order, so the
// shape gets the table that printing uses and takes part in the analysis of
// property orders (print.go), printed or not, and a method JSHas that says
// which optional properties an object has. Unlike printing, it does not
// involve the shapes of the properties' values.

// objectFunction returns the name of the function if n is a call of keys,
// values, entries or fromEntries of the standard library's Object.
func (a *analysis) objectFunction(n *tsast.Node) (string, bool) {
	if n.Kind != tsast.KindCallExpression || len(n.Arguments()) != 1 {
		return "", false
	}
	callee := skipParens(n.Expression())
	if callee.Kind != tsast.KindPropertyAccessExpression {
		return "", false
	}
	switch callee.Name().Text() {
	case "keys", "values", "entries", "fromEntries":
	default:
		return "", false
	}
	recv := skipParens(callee.Expression())
	return callee.Name().Text(), tsast.IsIdentifier(recv) && recv.Text() == "Object" && a.decls[a.c.SymbolAtLocation(recv)] == nil
}

// objectCall lowers the call n of Object.name.
func (l *lowerer) objectCall(n *tsast.Node, name string) value {
	if name == "fromEntries" {
		return l.fromEntries(n)
	}
	rep := l.arrayFromRep(n) // a new array, as Array.from makes
	if rep.Kind() != typemap.KindArray {
		l.internal(n, "the result of Object.%s of representation %s", name, rep.Describe())
		return bad(typemap.ArrayOf(typemap.String))
	}
	elem := rep.Elem()
	if name == "entries" {
		it, ok := l.dictPairs(n)
		if !ok {
			return bad(rep)
		}
		return value{x: newArray(l.goType(elem, n), []ast.Expr{l.collected(it, elem, n).x}, true), rep: rep, fresh: 1}
	}
	arg := n.Arguments()[0]
	v := l.expr(arg)
	own, x := typemap.String, ast.Expr(nil)
	switch k := v.rep.Kind(); {
	case k == typemap.KindDict && name == "keys":
		x = newArray(ident("string"), []ast.Expr{methodCall(v.x, "Keys")}, true)
	case k == typemap.KindDict:
		own = v.rep.Elem()
		x = newArray(l.goType(own, arg), []ast.Expr{methodCall(v.x, "Values")}, true)
	case k == typemap.KindStruct && name == "keys" && l.objs.keyed[v.rep.Shape()]:
		x = rtCall("ObjectKeys", v.x)
	case k == typemap.KindUnion && name == "keys":
		for _, m := range v.rep.Union().Members() {
			if m.Shape() == nil || !l.objs.keyed[m.Shape()] {
				l.internal(arg, "Object.keys of a union with %s, which the analysis of objects did not find", m)
				return bad(rep)
			}
		}
		x = rtCall("ObjectKeys", &ast.TypeAssertExpr{X: operand(v.x, precPrimary), Type: rtSel("KeyedObject")})
	default:
		l.internal(arg, "Object.%s of a value of representation %s", name, v.rep.Describe())
		return bad(rep)
	}
	if !own.Fits(elem) {
		x = newArray(l.goType(elem, n), []ast.Expr{l.spreadValue(value{x: x, rep: typemap.ArrayOf(own)}, elem, n).x}, true)
	}
	return value{x: x, rep: rep, fresh: 1}
}

// dictPairs lowers the call n of Object.entries to the pairs that the
// dictionary holds when it is called. Their values have the representation
// that n's type says, which explicit type arguments may make wider than the
// dictionary's.
func (l *lowerer) dictPairs(n *tsast.Node) (iterable, bool) {
	arg := n.Arguments()[0]
	d := l.expr(arg)
	entry := l.yielded(n)
	if d.rep.Kind() != typemap.KindDict || entry.Tuple() == nil || len(entry.Tuple().Fields()) != 2 {
		l.internal(arg, "Object.entries of a value of representation %s", d.rep.Describe())
		return iterable{}, false
	}
	it := iterable{seq: methodCall(d.x, "Pairs"), pairs: true, key: typemap.String, elem: d.rep.Elem(), entry: entry}
	if f := entry.Tuple().Fields(); !it.elem.Fits(f[1].Rep) {
		it.seq = l.paired(it, f[0].Rep, f[1].Rep, n)
		it.key, it.elem = f[0].Rep, f[1].Rep
	}
	return it, true
}

// fromEntries lowers the call n of Object.fromEntries. Its result is a new
// dictionary, so it is built in the type that its context expects, as new
// maps and sets are (see newCollection).
func (l *lowerer) fromEntries(n *tsast.Node) value {
	rep := l.fromEntriesRep(n)
	if rep.Kind() != typemap.KindDict {
		l.internal(n, "the result of Object.fromEntries of representation %s", rep.Describe())
		return bad(typemap.DictOf(typemap.Float64))
	}
	arg := n.Arguments()[0]
	elem := rep.Elem()
	if nodes, ok := pairNodes(arg); ok {
		// [[k, v], …]: no tuples. The values are converted once operands
		// has kept those that a later one may change.
		vals := l.operands(nodes, func(i int, e *tsast.Node) value {
			if i%2 == 0 {
				if l.staleRef(e) != nil {
					return l.stringFrom(l.open(e), e)
				}
				return l.expr(e)
			}
			return l.collectionValue(e, elem)
		})
		call := rtGenericCall("DictOf", l.goType(elem, n))
		for i := 0; i < len(vals); i += 2 {
			call.Args = append(call.Args, &ast.CompositeLit{
				Type: &ast.IndexListExpr{X: rtSel("Entry"), Indices: []ast.Expr{ident("string"), l.goType(elem, n)}},
				Elts: []ast.Expr{
					&ast.KeyValueExpr{Key: ident("Key"), Value: l.propertyKey(vals[i], nodes[i]).x},
					&ast.KeyValueExpr{Key: ident("Value"), Value: l.convert(vals[i+1], elem, nodes[i+1]).x},
				},
			})
		}
		return value{x: call, rep: rep}
	}
	it, ok := l.iterate(arg)
	if !ok {
		return bad(rep)
	}
	seq := l.pairedWith(it, typemap.String, elem, arg, func(k value) value { return l.propertyKey(k, arg) })
	return value{x: rtCall("DictFrom", seq), rep: rep}
}

// fromEntriesRep returns the representation of the dictionary that the call
// n of Object.fromEntries makes (see collectionRep).
func (l *lowerer) fromEntriesRep(n *tsast.Node) typemap.Rep {
	if r, ok := l.expected[n]; ok {
		return r
	}
	own := l.typeAt(n)
	if ctx := l.c.ContextualType(n); !ctx.IsZero() && l.c.IsTypeAssignableTo(own, ctx) {
		if r, err := l.m.Of(ctx); err == nil && present(r).Kind() == typemap.KindDict {
			return present(r).Present()
		}
	}
	return l.valueRepOf(own, n)
}

// propertyKey converts k, a string, a number or a mixed union of the two, to
// the string that JavaScript makes of a property key.
func (l *lowerer) propertyKey(k value, node *tsast.Node) value {
	switch {
	case k.rep.Kind() == typemap.KindFloat64:
		return value{x: rtCall("NumberToString", k.x), rep: typemap.String}
	case isMixed(k.rep):
		return value{x: rtCall("AnyToString", k.x), rep: typemap.String}
	}
	return l.convert(k, typemap.String, node)
}

// collectKeyed adds the shapes whose keys Object.keys lists, given the
// representation r of its argument, to keyed.
func (f *objectFacts) collectKeyed(r typemap.Rep) {
	switch r.Kind() {
	case typemap.KindStruct:
		f.keyed[r.Shape()] = true
	case typemap.KindUnion:
		for _, m := range r.Union().Members() {
			f.collectKeyed(m)
		}
	}
}

// hasField returns the Go expression that reports whether the object o has
// the property of the field f, and whether that is a constant: true, unless
// the property is optional.
func hasField(o ast.Expr, f typemap.Field) (x ast.Expr, constant bool) {
	if !f.Optional {
		return ident("true"), true
	}
	x = &ast.SelectorExpr{X: operand(o, precPrimary), Sel: ident(f.GoName)}
	switch f.Rep.Kind() {
	case typemap.KindOpt:
		return methodCall(x, "IsSome"), false
	case typemap.KindNullish:
		return unary(token.NOT, methodCall(x, "IsUndefined")), false
	}
	return binary(x, token.NEQ, ident("nil")), false
}

// hasDecl returns the method of a keyed shape that says which of its
// properties an object has (see rt.KeyedObject):
//
//	func (o *S) JSHas(i int) bool {
//		switch i {
//		case 1:
//			return o.p.IsSome()
//		}
//		return true
//	}
func hasDecl(s *typemap.Shape) *ast.FuncDecl {
	ret := func(x ast.Expr) ast.Stmt { return &ast.ReturnStmt{Results: []ast.Expr{x}} }
	var cases, body []ast.Stmt
	for _, f := range s.Fields() {
		if x, constant := hasField(ident("o"), f); !constant {
			cases = append(cases, &ast.CaseClause{List: []ast.Expr{intLit(int64(f.Index))}, Body: []ast.Stmt{ret(x)}})
		}
	}
	if len(cases) > 0 {
		body = append(body, &ast.SwitchStmt{Tag: ident("i"), Body: &ast.BlockStmt{List: cases}})
	}
	return &ast.FuncDecl{
		Recv: &ast.FieldList{List: []*ast.Field{{Names: []*ast.Ident{ident("o")}, Type: &ast.StarExpr{X: ident(s.GoName())}}}},
		Name: ident(typemap.HasMethod),
		Type: &ast.FuncType{
			Params:  &ast.FieldList{List: []*ast.Field{{Names: []*ast.Ident{ident("i")}, Type: ident("int")}}},
			Results: &ast.FieldList{List: []*ast.Field{{Type: ident("bool")}}},
		},
		Body: &ast.BlockStmt{List: append(body, ret(ident("true")))},
	}
}
