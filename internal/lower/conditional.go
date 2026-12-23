package lower

import (
	"go/ast"
	"go/token"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// The conditional operator (c ? a : b) and nullish coalescing (a ?? b,
// x ??= y).
//
// Go has no conditional expression. A conditional is lowered into if
// statements that deliver the value of the chosen branch to a sink, so that
// only that branch is evaluated. Where the conditional is a whole statement,
// the whole value of a declaration or assignment, or the returned value, the
// if statements take its place:
//
//	c ? f() : g();          if c { f() } else { g() }
//	const x = c ? a : b;    var x T; if c { x = a } else { x = b }
//	x = c ? a : b;          if c { x = a } else { x = b }
//	return c ? a : b;       if c { return a }; return b
//
// Anywhere else it is an immediately invoked function literal that returns
// the value, which Go evaluates in order with the other calls of the
// expression around it (see lowerer.operands):
//
//	f(c ? a : b)            f(func() T { if c { return a }; return b }())
//
// A nested conditional in a branch extends the chain (else if, or another
// if before the final return). Each branch is converted to the sink's
// representation per Rule 0 of WSL-A-0003: c ? 1 : undefined assigned to a
// number | undefined becomes rt.Some[float64](1) and rt.None[float64]().
// The condition is lowered by cond.
//
// a ?? b takes a's value unless it is null or undefined, and evaluates b
// only then:
//
//	a.ValueOr(0)                                        (an rt.Opt or rt.Nullish and a literal)
//	func() T { if v, ok := a.Get(); ok { return v }; return b }()
//	func() T { if v := a; v != nil { return v }; return b }()   (a reference)
//
// x ??= y assigns x only if it is null or undefined:
// if !x.IsSome() { x = rt.Some(y) }, or if !x.IsPresent() for an rt.Nullish.

// sinkKind says what happens to the value of a lowered expression.
type sinkKind int

const (
	// sinkReturn returns the value from the function being lowered.
	sinkReturn sinkKind = iota
	// sinkStore assigns the value to a variable.
	sinkStore
	// sinkDiscard evaluates the expression for its effects only.
	sinkDiscard
)

// sink is where deliver puts the value of an expression.
type sink struct {
	kind sinkKind
	// rep is the representation of the returned value or of the variable.
	rep typemap.Rep
	// name is the Go name of the variable, for sinkStore.
	name string
	// fresh, if not nil, becomes the least value.fresh of the values
	// returned, null and undefined left out: that of the whole expression.
	fresh *int
}

// branches reports whether e, in parentheses or not, is an expression that
// deliver lowers into if statements: a conditional, or a '&&' or '||' that
// returns an operand (see logical.go).
func (l *lowerer) branches(e *tsast.Node) bool {
	c := skipParens(e)
	return c.Kind == tsast.KindConditionalExpression || l.isValueLogical(c) || isChainTop(c) && !l.chains[c] && l.staleRef(c) == nil
}

// deliver lowers the expression e into statements that deliver its value to
// s. A conditional (and a conditional in its branches) becomes an if
// statement whose branches deliver their own values; so does a '&&' or '||'
// that returns an operand (see deliverLogical).
func (l *lowerer) deliver(e *tsast.Node, s sink) []ast.Stmt {
	c := skipParens(e)
	if c.Kind == tsast.KindConditionalExpression {
		ce := c.AsConditionalExpression()
		stmt := &ast.IfStmt{Cond: l.cond(ce.Condition), Body: &ast.BlockStmt{List: l.deliver(ce.WhenTrue, s)}}
		return l.ifElse(stmt, l.deliver(ce.WhenFalse, s), s, c)
	}
	if l.isValueLogical(c) {
		return l.deliverLogical(c, s)
	}
	if isChainTop(c) && !l.chains[c] && (s.kind == sinkDiscard || l.staleRef(c) == nil) {
		return l.deliverOptionalChain(c, s)
	}
	switch s.kind {
	case sinkReturn, sinkStore:
		return l.deliverValue(l.open(e), s, e)
	}
	return l.exprStmt(e)
}

// deliverValue returns the statements that deliver v, the lowered value of
// e, to s.
//
// A call that never returns delivers nothing: it is a statement, followed,
// where the sink returns, by the panic Go requires (see neverStmts).
func (l *lowerer) deliverValue(v value, s sink, e *tsast.Node) []ast.Stmt {
	switch {
	case v.never && s.kind == sinkReturn:
		return l.neverStmts(v, e)
	case v.never:
		return []ast.Stmt{l.neverStmt(v, e)}
	}
	switch s.kind {
	case sinkReturn:
		if s.fresh != nil && !isAbsentRep(v.rep) {
			*s.fresh = min(*s.fresh, v.fresh)
		}
		v = l.convert(v, s.rep, e)
		return []ast.Stmt{at(l, &ast.ReturnStmt{Results: []ast.Expr{v.x}}, e)}
	case sinkStore:
		v = l.convert(v, s.rep, e)
		if id, ok := v.x.(*ast.Ident); ok && id.Name == s.name {
			return nil // x = x does nothing (and go vet reports it)
		}
		return []ast.Stmt{at(l, assignStmt(ident(s.name), token.ASSIGN, v.x), e)}
	}
	if v.pure {
		return nil
	}
	return l.discard(v, e)
}

// ifElse completes the if statement stmt, whose body delivers one value to
// s, with els, the statements that deliver the other: after it for a return
// (the body returns), else as its else branch, an else-if chain if els is
// one if statement.
func (l *lowerer) ifElse(stmt *ast.IfStmt, els []ast.Stmt, s sink, n *tsast.Node) []ast.Stmt {
	if s.kind == sinkReturn {
		// The then branch returns: the else branch follows the if.
		return append([]ast.Stmt{at(l, stmt, n)}, els...)
	}
	if len(els) == 1 {
		if elif, ok := els[0].(*ast.IfStmt); ok {
			stmt.Else = elif
			return []ast.Stmt{at(l, stmt, n)}
		}
	}
	if len(els) > 0 {
		stmt.Else = &ast.BlockStmt{List: els}
	}
	return []ast.Stmt{at(l, stmt, n)}
}

// conditional lowers a conditional expression, or a '&&' or '||' that
// returns an operand, used as a value, to an immediately invoked function
// literal (see deliver).
func (l *lowerer) conditional(n *tsast.Node) value {
	rep := l.slotRep(n)
	defer l.enter()()
	if rep.Kind() == typemap.KindVoid {
		return value{x: iife(nil, l.deliver(n, sink{kind: sinkDiscard})...), rep: rep}
	}
	fresh := maxFresh
	stmts := l.deliver(n, sink{kind: sinkReturn, rep: rep, fresh: &fresh})
	return value{x: iife(l.goType(rep, n), stmts...), rep: rep, fresh: fresh}
}

// slotRep returns the representation in which a conditional or '??' used as
// a value returns its value: that of the type the expression is written for
// (its contextual type, such as the declared type of the variable it
// initializes or the parameter type of the function it is passed to), if it
// has one, because the branches are lowered for that type too (an empty
// array literal, an arrow function); else that of the expression's own type.
// The left operand of '??' or '||' always uses its own type: the checker
// gives it the contextual type of the whole expression, but its value is
// tested before it becomes the result, and may be null or undefined where
// that type has no absent value (a ?? b ?? 0 returned as a number).
func (l *lowerer) slotRep(n *tsast.Node) typemap.Rep {
	if ctx := l.c.ContextualType(n); !ctx.IsZero() && !isDefaulted(n) {
		if r, err := l.m.Result(ctx); err == nil && l.tupleContextFits(n, r, ctx) {
			return r
		}
	}
	r, err := l.m.Result(l.typeAt(n))
	if err != nil {
		l.internal(n, "%v", err)
		return typemap.Float64
	}
	return r
}

// isDefaulted reports whether n, in parentheses or not, is the left operand
// of a '??' or '||'.
func isDefaulted(n *tsast.Node) bool {
	p := n.Parent
	for p != nil && p.Kind == tsast.KindParenthesizedExpression {
		n, p = p, p.Parent
	}
	if p == nil || p.Kind != tsast.KindBinaryExpression {
		return false
	}
	b := p.AsBinaryExpression()
	op := b.OperatorToken.Kind
	return b.Left == n && (op == tsast.KindQuestionQuestionToken || op == tsast.KindBarBarToken)
}

// isLiteral reports whether e is a number, string or boolean literal (or a
// negated number literal): a right operand of '??' that may be evaluated
// whether it is needed or not.
func isLiteral(e *tsast.Node) bool {
	e = skipParens(e)
	switch e.Kind {
	case tsast.KindNumericLiteral, tsast.KindStringLiteral, tsast.KindNoSubstitutionTemplateLiteral,
		tsast.KindTrueKeyword, tsast.KindFalseKeyword:
		return true
	case tsast.KindPrefixUnaryExpression:
		u := e.AsPrefixUnaryExpression()
		return u.Operator == tsast.KindMinusToken && skipParens(u.Operand).Kind == tsast.KindNumericLiteral
	}
	return false
}

// nullish lowers a ?? b used as a value (see the top of this file).
func (l *lowerer) nullish(n *tsast.Node) value {
	b := n.AsBinaryExpression()
	if l.staleRef(b.Left) != nil && !l.holds(l.slotRep(n), b.Right) {
		// The checker takes the left operand to be present and leaves the
		// type of the right one out: k ?? "x" is a number.
		return l.slot(b.Left, l.slotRep(n))
	}
	if isLiteral(b.Right) {
		own := l.valueRepOf(l.typeAt(n), n)
		left := l.open(b.Left)
		if left.stale.without() == nil && (left.rep.Kind() == typemap.KindOpt || left.rep.Kind() == typemap.KindNullish) && left.rep.Elem().Equal(own) {
			right := l.slot(b.Right, own)
			return value{x: methodCall(left.x, "ValueOr", right.x), rep: own}
		}
		return l.nullishFunc(n, left)
	}
	return l.nullishFunc(n, l.open(b.Left))
}

// nullishFunc lowers a ?? b, whose left operand is lowered already, to an
// immediately invoked function literal.
func (l *lowerer) nullishFunc(n *tsast.Node, left value) value {
	b := n.AsBinaryExpression()
	if left.x == nil {
		// The literal undefined or null: the value is the right operand's.
		return l.expr(b.Right)
	}
	rep := l.slotRep(n)
	defer l.enter()()
	stale := left.stale.without()
	v := l.scope.Fresh("v")
	var test *ast.IfStmt
	switch {
	case left.rep.Kind() == typemap.KindOpt || left.rep.Kind() == typemap.KindNullish:
		ok := l.scope.Fresh("ok")
		get := &ast.AssignStmt{Lhs: []ast.Expr{ident(v), ident(ok)}, Tok: token.DEFINE, Rhs: []ast.Expr{methodCall(left.x, "Get")}}
		test = &ast.IfStmt{Init: get, Cond: ident(ok)}
		left = value{x: ident(v), rep: left.rep.Elem(), pure: true, fresh: left.fresh}
	case left.rep.IsReference():
		test = &ast.IfStmt{Init: assignStmt(ident(v), token.DEFINE, left.x), Cond: binary(ident(v), token.NEQ, ident("nil"))}
		left = value{x: ident(v), rep: left.rep, pure: true, fresh: left.fresh}
	case isMixed(left.rep):
		test = &ast.IfStmt{Init: assignStmt(ident(v), token.DEFINE, left.x), Cond: unary(token.NOT, rtCall("IsNullish", ident(v)))}
		left = value{x: ident(v), rep: left.rep, pure: true}
	default:
		l.internal(b.Left, "'??' on a value of representation %s", left.rep)
		return bad(rep)
	}
	left.stale = stale
	fresh := left.fresh
	present := l.convert(left, rep, b.Left)
	test.Body = &ast.BlockStmt{List: []ast.Stmt{at(l, &ast.ReturnStmt{Results: []ast.Expr{present.x}}, b.Left)}}
	body := append([]ast.Stmt{at(l, test, n)}, l.deliverValue(l.open(b.Right), sink{kind: sinkReturn, rep: rep, fresh: &fresh}, b.Right)...)
	return value{x: iife(l.goType(rep, n), body...), rep: rep, fresh: fresh}
}

// nullishStmts lowers a ?? b used as a statement: if a is null or undefined
// { b }.
func (l *lowerer) nullishStmts(n *tsast.Node) []ast.Stmt {
	b := n.AsBinaryExpression()
	left := l.raw(b.Left)
	if left.x == nil {
		return l.exprStmt(b.Right)
	}
	test := l.isAbsent(left, typemap.Null, true, token.EQL, b.Left)
	body := l.exprStmt(b.Right)
	if len(body) == 0 {
		return l.discard(left, b.Left)
	}
	return []ast.Stmt{at(l, &ast.IfStmt{Cond: test.x, Body: &ast.BlockStmt{List: body}}, n)}
}

// nullishAssign lowers x ??= y, where x is a variable: if x is null or
// undefined, x = y (assigned branch by branch if y is a conditional). It also returns
// the value, which is x's afterwards.
func (l *lowerer) nullishAssign(n *tsast.Node) ([]ast.Stmt, value) {
	b := n.AsBinaryExpression()
	t, ok := l.variableTarget(skipParens(b.Left))
	if !ok {
		return nil, bad(typemap.Float64)
	}
	cur := value{x: ident(t.name), rep: t.rep, pure: true}
	if t.tdz != "" {
		cur = value{x: tdzCheck(cur.x, t.tdz, t.node), rep: t.rep}
	}
	test := l.isAbsent(cur, typemap.Null, true, token.EQL, b.Left)
	body := l.deliver(b.Right, sink{kind: sinkStore, rep: t.rep, name: t.name})
	stmt := &ast.IfStmt{Cond: test.x, Body: &ast.BlockStmt{List: body}}
	return []ast.Stmt{at(l, stmt, n)}, value{x: ident(t.name), rep: t.rep}
}
