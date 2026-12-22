package lower

import (
	"go/ast"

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
//	a.union(b)                     a.Union(b)
//
// Loops over them, spreads of them and new maps and sets from anything but an
// array are in iterate.go. The keys and the values convert as any value that flows into a slot does.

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
// tsc infers from it, which may be narrower than slot (see newCollection). So
// is the object literal of a dictionary.
func (l *lowerer) collectionElem(e *tsast.Node, slot typemap.Rep) value {
	return l.convert(l.collectionValue(e, slot), slot, e)
}

// collectionValue is collectionElem without the conversion of the value.
func (l *lowerer) collectionValue(e *tsast.Node, slot typemap.Rep) value {
	defer l.expectLiteral(e, slot)()
	x, want := skipParens(e), present(slot).Present()
	if x.Kind == tsast.KindObjectLiteralExpression && want.Kind() == typemap.KindDict && !hasSpreadAssignment(x) {
		return l.dictLiteral(x, want)
	}
	expects := false // x is a new object that can be built as a want
	if x.Kind == tsast.KindNewExpression {
		name, ok := l.collectionName(x)
		expects = ok && (name == "Map" && want.Kind() == typemap.KindMap || name == "Set" && want.Kind() == typemap.KindSet)
	} else if name, ok := l.a.objectFunction(x); ok {
		expects = name == "fromEntries" && want.Kind() == typemap.KindDict
	}
	if expects {
		if l.expected == nil {
			l.expected = map[*tsast.Node]typemap.Rep{}
		}
		l.expected[x] = want
		defer delete(l.expected, x)
	}
	return l.expr(e)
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
		it, ok := l.iterate(args[0])
		switch {
		case !ok:
			return bad(rep)
		case it.set != nil && it.elem.Equal(elem):
			return value{x: rtCall("SetCopy", it.set.x), rep: rep}
		case it.set != nil:
			return value{x: rtCall("SetCopyFunc", it.set.x, l.converter(it.elem, elem, args[0])), rep: rep}
		case it.array == nil:
			return value{x: rtGenericCall("SetFrom", typ, l.single(it, elem, args[0])), rep: rep}
		}
		vals, spread = []value{l.collected(it, elem, args[0])}, []bool{true}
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
	mapOf := func(elems []ast.Expr, ellipsis bool) value {
		call := &ast.CallExpr{Fun: generic("MapOf"), Args: elems}
		if ellipsis {
			call.Ellipsis = 1
		}
		return value{x: call, rep: rep}
	}
	makeEntry := func(node *tsast.Node) func(k, v value) []ast.Expr {
		return func(k, v value) []ast.Expr {
			return []ast.Expr{entry(l.convert(k, rep.Key(), node).x, l.convert(v, rep.Elem(), node).x)}
		}
	}
	if lit := skipParens(arg); lit.Kind == tsast.KindArrayLiteralExpression && l.freshPairs(lit) {
		// [...m, [k, v], …]: a slice of entries, without tuples.
		elems := lit.Elements()
		spread := make([]bool, len(elems))
		vals := l.operands(elems, func(i int, e *tsast.Node) value {
			if kv, ok := pairNode(e); ok {
				vs := l.operands(kv, func(i int, e *tsast.Node) value {
					return l.collectionElem(e, []typemap.Rep{rep.Key(), rep.Elem()}[i])
				})
				return value{x: entry(vs[0].x, vs[1].x), rep: rep}
			}
			spread[i] = true
			it, ok := l.iterate(e.Expression())
			if !ok {
				return bad(rep)
			}
			return value{x: rtCall("Collect", rtCall("Joined", it.seq, l.pairFunc(it, []ast.Expr{generic("Entry")}, e, makeEntry(e)))), rep: rep}
		})
		return mapOf(l.elements(vals, spread, generic("Entry"), nil))
	}
	fromTuples := func(tuples ast.Expr, elem typemap.Rep) value {
		return mapOf([]ast.Expr{rtCall("SpreadMap", tuples, l.tupleFunc(elem, []ast.Expr{generic("Entry")}, arg, makeEntry(arg)))}, true)
	}
	if lit := skipParens(arg); lit.Kind == tsast.KindArrayLiteralExpression {
		// An element that is a tuple already is read only once the whole
		// literal has been evaluated, which may change the tuple.
		elem := l.m.EntryOf(rep)
		vals, spread := l.literalElems(lit, elem, l.collectionElem)
		elems, ellipsis := l.elements(vals, spread, l.goType(elem, lit), nil)
		return fromTuples(newArray(l.goType(elem, lit), elems, ellipsis), elem)
	}
	it, ok := l.iterate(arg)
	switch {
	case !ok:
		return bad(rep)
	case it.array != nil:
		return fromTuples(it.array.x, it.elem)
	}
	return value{x: rtCall("MapFrom", l.paired(it, rep.Key(), rep.Elem(), arg)), rep: rep}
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
		kv, ok := pairNode(e)
		if !ok {
			return nil, false
		}
		out = append(out, kv...)
	}
	return out, true
}

// freshPairs reports whether every element of the array literal lit is a
// new pair that nothing else refers to: an array literal [k, v], or a spread
// of the entries of a map or of entries().
func (l *lowerer) freshPairs(lit *tsast.Node) bool {
	for _, e := range lit.Elements() {
		if _, ok := pairNode(e); ok {
			continue
		}
		if e.Kind != tsast.KindSpreadElement {
			return false
		}
		if _, name, ok := l.iteratorCall(e.Expression()); ok {
			if name != "entries" {
				return false
			}
		} else if r, err := l.m.ValueOf(l.typeAt(e.Expression())); err != nil || r.Kind() != typemap.KindMap {
			return false
		}
	}
	return true
}

// pairNode returns k and v if e is the array literal [k, v].
func pairNode(e *tsast.Node) ([]*tsast.Node, bool) {
	p := skipParens(e)
	if p.Kind != tsast.KindArrayLiteralExpression || len(p.Elements()) != 2 || hasSpread(p) {
		return nil, false
	}
	return p.Elements(), true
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

// involvesCollection reports whether r is a Map, a Set or a Dict, or an array, an
// optional value or a function type that contains one.
func involvesCollection(r typemap.Rep) bool {
	switch r.Kind() {
	case typemap.KindMap, typemap.KindSet, typemap.KindDict:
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
	if innerKind(from) == typemap.KindDict || innerKind(to) == typemap.KindDict {
		l.dictRule5(node, src, dst, from, to)
		return
	}
	if !involvesCollection(from) || !involvesCollection(to) {
		l.unsupported(node, "A value of type '%s' where type '%s' is expected is not supported: weasel-ts represents a Map or a Set by a Go value of its own, which is no other kind of object (WSL-A-0003 rule 5).", src, dst)
		return
	}
	l.unsupported(node, "A value of type '%s' where type '%s' is expected is not supported: the two have different types of keys or values, literal types and 'undefined' and 'null' included, and a Map or a Set seen through a wider type could be given an entry that the narrower one leaves out, so weasel-ts keeps them apart (WSL-A-0003 rule 5). Give it the type it is used with from the start, as in 'new Map<string, number>()', or build a new one of the expected type.", src, dst)
}
