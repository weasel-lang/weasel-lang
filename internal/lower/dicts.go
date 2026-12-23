package lower

import (
	"go/ast"
	"go/token"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Dictionaries (WSL-T-0048): Record<string, V> and { [key: string]: V }
// lower to rt.Dict (rtsrc/rt/dict.go):
//
//	{ b: 1, [k]: 2 }           rt.DictOf(rt.Entry[string, float64]{Key: "b", Value: 1}, …)
//	{ ...d, b: 1 }             rt.DictOf(rt.Concat(d.Entries(), []rt.Entry[string, float64]{…})...)
//	d[k], d.name               d.Get(k), d.Get("name")   (an rt.Opt[V], converted as an index read)
//	d[k] = v                   d.Set(k, v)
//	d[k] += v                  d.Set(k, d.Get(k).Value()+v)
//	d[k] ??= v                 if !d.Get(k).IsSome() { d.Set(k, v) }
//	k in d, delete d[k]        d.Has(k), d.Delete(k)
//	for (const k in d)         for k := range d.ForIn()
//
// A key that is a number converts to a string as JavaScript does. Every
// access is a Go call, so Go orders it with the other calls of its
// expression, as it does the reads and writes of an array's elements.

// isDictType reports whether t is (the type of a value that is) a
// dictionary, possibly with null or undefined.
func isDictType(c *tsc.Checker, t tsc.Type) bool {
	if members := t.UnionMembers(); members != nil {
		found := false
		for _, m := range members {
			if k := m.Kind(); k == tsc.KindUndefined || k == tsc.KindNull {
				continue
			}
			if !typemap.IsDictType(c, m) {
				return false
			}
			found = true
		}
		return found
	}
	return typemap.IsDictType(c, t)
}

// isDictAccess reports whether n is d.name or d[k] on a dictionary.
func isDictAccess(c *tsc.Checker, n *tsast.Node) bool {
	switch n.Kind {
	case tsast.KindPropertyAccessExpression, tsast.KindElementAccessExpression:
		return isDictType(c, c.TypeAtLocation(n.Expression()))
	}
	return false
}

// dictKeyNode returns the node of the key of the access n on a dictionary,
// or nil if the key is a constant, which it returns lowered: the name in
// d.name, or a number literal.
func dictKeyNode(n *tsast.Node) (*tsast.Node, ast.Expr) {
	if n.Kind == tsast.KindPropertyAccessExpression {
		return nil, quote(n.Name().Text())
	}
	return keyNode(n.AsElementAccessExpression().ArgumentExpression)
}

func keyNode(k *tsast.Node) (*tsast.Node, ast.Expr) {
	if e := skipParens(k); e.Kind == tsast.KindNumericLiteral {
		return nil, quote(e.Text()) // the scanner writes it as JavaScript does
	}
	return k, nil
}

// dictKey lowers the key k of a dictionary to a Go string.
func (l *lowerer) dictKey(k *tsast.Node) value {
	if l.staleRef(k) != nil {
		return l.stringFrom(l.open(k), k)
	}
	v := l.expr(k)
	if r := v.rep.Kind(); r == typemap.KindFloat64 || r == typemap.KindOpt && v.rep.Elem().Kind() == typemap.KindFloat64 {
		v = l.convert(v, typemap.Float64, k)
		return value{x: rtCall("NumberToString", v.x), rep: typemap.String}
	}
	return l.convert(v, typemap.String, k)
}

// dictOperands lowers, in JavaScript's order, the dictionary and the key of
// the access n and then, if it is not nil, rhs with lower, given the
// representation of the dictionary's values.
func (l *lowerer) dictOperands(n, rhs *tsast.Node, lower func(elem typemap.Rep) value) (dict, key, right value, ok bool) {
	nodes := []*tsast.Node{n.Expression()}
	k, constant := dictKeyNode(n)
	if k != nil {
		nodes = append(nodes, k)
	}
	if rhs != nil {
		nodes = append(nodes, rhs)
	}
	var elem typemap.Rep
	vals := l.operands(nodes, func(i int, x *tsast.Node) value {
		switch {
		case i == 0:
			d := l.expr(x)
			if d.rep.Kind() != typemap.KindDict {
				l.internal(x, "a dictionary of representation %s", d.rep.Describe())
				return bad(typemap.DictOf(typemap.Float64, ""))
			}
			elem, ok = d.rep.Elem(), true
			return d
		case x == k:
			return l.dictKey(x)
		}
		if !ok {
			return bad(typemap.Float64)
		}
		return lower(elem)
	})
	key = value{x: constant, rep: typemap.String, pure: true}
	if k != nil {
		key = vals[1]
	}
	if rhs != nil {
		right = vals[len(vals)-1]
	}
	return vals[0], key, right, ok
}

// dictRead lowers the read n (d.name, d[k]) of a dictionary, converted as an
// index read of an array is (see narrowElement): once the checker has
// concluded that the property is not undefined, it traps if it is.
func (l *lowerer) dictRead(n *tsast.Node) value {
	d, k, _, ok := l.dictOperands(n, nil, nil)
	if !ok {
		return bad(typemap.Float64)
	}
	return l.narrowElement(n, l.getAt(d, k, n), d.rep.Elem())
}

// exprOrMissing is expr for an operand that may be undefined whatever its
// type says: of console.log, typeof, an equality or a condition. The checker
// does not see that 'delete d[k]' ends what it has concluded about d[k], so
// that console.log(d[k]) or d[k] === undefined after it must not rely on
// the conclusion, as dictRead does: the read keeps undefined.
func (l *lowerer) exprOrMissing(e *tsast.Node) value {
	if l.staleRef(e) != nil {
		return l.raw(e)
	}
	n := skipParens(e)
	if _, bound := l.bound[n]; bound || !isDictAccess(l.c, n) || isChainLink(n) || l.typeAt(n).Kind() == tsc.KindNever {
		v := l.expr(e)
		if v.never {
			// Code that never runs, which Go still wants a value of.
			return l.convert(v, typemap.MixedOf(0), e)
		}
		return v
	}
	t := l.typeAt(n)
	want := l.valueRepOf(t, n)
	if hasUndefined(t) || isAbsentRep(want) || !want.HasGoType() {
		return l.expr(e)
	}
	d, k, _, ok := l.dictOperands(n, nil, nil)
	if !ok {
		return bad(typemap.Float64)
	}
	if full, x := fullRead(l.getAt(d, k, n), d.rep.Elem()); want.WithUndefined().Equal(full) {
		return value{x: x, rep: full}
	}
	return l.narrowElement(n, l.getAt(d, k, n), d.rep.Elem())
}

// dictTarget is elementTarget for a property of a dictionary: it evaluates
// the dictionary and the key into expressions that can be used more than
// once.
func (l *lowerer) dictTarget(n, rhs *tsast.Node) (*target, []ast.Stmt, bool) {
	d, k, _, ok := l.dictOperands(n, nil, nil)
	if !ok {
		return nil, nil, false
	}
	writes := map[tsc.Symbol]bool{}
	if rhs != nil {
		writes = l.a.mayWrite(rhs)
	}
	var pre []ast.Stmt
	reuse := func(v value, node *tsast.Node, base string) ast.Expr {
		if v.pure && (isLiteralExpr(v.x) || isIdent(v.x) && !intersects(l.a.readsUnordered(node), writes)) {
			return v.x
		}
		tmp := l.scope.Fresh(base)
		pre = append(pre, at(l, assignStmt(ident(tmp), token.DEFINE, l.typed(v, v.rep, node)), node))
		return ident(tmp)
	}
	t := &target{node: n, rep: d.rep.Elem(), dict: true}
	t.array = reuse(d, n.Expression(), "d")
	t.index = k.x
	if node, _ := dictKeyNode(n); node != nil {
		t.index = reuse(k, node, "k")
	}
	pre = append(pre, l.checkTarget(t, d, k, n)...)
	return t, pre, true
}

// assignDict lowers the assignment n of the property lhs of a dictionary to
// statements, with its value if asValue (see assign).
func (l *lowerer) assignDict(n *tsast.Node, op tsast.Kind, lhs, rhs *tsast.Node, asValue bool) ([]ast.Stmt, value) {
	switch {
	case op == tsast.KindQuestionQuestionEqualsToken:
		return l.dictNullishAssign(n, lhs, rhs, asValue)
	case op == tsast.KindEqualsToken && !asValue:
		d, k, v, ok := l.dictOperands(lhs, rhs, func(elem typemap.Rep) value { return l.dictValue(rhs, elem) })
		if !ok {
			return nil, value{}
		}
		return []ast.Stmt{at(l, &ast.ExprStmt{X: methodCall(d.x, "Set", k.x, v.x)}, n)}, value{}
	}
	return l.assignElementTarget(n, op, lhs, rhs, asValue)
}

// dictValue lowers e, a value stored in a dictionary, converted to the
// representation elem of its values.
func (l *lowerer) dictValue(e *tsast.Node, elem typemap.Rep) value {
	return l.slot(e, elem)
}

// dictNullishAssign lowers d[k] ??= v:
//
//	if !d.Get(k).IsSome() { d.Set(k, v) }
//
// and, with asValue, with the value in a variable:
//
//	v := d.Get(k); if !v.IsSome() { x := …; d.Set(k, x); v = rt.Some(x) }
func (l *lowerer) dictNullishAssign(n, lhs, rhs *tsast.Node, asValue bool) ([]ast.Stmt, value) {
	t, stmts, ok := l.dictTarget(lhs, rhs)
	if !ok {
		return nil, bad(typemap.Float64)
	}
	rep, x := fullRead(methodCall(t.array, "Get", t.index), t.rep)
	cur := value{x: x, rep: rep}
	if asValue {
		name := l.scope.Fresh("v")
		stmts = append(stmts, at(l, assignStmt(ident(name), token.DEFINE, x), lhs))
		cur = value{x: ident(name), rep: rep, pure: true}
	}
	test := l.isAbsent(cur, typemap.Null, true, token.EQL, lhs)
	leave := l.enter()
	v := l.dictValue(rhs, t.rep)
	var body []ast.Stmt
	if asValue {
		tmp := l.scope.Fresh("x")
		body = append(body, at(l, assignStmt(ident(tmp), token.DEFINE, l.typed(v, t.rep, rhs)), rhs))
		v = value{x: ident(tmp), rep: t.rep, pure: true}
	}
	body = append(body, at(l, t.store(v.x), n))
	if asValue {
		body = append(body, at(l, assignStmt(cur.x, token.ASSIGN, l.convert(v, rep, rhs).x), n))
	}
	leave()
	stmts = append(stmts, at(l, &ast.IfStmt{Cond: test.x, Body: &ast.BlockStmt{List: body}}, n))
	if len(stmts) > 1 && !asValue {
		stmts = []ast.Stmt{at(l, &ast.BlockStmt{List: stmts}, n)}
	}
	return stmts, cur
}

// inDict lowers k in d to d.Has(k), evaluating k first.
func (l *lowerer) inDict(n *tsast.Node) value {
	b := n.AsBinaryExpression()
	k, constant := keyNode(b.Left)
	if k != nil && skipParens(k).Kind == tsast.KindStringLiteral {
		constant = l.expr(k).x
	}
	if constant != nil {
		return value{x: methodCall(l.expr(b.Right).x, "Has", constant), rep: typemap.Bool}
	}
	vals := l.operands([]*tsast.Node{k, b.Right}, func(i int, e *tsast.Node) value {
		if i == 0 {
			return l.dictKey(e)
		}
		return l.expr(e)
	})
	if d := vals[1]; d.at != nil {
		return l.staleIn(vals[0], d)
	}
	if isIdent(vals[0].x) && isIdent(vals[1].x) {
		return value{x: methodCall(vals[1].x, "Has", vals[0].x), rep: typemap.Bool}
	}
	// Go would evaluate the dictionary, the receiver, before the key.
	return value{x: rtCall("In", vals[0].x, vals[1].x), rep: typemap.Bool}
}

// deleteExpr lowers delete d[k] and delete d.name to d.Delete(k), whose
// value is always true.
func (l *lowerer) deleteExpr(n *tsast.Node) value {
	if v, ok := l.staleDelete(n); ok {
		return v
	}
	d, k, _, ok := l.dictOperands(skipParens(n.Expression()), nil, nil)
	if !ok {
		return bad(typemap.Bool)
	}
	return value{x: methodCall(d.x, "Delete", k.x), rep: typemap.Bool}
}

// forInStmt lowers for (const k in d) to for k := range d.ForIn().
func (l *lowerer) forInStmt(n *tsast.Node) ast.Stmt {
	f := n.AsForInOrOfStatement()
	defer l.enter()()
	decls := declarations(f.Initializer)
	if len(decls) != 1 {
		l.internal(f.Initializer, "for…in with %d declarations", len(decls))
		return &ast.EmptyStmt{}
	}
	dict := l.maybeAbsent(f.Expression)
	if k := dict.rep.Kind(); k == typemap.KindNullish || k == typemap.KindOpt {
		// The loop does nothing for null and undefined, nor does ForIn for nil.
		dict = value{x: methodCall(dict.x, "ValueOr", ident("nil")), rep: dict.rep.Elem()}
	}
	if dict.rep.Kind() != typemap.KindDict {
		l.internal(f.Expression, "for…in over a value of representation %s", dict.rep.Describe())
		return &ast.EmptyStmt{}
	}
	d := decls[0]
	name := l.declare(d, false)
	sym := l.a.symbolOf(d)
	loop := &ast.RangeStmt{X: methodCall(dict.x, "ForIn")}
	var prefix []ast.Stmt
	if len(l.a.refs[sym]) > 0 {
		loop.Key, loop.Tok = ident(name), token.DEFINE
		if l.a.reads[sym] == 0 {
			prefix = append(prefix, at(l, blank(ident(name)), d))
		}
	}
	loop.Body = l.body(f.Statement, prefix)
	return at(l, loop, n)
}

// dictLiteral lowers the object literal n, a dictionary of representation
// rep. The keys and the values are evaluated in the order written, and the
// properties of a spread dictionary read where it stands.
func (l *lowerer) dictLiteral(n *tsast.Node, rep typemap.Rep) value {
	elem := rep.Elem()
	entry := func() ast.Expr {
		return &ast.IndexListExpr{X: rtSel("Entry"), Indices: []ast.Expr{ident("string"), l.goType(elem, n)}}
	}
	props := n.AsObjectLiteralExpression().Properties.Nodes
	if len(props) == 0 {
		return value{x: rtGenericCall("NewDict", l.goType(elem, n)), rep: rep}
	}
	// The operands: for each property its key, if it is computed, and its
	// value; for a spread its dictionary.
	type part struct {
		prop *tsast.Node
		key  bool
	}
	var nodes []*tsast.Node
	var parts []part
	add := func(e, prop *tsast.Node, key bool) {
		nodes, parts = append(nodes, e), append(parts, part{prop: prop, key: key})
	}
	constant := make([]ast.Expr, len(props))
	for i, p := range props {
		if p.Kind == tsast.KindSpreadAssignment {
			add(p.Expression(), p, false)
			continue
		}
		if name := p.Name(); name.Kind == tsast.KindComputedPropertyName {
			k, c := keyNode(name.Expression())
			if constant[i] = c; k != nil {
				add(k, p, true)
			}
		} else {
			constant[i] = quote(name.Text())
		}
		add(propertyValueNode(p), p, false)
	}
	vals := l.operands(nodes, func(i int, e *tsast.Node) value {
		switch p := parts[i]; {
		case p.key:
			return l.dictKey(e)
		case p.prop.Kind == tsast.KindSpreadAssignment:
			return l.dictSpread(e, elem)
		default:
			return l.propertyValue(p.prop, e, elem)
		}
	})
	elems := make([]value, len(props))
	spread := make([]bool, len(props))
	next := 0
	for i, p := range props {
		if p.Kind == tsast.KindSpreadAssignment {
			elems[i], spread[i] = vals[next], true
			next++
			continue
		}
		key := constant[i]
		if key == nil {
			key = vals[next].x
			next++
		}
		elems[i] = value{x: &ast.CompositeLit{Type: entry(), Elts: []ast.Expr{
			&ast.KeyValueExpr{Key: ident("Key"), Value: key},
			&ast.KeyValueExpr{Key: ident("Value"), Value: vals[next].x},
		}}}
		next++
	}
	args, ellipsis := l.elements(elems, spread, entry(), nil)
	call := rtCall("DictOf", args...)
	if ellipsis {
		call.Ellipsis = 1
	}
	return value{x: call, rep: rep}
}

// dictSpread lowers e, a dictionary spread into a new one whose values have
// the representation elem, to a Go slice of its entries: none if it is null
// or undefined.
func (l *lowerer) dictSpread(e *tsast.Node, elem typemap.Rep) value {
	v := l.maybeAbsent(e)
	if v.rep.Kind() == typemap.KindNullish {
		v = value{x: methodCall(v.x, "ValueOr", ident("nil")), rep: v.rep.Elem()}
	}
	if v.rep.Kind() != typemap.KindDict {
		l.internal(e, "spreading a value of representation %s into a dictionary", v.rep.Describe())
		return bad(elem)
	}
	if v.rep.Elem().Equal(elem) {
		return value{x: methodCall(v.x, "Entries"), rep: elem}
	}
	return value{x: rtCall("DictSpread", v.x, l.converter(v.rep.Elem(), elem, e)), rep: elem}
}

// dictRule5 reports the value node, of type src and representation from,
// flowing into a slot of type dst and representation to, one of which is
// or contains a dictionary, where the two differ (see rule5).
func (l *lowerer) dictRule5(node *tsast.Node, src, dst string, from, to typemap.Rep) {
	fk, tk := innerKind(from), innerKind(to)
	switch {
	case fk == tk:
		l.unsupported(node, "A value of type '%s' where type '%s' is expected is not supported: the two have different types of values, literal types and 'undefined' and 'null' included, and a dictionary seen through a wider type could be given a value that the narrower one leaves out, so weasel-ts keeps them apart (WSL-A-0003 rule 5). Give it the type it is used with from the start, or build a new one of the expected type, as in '{ ...d }'.", src, dst)
	case tk == typemap.KindDict:
		l.unsupported(node, "A value of type '%s' where the dictionary '%s' is expected is not supported: weasel-ts represents an object with fixed properties by a Go struct, which cannot be given other properties (WSL-A-0003 rule 5). Write the object literal where the dictionary is its type, as in 'const d: %s = { … }', or build a dictionary from the object's properties.", src, dst, dst)
	default:
		l.unsupported(node, "A value of type '%s' where type '%s' is expected is not supported: weasel-ts represents a dictionary by a Go value of its own, which is no other kind of object (WSL-A-0003 rule 5). Build an object of the expected type from the dictionary's values.", src, dst)
	}
}
