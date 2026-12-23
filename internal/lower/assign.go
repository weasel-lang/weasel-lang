package lower

import (
	"go/ast"
	"go/token"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Assignments, compound assignments, ++ and --.
//
// In Go these are statements; in JavaScript they are expressions. As
// statements (the common case: x = 1;, total += x;, i++ in a for clause)
// they lower to the Go statement directly. Used as a value (f(x++),
// a = b = 1, while ((n = next()) > 0)) they lower to an immediately invoked
// function literal that performs the assignment and returns the value:
//
//	func() float64 { x++; return x }()
//
// A Go call is evaluated in order with the other calls of its expression, so
// JavaScript's left-to-right order is kept (see lowerer.operands), and the
// && and || around it still short-circuit.

// target is the place an assignment stores to: a variable, an element of
// an array, or a property of a data shape; an element of a tuple is a
// property.
type target struct {
	node *tsast.Node
	// rep is the representation of the stored value: the variable's
	// declared type, the array's element type, or the property's field.
	rep typemap.Rep
	// For a variable:
	sym  tsc.Symbol
	name string
	// tdz is the initialization flag that an access to the variable
	// checks, or "" (see switchStmt).
	tdz string
	// For an element: the array and the index, as expressions that may be
	// evaluated more than once (variables or constants); for a property of
	// a dictionary (dict), the dictionary and the key.
	array, index ast.Expr
	dict         bool
	// For a property: the object, as an expression that may be evaluated
	// more than once, and the field's Go name.
	object ast.Expr
	objRep typemap.Rep
	field  string
	// static reports a static field of a class: the package-level variable
	// name.
	static bool
}

func (t *target) isElement() bool  { return t.array != nil }
func (t *target) isProperty() bool { return t.object != nil }

// lhs returns the Go expression of a variable or property target.
func (t *target) lhs() ast.Expr {
	if t.isProperty() {
		return &ast.SelectorExpr{X: operand(t.object, precPrimary), Sel: ident(t.field)}
	}
	return ident(t.name)
}

// store returns the statement that stores x, of representation t.rep.
func (t *target) store(x ast.Expr) ast.Stmt {
	if t.isElement() {
		return &ast.ExprStmt{X: methodCall(t.array, "Set", t.index, x)}
	}
	return assignStmt(t.lhs(), token.ASSIGN, x)
}

// variableTarget returns the target for an identifier.
func (l *lowerer) variableTarget(n *tsast.Node) (*target, bool) {
	s := refSymbol(l.c, n) // the variable, for a shorthand target ({ x } = o)
	if _, ok := l.a.decls[s]; !ok {
		l.internal(n, "assigning '%s', which the program does not declare", n.Text())
		return nil, false
	}
	return &target{node: n, rep: l.declaredRep(s, n), sym: s, name: l.nameOf(s, n), tdz: l.tdzFlag(s, n)}, true
}

// elementTarget evaluates the array and the index of the element access n,
// which is assigned (and read) after rhs is evaluated, into expressions that
// can be used more than once: the array's variable and a constant index
// stay as they are, unless rhs may assign the variable; anything else goes
// into a temporary. It returns the statements that set the temporaries.
func (l *lowerer) elementTarget(n, rhs *tsast.Node) (*target, []ast.Stmt, bool) {
	if l.isTupleAccess(n) {
		return l.propertyTarget(n, rhs)
	}
	if isDictAccess(l.c, n) {
		return l.dictTarget(n, rhs)
	}
	e := n.AsElementAccessExpression()
	writes := map[tsc.Symbol]bool{}
	if rhs != nil {
		writes = l.a.mayWrite(rhs)
	}
	vals := l.numberIndexOperands(e.Expression, e.ArgumentExpression)
	arr, idx := vals[0], vals[1]
	if arr.rep.Kind() != typemap.KindArray {
		l.internal(n, "assigning an element of a value of representation %s", arr.rep)
		return nil, nil, false
	}
	var pre []ast.Stmt
	reuse := func(v value, node *tsast.Node, base string) ast.Expr {
		if v.k != nil || (v.pure && isIdent(v.x) && !intersects(l.a.readsUnordered(node), writes)) {
			return v.x
		}
		tmp := l.scope.Fresh(base)
		pre = append(pre, at(l, assignStmt(ident(tmp), token.DEFINE, l.typed(v, v.rep, node)), node))
		return ident(tmp)
	}
	t := &target{node: n, rep: arr.rep.Elem()}
	t.array = reuse(arr, e.Expression, "a")
	t.index = reuse(idx, e.ArgumentExpression, "i")
	pre = append(pre, l.checkTarget(t, arr, idx, n)...)
	return t, pre, true
}

// propertyTarget evaluates the object of the property access n (o.p), a
// data shape, whose property is assigned (and read) after rhs is evaluated,
// into an expression that can be used more than once: the object's variable,
// or a chain of property reads (a.b in a.b.c), stays as it is, unless rhs
// may assign the variable or (for a chain) a property; anything else goes
// into a temporary. It returns the statement that sets the temporary.
func (l *lowerer) propertyTarget(n, rhs *tsast.Node) (*target, []ast.Stmt, bool) {
	if isDictAccess(l.c, n) {
		return l.dictTarget(n, rhs)
	}
	if info, mem, static, ok := l.classMember(n); ok && static {
		t, pre := l.staticTarget(n, info, mem)
		return t, pre, true
	}
	writes := map[tsc.Symbol]bool{}
	if rhs != nil {
		writes = l.a.mayWrite(rhs)
	}
	recvNode := n.Expression()
	recv := l.memberRecv(recvNode)
	f, ok := l.field(n, recv.rep)
	if !ok {
		return nil, nil, false
	}
	t := &target{node: n, rep: f.Rep, field: f.GoName, object: recv.x, objRep: recv.rep}
	var pre []ast.Stmt
	if !(recv.pure && isSelectorChain(recv.x) && !intersects(l.a.readsUnordered(recvNode), writes)) {
		tmp := l.scope.Fresh("o")
		pre = append(pre, at(l, assignStmt(ident(tmp), token.DEFINE, recv.x), recvNode))
		t.object = ident(tmp)
	}
	return t, pre, true
}

// isSelectorChain reports whether x is a variable or a chain of field
// selectors on one (a, a.b, a.b.c).
func isSelectorChain(x ast.Expr) bool {
	for {
		switch e := x.(type) {
		case *ast.Ident:
			return true
		case *ast.SelectorExpr:
			x = e.X
		default:
			return false
		}
	}
}

func isIdent(x ast.Expr) bool {
	_, ok := x.(*ast.Ident)
	return ok
}

// numberIndexOperands lowers an array (or string) and its index.
func (l *lowerer) numberIndexOperands(arr, index *tsast.Node) []value {
	return l.operands([]*tsast.Node{arr, index}, func(i int, x *tsast.Node) value {
		if i == 0 {
			return l.expr(x)
		}
		return l.slot(x, typemap.Float64)
	})
}

// load reads the current value of t, as narrowed by the checker at the
// target (Rule 0): a compound assignment or ++ reads before it writes. A
// stale read (see stale.go) gives the declared representation, marked.
func (l *lowerer) load(t *target) value {
	return l.staleLoad(t.node, func() value { return l.loadTarget(t) })
}

func (l *lowerer) loadTarget(t *target) value {
	switch {
	case t.isElement():
		return l.narrowElement(t.node, methodCall(t.array, "Get", t.index), t.rep)
	case t.isProperty():
		return l.fieldRead(t.node, value{x: t.object, rep: t.objRep, pure: true})
	case t.static:
		return l.narrowRead(t.node, ident(t.name), t.rep, true)
	}
	return l.reference(t.node)
}

// assignStmts lowers an assignment or compound assignment used as a
// statement.
func (l *lowerer) assignStmts(n *tsast.Node) []ast.Stmt {
	stmts, _ := l.assign(n, false)
	return stmts
}

// assignExpr lowers an assignment or compound assignment used as a value.
// The value is that of the assigned variable or element, converted to the
// type the checker gives the expression (Rule 0): (s ??= "x") is a string
// even if s is a string | undefined.
func (l *lowerer) assignExpr(n *tsast.Node) value {
	v := l.assignValue(n)
	if v.stale != nil {
		return l.convert(v, l.valueRepOf(l.typeAt(n), n), n)
	}
	return v
}

// assignValue is assignExpr, but where the assigned value is a stale read,
// whose type excludes values that it may have, gives it as open does.
func (l *lowerer) assignValue(n *tsast.Node) value {
	defer l.enter()()
	stale := l.assignedStale(n)
	stmts, result := l.assign(n, true)
	if stale != nil {
		ret := at(l, &ast.ReturnStmt{Results: []ast.Expr{result.x}}, n)
		return value{x: iife(l.goType(result.rep, n), append(stmts, ret)...), rep: result.rep, stale: stale}
	}
	// The type is the right-hand side's own, which may have no
	// representation where the target's has one (t = u = [null], a [string |
	// null]): the value then keeps the target's.
	if want, err := l.m.ValueOf(l.typeAt(n)); err == nil && want.HasGoType() && !want.Equal(result.rep) {
		if conv, ok := typemap.Convert(result.rep, want); ok {
			result = value{x: conv.Apply(result.x, want), rep: want}
		}
	}
	ret := at(l, &ast.ReturnStmt{Results: []ast.Expr{result.x}}, n)
	return value{x: iife(l.goType(result.rep, n), append(stmts, ret)...), rep: result.rep}
}

// assign lowers the assignment n into statements. With asValue, it also
// returns the assignment's value, which the statements leave in variables
// (for the function literal of assignExpr to return).
func (l *lowerer) assign(n *tsast.Node, asValue bool) ([]ast.Stmt, value) {
	b := n.AsBinaryExpression()
	op := b.OperatorToken.Kind
	lhs, rhs := skipParens(b.Left), b.Right
	if op == tsast.KindEqualsToken {
		if stmts, v, ok := l.staleAssign(n, lhs, rhs, asValue); ok {
			return stmts, v
		}
	}
	if isDictAccess(l.c, lhs) {
		return l.assignDict(n, op, lhs, rhs, asValue)
	}
	if op == tsast.KindQuestionQuestionEqualsToken {
		return l.nullishAssign(n)
	}
	if lhs.Kind == tsast.KindObjectLiteralExpression || lhs.Kind == tsast.KindArrayLiteralExpression {
		if asValue {
			return l.destructuringAssign(n)
		}
		// Keep the temporaries in a block of their own.
		defer l.enter()()
		stmts, _ := l.destructuringAssign(n)
		if len(stmts) > 1 {
			stmts = []ast.Stmt{at(l, &ast.BlockStmt{List: stmts}, n)}
		}
		return stmts, value{}
	}

	switch lhs.Kind {
	case tsast.KindIdentifier:
		t, ok := l.variableTarget(lhs)
		if !ok {
			return nil, bad(typemap.Float64)
		}
		return l.assignVariable(n, op, t, rhs, asValue)

	case tsast.KindElementAccessExpression:
		if l.isTupleAccess(lhs) {
			return l.assignProperty(n, op, lhs, rhs, asValue)
		}
		return l.assignElement(n, op, lhs, rhs, asValue)

	case tsast.KindPropertyAccessExpression:
		if op == tsast.KindEqualsToken && !asValue {
			if stmts, ok := l.nameAssignment(n, lhs, rhs); ok {
				return stmts, value{}
			}
		}
		if info, mem, static, ok := l.classMember(lhs); ok {
			switch {
			case static:
				t, pre := l.staticTarget(lhs, info, mem)
				stmts, v := l.assignVariable(n, op, t, rhs, asValue)
				return append(pre, stmts...), v
			case mem.IsAccessor():
				return l.accessorAssign(n, op, lhs, rhs, l.classAccessor(info, mem), asValue)
			}
		}
		if acc, ok := l.ifaceAccessor(lhs); ok {
			return l.accessorAssign(n, op, lhs, rhs, acc, asValue)
		}
		return l.assignProperty(n, op, lhs, rhs, asValue)
	}
	l.internal(lhs, "assigning to %s", describeKind(lhs))
	return nil, bad(typemap.Float64)
}

// assignVariable lowers the assignment or compound assignment n of the
// variable target t (a variable, or a class's static field) to statements,
// with its value if asValue (see assign).
func (l *lowerer) assignVariable(n *tsast.Node, op tsast.Kind, t *target, rhs *tsast.Node, asValue bool) ([]ast.Stmt, value) {
	if op == tsast.KindEqualsToken {
		if !asValue && l.branches(rhs) && t.tdz == "" {
			// x = c ? a : b: if c { x = a } else { x = b }; x = a || b likewise.
			return l.deliver(rhs, sink{kind: sinkStore, rep: t.rep, name: t.name}), value{}
		}
		v := l.slot(rhs, t.rep)
		x := v.x
		if t.tdz != "" {
			// JavaScript checks the variable after evaluating the
			// value.
			x = tdzCheck(l.typed(v, t.rep, rhs), t.tdz, t.node)
		}
		return []ast.Stmt{at(l, t.store(x), n)}, value{x: ident(t.name), rep: t.rep}
	}
	// A compound assignment reads the variable first: through load,
	// which checks it if it must (see switchStmt).
	pinned := l.a.mayWrite(rhs)[t.sym]
	inPlace := !pinned && t.tdz == ""
	if t.rep.Kind() == typemap.KindFloat64 && inPlace && op != tsast.KindAsteriskEqualsToken {
		if tok, ok := goOp[op]; ok {
			// x += y, x -= y, x /= y. (x *= y is x = float64(x * y):
			// see arith.)
			y := l.operandOf(op, rhs)
			s := assignStmt(ident(t.name), tok+token.ADD_ASSIGN-token.ADD, y.x)
			return []ast.Stmt{at(l, s, n)}, value{x: ident(t.name), rep: t.rep}
		}
	}
	if t.rep.Kind() == typemap.KindString && inPlace && op == tsast.KindPlusEqualsToken {
		// s += y, with y the concatenation of the right-hand side's
		// parts.
		y := l.concatValues(nil, l.concatParts(rhs, nil))
		s := assignStmt(ident(t.name), token.ADD_ASSIGN, y.x)
		return []ast.Stmt{at(l, s, n)}, value{x: ident(t.name), rep: t.rep}
	}
	cur := l.load(t)
	if pinned {
		cur = l.pin(cur)
	}
	v := l.convert(l.combine(op, cur, rhs), t.rep, n)
	return []ast.Stmt{at(l, t.store(v.x), n)}, value{x: ident(t.name), rep: t.rep}
}

// assignElement lowers the assignment or compound assignment n of the
// element lhs (xs[i]) to statements, with its value if asValue (see
// assign).
func (l *lowerer) assignElement(n *tsast.Node, op tsast.Kind, lhs, rhs *tsast.Node, asValue bool) ([]ast.Stmt, value) {
	if op == tsast.KindEqualsToken && !asValue {
		// xs[i] = v: the array, the index and the value, in order.
		e := lhs.AsElementAccessExpression()
		var elem typemap.Rep
		vals := l.operands([]*tsast.Node{e.Expression, e.ArgumentExpression, rhs}, func(i int, x *tsast.Node) value {
			switch i {
			case 0:
				v := l.expr(x)
				if v.rep.Kind() != typemap.KindArray {
					l.internal(x, "assigning an element of a value of representation %s", v.rep)
					return bad(typemap.ArrayOf(typemap.Float64))
				}
				elem = v.rep.Elem()
				return v
			case 1:
				return l.slot(x, typemap.Float64)
			}
			return l.slot(x, elem)
		})
		s := &ast.ExprStmt{X: methodCall(vals[0].x, "Set", vals[1].x, vals[2].x)}
		return []ast.Stmt{at(l, s, n)}, value{}
	}
	return l.assignElementTarget(n, op, lhs, rhs, asValue)
}

// assignElementTarget lowers the assignment or compound assignment n of the
// element lhs, or of a property of a dictionary, with the array and the
// index in expressions that can be used more than once (see elementTarget).
func (l *lowerer) assignElementTarget(n *tsast.Node, op tsast.Kind, lhs, rhs *tsast.Node, asValue bool) ([]ast.Stmt, value) {
	t, pre, ok := l.elementTarget(lhs, rhs)
	if !ok {
		return nil, bad(typemap.Float64)
	}
	var v value
	if op == tsast.KindEqualsToken {
		v = l.slot(rhs, t.rep)
	} else {
		v = l.convert(l.combine(op, l.load(t), rhs), t.rep, n)
	}
	if asValue && !v.pure {
		tmp := l.scope.Fresh("v")
		pre = append(pre, at(l, assignStmt(ident(tmp), token.DEFINE, l.typed(v, t.rep, n)), n))
		v = value{x: ident(tmp), rep: t.rep, pure: true}
	}
	out := append(pre, at(l, t.store(v.x), n))
	if len(pre) > 0 && !asValue {
		// Keep the temporaries in a block of their own.
		out = []ast.Stmt{at(l, &ast.BlockStmt{List: out}, n)}
	}
	return out, value{x: l.typed(v, t.rep, n), rep: t.rep}
}

// assignProperty lowers the assignment or compound assignment n of the
// property lhs (o.p) of a data shape, or element lhs (t[0]) of a tuple.
// JavaScript evaluates o, then the
// right-hand side, then (for a compound assignment) reads o.p, computes and
// stores. As a statement, o.p = v is o.P = v, with o pinned if v may
// assign it (see operands); o.p op= v reads the field before v is evaluated
// (pinned if v may write any property: Go orders memory reads only against
// calls), unless o.P op= v is the same (a number or string field, and v
// writes no property).
//
// Assigning an optional property of an Ordered shape (see print.go) also
// adds the property to the object's order, after the store.
func (l *lowerer) assignProperty(n *tsast.Node, op tsast.Kind, lhs, rhs *tsast.Node, asValue bool) ([]ast.Stmt, value) {
	added, adds := typemap.Field{}, false
	if op == tsast.KindEqualsToken {
		added, adds = l.addsProperty(lhs)
	}
	if op == tsast.KindEqualsToken && !asValue && !adds {
		var f typemap.Field
		vals := l.operands([]*tsast.Node{lhs.Expression(), rhs}, func(i int, x *tsast.Node) value {
			if i == 0 {
				v := l.expr(x)
				var ok bool
				if f, ok = l.field(lhs, v.rep); !ok {
					return bad(v.rep)
				}
				return v
			}
			return l.slot(x, f.Rep)
		})
		s := assignStmt(&ast.SelectorExpr{X: operand(vals[0].x, precPrimary), Sel: ident(f.GoName)}, token.ASSIGN, l.typed(vals[1], f.Rep, rhs))
		return []ast.Stmt{at(l, s, n)}, value{}
	}
	t, pre, ok := l.propertyTarget(lhs, rhs)
	if !ok {
		return nil, bad(typemap.Float64)
	}
	heapWritten := l.a.mayWrite(rhs)[heap]
	var v value
	switch {
	case op == tsast.KindEqualsToken:
		v = l.slot(rhs, t.rep)
	case !heapWritten && t.rep.Kind() == typemap.KindFloat64 && op != tsast.KindAsteriskEqualsToken && goOp[op] != 0:
		// o.P += y, o.P -= y, o.P /= y.
		y := l.operandOf(op, rhs)
		s := assignStmt(t.lhs(), goOp[op]+token.ADD_ASSIGN-token.ADD, y.x)
		return l.propertyResult(n, t, append(pre, at(l, s, n)), asValue)
	case !heapWritten && t.rep.Kind() == typemap.KindString && op == tsast.KindPlusEqualsToken:
		y := l.concatValues(nil, l.concatParts(rhs, nil))
		s := assignStmt(t.lhs(), token.ADD_ASSIGN, y.x)
		return l.propertyResult(n, t, append(pre, at(l, s, n)), asValue)
	default:
		cur := l.load(t)
		if heapWritten {
			cur = l.pin(cur)
		}
		v = l.convert(l.combine(op, cur, rhs), t.rep, n)
	}
	if asValue && !v.pure {
		tmp := l.scope.Fresh("v")
		pre = append(pre, at(l, assignStmt(ident(tmp), token.DEFINE, l.typed(v, t.rep, n)), n))
		v = value{x: ident(tmp), rep: t.rep, pure: true}
	}
	stmts := append(pre, at(l, t.store(l.typed(v, t.rep, n)), n))
	if adds {
		stmts = append(stmts, at(l, orderAdd(t.object, added), n))
		if len(pre) == 0 {
			// No temporary to keep in a block of its own.
			return stmts, value{x: t.lhs(), rep: t.rep}
		}
	}
	return l.propertyResult(n, t, stmts, asValue)
}

// propertyResult returns the statements of an assignment to the property
// target t, in a block of their own if they declare a temporary and the
// assignment is a statement, and the assignment's value: the field.
func (l *lowerer) propertyResult(n *tsast.Node, t *target, stmts []ast.Stmt, asValue bool) ([]ast.Stmt, value) {
	if len(stmts) > 1 && !asValue {
		stmts = []ast.Stmt{at(l, &ast.BlockStmt{List: stmts}, n)}
	}
	return stmts, value{x: t.lhs(), rep: t.rep}
}

// combine returns cur op rhs for a compound assignment operator op: string
// concatenation for += on a string, else arithmetic (bitwise operators
// included).
func (l *lowerer) combine(op tsast.Kind, cur value, rhs *tsast.Node) value {
	if cur.stale != nil {
		return l.staleCombine(op, cur, rhs)
	}
	switch cur.rep.Kind() {
	case typemap.KindString:
		if op != tsast.KindPlusEqualsToken {
			break
		}
		return l.concatValues(&cur, l.concatParts(rhs, nil))
	case typemap.KindFloat64:
		return l.arith(op, cur, l.operandOf(op, rhs))
	}
	l.internal(rhs, "the operator %v on a value of representation %s", op, cur.rep)
	return bad(cur.rep)
}

// incStmts lowers ++ or -- used as a statement: x++ for a number variable,
// else a store of the value plus or minus one.
func (l *lowerer) incStmts(n *tsast.Node) []ast.Stmt {
	stmts, _ := l.inc(n, false)
	return stmts
}

// incExpr lowers ++ or -- used as a value: the new value for the prefix
// forms, the old one for the postfix forms.
func (l *lowerer) incExpr(n *tsast.Node) value {
	defer l.enter()()
	stmts, result := l.inc(n, true)
	ret := at(l, &ast.ReturnStmt{Results: []ast.Expr{result.x}}, n)
	return value{x: iife(ident("float64"), append(stmts, ret)...), rep: typemap.Float64}
}

// inc lowers ++ or -- to statements. With asValue, it also returns the
// expression's value (the old value for x++ and x--, the new one for ++x and
// --x), which the statements leave in a variable.
func (l *lowerer) inc(n *tsast.Node, asValue bool) ([]ast.Stmt, value) {
	op, operand := unaryOperator(n), skipParens(operandOf(n))
	postfix := n.Kind == tsast.KindPostfixUnaryExpression
	tok, arith := token.INC, tsast.KindPlusToken
	if op == tsast.KindMinusMinusToken {
		tok, arith = token.DEC, tsast.KindMinusToken
	}

	var (
		t     *target
		stmts []ast.Stmt
		ok    bool
	)
	switch operand.Kind {
	case tsast.KindIdentifier:
		t, ok = l.variableTarget(operand)
	case tsast.KindElementAccessExpression:
		t, stmts, ok = l.elementTarget(operand, nil)
	case tsast.KindPropertyAccessExpression:
		if info, mem, static, isClass := l.classMember(operand); isClass && !static && mem.IsAccessor() {
			return l.accessorInc(n, operand, l.classAccessor(info, mem), asValue)
		}
		if acc, ok := l.ifaceAccessor(operand); ok {
			return l.accessorInc(n, operand, acc, asValue)
		}
		t, stmts, ok = l.propertyTarget(operand, nil)
	default:
		l.internal(operand, "incrementing %s", describeKind(operand))
	}
	if !ok {
		return nil, bad(typemap.Float64)
	}

	if !t.isElement() && t.rep.Kind() == typemap.KindFloat64 && t.tdz == "" {
		result := value{x: t.lhs(), rep: typemap.Float64}
		if asValue && postfix {
			old := l.scope.Fresh("old")
			stmts = append(stmts, at(l, assignStmt(ident(old), token.DEFINE, t.lhs()), n))
			result = value{x: ident(old), rep: typemap.Float64}
		}
		stmts = append(stmts, at(l, &ast.IncDecStmt{X: t.lhs(), Tok: tok}, n))
		if !asValue && len(stmts) > 1 {
			stmts = []ast.Stmt{at(l, &ast.BlockStmt{List: stmts}, n)}
		}
		return stmts, result
	}

	// Any other target: load, add or subtract one, store.
	cur := l.numeric(l.load(t), operand)
	var result value
	if asValue && postfix {
		old := l.scope.Fresh("old")
		stmts = append(stmts, at(l, assignStmt(ident(old), token.DEFINE, cur.x), n))
		cur = value{x: ident(old), rep: typemap.Float64}
		result = cur
	}
	one := value{x: &ast.BasicLit{Kind: token.INT, Value: "1"}, rep: typemap.Float64, k: newNumConst(1), pure: true}
	next := l.arith(arith, cur, one)
	if asValue && !postfix {
		nv := l.scope.Fresh("next")
		stmts = append(stmts, at(l, assignStmt(ident(nv), token.DEFINE, next.x), n))
		next = value{x: ident(nv), rep: typemap.Float64}
		result = next
	}
	stmts = append(stmts, at(l, t.store(l.convert(next, t.rep, n).x), n))
	if !asValue && len(stmts) > 1 {
		stmts = []ast.Stmt{at(l, &ast.BlockStmt{List: stmts}, n)}
	}
	return stmts, result
}

// operandOf returns the operand of a prefix or postfix expression.
func operandOf(e *tsast.Node) *tsast.Node {
	if e.Kind == tsast.KindPrefixUnaryExpression {
		return e.AsPrefixUnaryExpression().Operand
	}
	return e.AsPostfixUnaryExpression().Operand
}
