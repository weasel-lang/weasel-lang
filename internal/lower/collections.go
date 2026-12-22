package lower

import (
	"go/ast"
	"go/token"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Maps and sets (WSL-T-0046) lower to rt.Map and rt.Set (rtsrc/rt/map.go,
// set.go):
//
//	new Map<string, number>()      rt.NewMap[string, float64]()
//	new Map([["a", 1], [k, v]])    rt.MapOf[string, float64](rt.Entry[string, float64]{Key: "a", Value: 1}, …)
//	new Map(pairs)                 rt.MapOf[string, float64](rt.SpreadMap(pairs, func(e *T) rt.Entry[string, float64] { … })...)
//	new Set([1, 2]), new Set(xs)   rt.NewSet[float64](1, 2), rt.NewSet[float64](xs.Spread()...)
//	m.get(k)                       m.Get(k)      (an rt.Opt[V], converted as an index read)
//	m.set(k, v).set(…)             m.Set(k, v).Set(…)
//	m.size                         m.Size()
//	m.forEach((v, k) => …)         m.ForEach(func(v V, k K, _ *rt.Map[K, V]) { … })
//	for (const [k, v] of m)        for k, v := range m.Entries()
//	for (const e of m)             for k, v := range m.Entries() { e := &T{V0: k, V1: v}; … }
//	for (const x of s)             for x := range s.Values()
//	a.union(b)                     a.Union(b)
//
// The keys and the values convert as any value that flows into a slot does.

// isCollection reports whether r is a Map or a Set.
func isCollection(r typemap.Rep) bool {
	return r.Kind() == typemap.KindMap || r.Kind() == typemap.KindSet
}

// collectionName returns "Map" or "Set" if n is new Map(…) or new Set(…)
// of the standard library.
func (l *lowerer) collectionName(n *tsast.Node) (string, bool) {
	callee := skipParens(n.Expression())
	if !tsast.IsIdentifier(callee) {
		return "", false
	}
	return typemap.CollectionName(l.c.SymbolAtLocation(callee))
}

// newCollection lowers n, new Map(…) or new Set(…). Its representation is
// that of the slot in a new map or set that it goes into (see
// collectionElem), else that of its contextual type if that is a map or a
// set, else that of its own type. The two differ in new Map() without type arguments, which is a
// Map<any, any>, and where tsc infers a narrower type from the argument than
// the one expected, as in 'const s: Set<string | number> = new Set(["a"])':
// nothing else refers to the new object, so it can be of the expected type.
func (l *lowerer) newCollection(n *tsast.Node) value {
	rep, ok := l.expected[n]
	if !ok {
		rep = l.collectionRep(n)
	}
	if !isCollection(rep) {
		l.internal(n, "a new Map or Set of representation %s", rep.Describe())
		return bad(typemap.SetOf(typemap.Float64, ""))
	}
	args := n.Arguments()
	if len(args) == 1 {
		if v := skipParens(args[0]); v.Kind == tsast.KindNullKeyword || tsast.IsIdentifier(v) && l.expr(v).x == nil {
			args = nil // new Map(null), new Set(undefined)
		}
	}
	if len(args) > 1 {
		l.internal(n, "a new Map or Set with %d arguments", len(args))
		return bad(rep)
	}
	if rep.Kind() == typemap.KindSet {
		return l.newSet(n, args, rep)
	}
	return l.newMap(n, args, rep)
}

// collectionRep returns the representation of the contextual type of n,
// new Map(…) or new Set(…), if it is a map or a set that n's own type is
// assignable to (a destructuring pattern is a context too, see
// tupleContextFits), else that of n's own type.
func (l *lowerer) collectionRep(n *tsast.Node) typemap.Rep {
	own := l.typeAt(n)
	if ctx := l.c.ContextualType(n); !ctx.IsZero() {
		if r, err := l.m.Of(ctx); err == nil && isCollection(present(r)) && l.c.IsTypeAssignableTo(own, ctx) {
			return present(r).Present()
		}
	}
	return l.repOf(own, n)
}

// collectionElem lowers e, a key or a value of a new map or set, converted
// to its representation slot. An array literal, or a new map or set, is
// built in that representation, if it can be: its contextual type is what
// tsc infers from it, which may be narrower than slot (see newCollection).
func (l *lowerer) collectionElem(e *tsast.Node, slot typemap.Rep) value {
	defer l.expectLiteral(e, slot)()
	if x, want := skipParens(e), present(slot).Present(); x.Kind == tsast.KindNewExpression {
		if name, ok := l.collectionName(x); ok && (name == "Map" && want.Kind() == typemap.KindMap || name == "Set" && want.Kind() == typemap.KindSet) {
			if l.expected == nil {
				l.expected = map[*tsast.Node]typemap.Rep{}
			}
			l.expected[x] = want
			defer delete(l.expected, x)
		}
	}
	return l.convert(l.expr(e), slot, e)
}

func (l *lowerer) newSet(n *tsast.Node, args []*tsast.Node, rep typemap.Rep) value {
	elem := rep.Elem()
	typ := l.goType(elem, n)
	if len(args) == 0 {
		return value{x: rtGenericCall("NewSet", typ), rep: rep}
	}
	var vals []value
	var spread []bool
	if lit := skipParens(args[0]); lit.Kind == tsast.KindArrayLiteralExpression {
		vals, spread = l.literalElems(lit, elem, l.collectionElem)
	} else {
		vals, spread = []value{l.spreadValue(l.expr(args[0]), elem, args[0])}, []bool{true}
	}
	elems, ellipsis := l.elements(vals, spread, l.goType(elem, n), nil)
	call := rtGenericCall("NewSet", typ, elems...)
	if ellipsis {
		call.Ellipsis = 1
	}
	return value{x: call, rep: rep}
}

func (l *lowerer) newMap(n *tsast.Node, args []*tsast.Node, rep typemap.Rep) value {
	types := func() []ast.Expr { return []ast.Expr{l.goType(rep.Key(), n), l.goType(rep.Elem(), n)} }
	generic := func(name string) ast.Expr { return &ast.IndexListExpr{X: rtSel(name), Indices: types()} }
	entry := func(k, v ast.Expr) ast.Expr {
		return &ast.CompositeLit{Type: generic("Entry"), Elts: []ast.Expr{
			&ast.KeyValueExpr{Key: ident("Key"), Value: k},
			&ast.KeyValueExpr{Key: ident("Value"), Value: v},
		}}
	}
	if len(args) == 0 {
		return value{x: &ast.CallExpr{Fun: generic("NewMap")}, rep: rep}
	}
	arg := args[0]
	if nodes, ok := pairNodes(arg); ok {
		// [[k, v], …]: no tuples.
		vals := l.operands(nodes, func(i int, e *tsast.Node) value {
			slot := rep.Key()
			if i%2 == 1 {
				slot = rep.Elem()
			}
			return l.collectionElem(e, slot)
		})
		call := &ast.CallExpr{Fun: generic("MapOf")}
		for i := 0; i < len(vals); i += 2 {
			call.Args = append(call.Args, entry(vals[i].x, vals[i+1].x))
		}
		return value{x: call, rep: rep}
	}
	var src value
	if lit := skipParens(arg); lit.Kind == tsast.KindArrayLiteralExpression {
		elem := l.m.EntryOf(rep)
		vals, spread := l.literalElems(lit, elem, l.collectionElem)
		elems, ellipsis := l.elements(vals, spread, l.goType(elem, lit), nil)
		src = value{x: newArray(l.goType(elem, lit), elems, ellipsis), rep: typemap.ArrayOf(elem)}
	} else {
		src = l.expr(arg)
	}
	t := src.rep.Elem().Tuple()
	if src.rep.Kind() != typemap.KindArray || t == nil || len(t.Fields()) != 2 {
		l.internal(arg, "a new Map of a value of representation %s", src.rep.Describe())
		return bad(rep)
	}
	defer l.enter()()
	e := l.scope.Fresh("e")
	field := func(i int, to typemap.Rep) ast.Expr {
		f := t.Fields()[i]
		return l.convert(value{x: &ast.SelectorExpr{X: ident(e), Sel: ident(f.GoName)}, rep: f.Rep, pure: true}, to, arg).x
	}
	f := &ast.FuncLit{
		Type: &ast.FuncType{
			Params:  &ast.FieldList{List: []*ast.Field{{Names: []*ast.Ident{ident(e)}, Type: l.goType(src.rep.Elem(), arg)}}},
			Results: &ast.FieldList{List: []*ast.Field{{Type: generic("Entry")}}},
		},
		Body: &ast.BlockStmt{List: []ast.Stmt{&ast.ReturnStmt{Results: []ast.Expr{entry(field(0, rep.Key()), field(1, rep.Elem()))}}}},
	}
	return value{x: &ast.CallExpr{Fun: generic("MapOf"), Args: []ast.Expr{rtCall("SpreadMap", src.x, f)}, Ellipsis: 1}, rep: rep}
}

// pairNodes returns k1, v1, k2, v2, … if arg is an array literal of only
// array literals of two elements, [[k1, v1], [k2, v2], …].
func pairNodes(arg *tsast.Node) ([]*tsast.Node, bool) {
	lit := skipParens(arg)
	if lit.Kind != tsast.KindArrayLiteralExpression {
		return nil, false
	}
	var out []*tsast.Node
	for _, e := range lit.Elements() {
		p := skipParens(e)
		if p.Kind != tsast.KindArrayLiteralExpression || len(p.Elements()) != 2 || hasSpread(p) {
			return nil, false
		}
		out = append(out, p.Elements()...)
	}
	return out, true
}

// literalElems lowers the elements of the array literal lit, converted to
// the representation elem by lower, for elements.
func (l *lowerer) literalElems(lit *tsast.Node, elem typemap.Rep, lower func(*tsast.Node, typemap.Rep) value) ([]value, []bool) {
	elems := lit.Elements()
	spread := make([]bool, len(elems))
	vals := l.operands(elems, func(i int, e *tsast.Node) value {
		if e.Kind == tsast.KindSpreadElement {
			spread[i] = true
			return l.spreadElems(e, elem)
		}
		return lower(e, elem)
	})
	return vals, spread
}

// collectionMethods are the Go names of the methods of maps and sets.
var collectionMethods = map[string]string{
	"get": "Get", "set": "Set", "has": "Has", "delete": "Delete", "clear": "Clear", "add": "Add", "forEach": "ForEach",
	"union": "Union", "intersection": "Intersection", "difference": "Difference", "symmetricDifference": "SymmetricDifference",
	"isSubsetOf": "IsSubsetOf", "isSupersetOf": "IsSupersetOf", "isDisjointFrom": "IsDisjointFrom",
}

// collectionCall lowers the call n if it calls a method of a map or a set:
// the receiver first, then the arguments left to right (see operands). It
// reports false for any other call.
func (l *lowerer) collectionCall(n, recv *tsast.Node, member string, args []*tsast.Node) (value, bool) {
	r, err := l.m.ValueOf(l.typeAt(recv))
	if err != nil || !isCollection(r) {
		return value{}, false
	}
	name := collectionMethods[member]
	if name == "" {
		l.internal(n, "unexpected method '%s' of a Map or Set", member)
		return bad(r), true
	}
	key := r.Elem()
	if r.Kind() == typemap.KindMap {
		key = r.Key()
	}
	vals := l.operands(append([]*tsast.Node{recv}, args...), func(i int, e *tsast.Node) value {
		switch {
		case i == 0:
			return l.expr(e)
		case member == "forEach":
			return l.callback(e, typemap.FuncOf([]typemap.Rep{r.Elem(), key, r.Present()}, typemap.Void))
		case i == 2: // m.set(k, v)
			return l.convert(l.expr(e), r.Elem(), e)
		case r.Kind() == typemap.KindSet && len(name) > 3 && member != "delete":
			// The methods that take a set, of the same Go type.
			return l.expr(e)
		}
		return l.convert(l.expr(e), key, e)
	})
	xs := make([]ast.Expr, len(args))
	for i := range args {
		xs[i] = vals[1+i].x
	}
	call := methodCall(vals[0].x, name, xs...)
	rep := typemap.Bool
	switch member {
	case "get":
		return l.narrowElement(n, call, r.Elem()), true
	case "set", "add":
		rep = r.Present()
	case "clear", "forEach":
		rep = typemap.Void
	case "union", "intersection", "difference", "symmetricDifference":
		rep = l.valueRepOf(l.typeAt(n), n)
	}
	return value{x: call, rep: rep}, true
}

// collectionSize lowers m.size, on a map or a set.
func (l *lowerer) collectionSize(n *tsast.Node) (value, bool) {
	r, err := l.m.ValueOf(l.typeAt(n.Expression()))
	if err != nil || !isCollection(r) || n.Name().Text() != "size" {
		return value{}, false
	}
	return value{x: methodCall(l.expr(n.Expression()).x, "Size"), rep: typemap.Float64}, true
}

// forOfMap lowers a for…of loop over the map m, whose variable d is a name
// or a pattern: a pattern [k, v] takes the key and the value without
// building the entry, and any other variable gets the entry as a tuple.
func (l *lowerer) forOfMap(n, d *tsast.Node, m value) ast.Stmt {
	body := n.AsForInOrOfStatement().Statement
	reps := m.rep.Elems() // of the key and the value
	var names [2]string   // the loop's variables for them, "" if not used
	read := func(i int) value {
		if names[i] == "" {
			names[i] = l.scope.Fresh([]string{"k", "v"}[i])
		}
		return value{x: ident(names[i]), rep: reps[i], pure: true}
	}
	var prefix []ast.Stmt
	loop := &ast.RangeStmt{X: methodCall(m.x, "Entries")}
	if tsast.IsBindingPattern(d.Name()) {
		p := bindingPattern(d.Name())
		if !p.array {
			l.internal(d, "destructuring an entry of a map with an object pattern")
			return &ast.EmptyStmt{}
		}
		// A plain name is the loop's own variable.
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
				sym := l.a.symbolOf(e.decl)
				if l.declaredRep(sym, e.decl).Equal(reps[i]) && !l.a.ahead[sym] && !l.a.crossClause[sym] {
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
		defer l.enter()()
		prefix = append(prefix, l.destructureFields(p, elems)...)
	} else if sym := l.a.symbolOf(d); len(l.a.refs[sym]) > 0 {
		rep := l.m.EntryOf(m.rep)
		if declared := l.declaredRep(sym, d); !declared.Equal(rep) {
			l.internal(d, "the loop variable is %s, the entries %s", declared, rep)
		}
		name := l.declare(d, false)
		entry := newTuple(rep, []ast.Expr{read(0).x, read(1).x})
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
	loop.Body = l.body(body, prefix)
	return at(l, loop, n)
}

// involvesCollection reports whether r is a Map or a Set, or an array, an
// optional value or a function type that contains one.
func involvesCollection(r typemap.Rep) bool {
	switch r.Kind() {
	case typemap.KindMap, typemap.KindSet:
		return true
	case typemap.KindArray, typemap.KindOpt, typemap.KindNullish:
		return involvesCollection(r.Elem())
	case typemap.KindFunc:
		for _, p := range r.Params() {
			if involvesCollection(p) {
				return true
			}
		}
		return involvesCollection(r.Result())
	}
	return false
}

// collectionRule5 reports the value node, of type src and representation
// from, flowing into a slot of type dst and representation to, one of which
// is or contains a Map or a Set, where the two differ (see rule5).
func (l *lowerer) collectionRule5(node *tsast.Node, src, dst string, from, to typemap.Rep) {
	if !involvesCollection(from) || !involvesCollection(to) {
		l.unsupported(node, "A value of type '%s' where type '%s' is expected is not supported: weasel-ts represents a Map or a Set by a Go value of its own, which is no other kind of object (WSL-A-0003 rule 5).", src, dst)
		return
	}
	l.unsupported(node, "A value of type '%s' where type '%s' is expected is not supported: the two have different types of keys or values, literal types and 'undefined' and 'null' included, and a Map or a Set seen through a wider type could be given an entry that the narrower one leaves out, so weasel-ts keeps them apart (WSL-A-0003 rule 5). Give it the type it is used with from the start, as in 'new Map<string, number>()', or build a new one of the expected type.", src, dst)
}
