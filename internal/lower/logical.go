package lower

import (
	"go/ast"
	"go/token"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Truthiness, '!', '&&' and '||'.
//
// A condition (of an if, a loop or '?:') and the operand of '!' may be a
// number, a string, a boolean, or one of these that may be null or undefined
// (an rt.Opt or rt.Nullish), or an array or function that may be null or
// undefined (nil, or an rt.Nullish). They lower to JavaScript's truthiness
// test, inline where the value is a Go variable:
//
//	n            n != 0 && n == n          (false for 0, -0 and NaN)
//	f()          rt.Truthy(f())            (a number evaluated once)
//	s            s != ""
//	o            o.ValueOr("") != ""       (an rt.Opt: absent, or present
//	             o.ValueOr(false)           and truthy; undefined and the
//	             rt.Truthy(o.ValueOr(0))    zero value are both falsy)
//	xs           xs != nil                 (an array that may be null or undefined)
//	n            n.ValueOr(…)              (an rt.Nullish of a primitive, as an rt.Opt)
//	ys           ys.IsPresent()            (an rt.Nullish of an array or function)
//
// A boolean is its own test, so a boolean condition lowers exactly as
// before. '!' negates the test: !n is n == 0 || n != n, !s is s == "".
//
// In a condition, a && b and a || b are Go's && and || over the tests of
// their operands, whatever the operands' types: only the truthiness of the
// result is used, and JavaScript evaluates b exactly when Go does.
//
// Used as a value, a && b and a || b return an operand, as in JavaScript.
// Between booleans that is Go's && and ||. Otherwise the expression lowers
// as a conditional does (see deliver): if statements in place of the
// statement where it is a whole statement, initializer, assigned value or
// returned value, and an immediately invoked function literal elsewhere.
// The left operand is evaluated once, into a temporary unless it is a
// variable, and returned if it decides the result:
//
//	const name = arg || "anon";    var name string
//	                               if arg != "" { name = arg } else { name = "anon" }
//	return f() || "anon";          if v := f(); v != "" { return v }; return "anon"
//	g(o || 0)                      g(func() float64 {
//	                                   if v, ok := o.Get(); ok && v != 0 && v == v { return v }
//	                                   return 0
//	                               }())
//	n && h();                      if n != 0 && n == n { h() }
//
// Each operand is converted to the representation of the expression's type
// (Rule 0 of WSL-A-0003): o || 0, with o a number | undefined, is a number,
// so o's value is unwrapped where it is truthy, and therefore present.

// isLogical reports whether n is a '&&' or '||' expression.
func isLogical(n *tsast.Node) bool {
	if n.Kind != tsast.KindBinaryExpression {
		return false
	}
	op := n.AsBinaryExpression().OperatorToken.Kind
	return op == tsast.KindAmpersandAmpersandToken || op == tsast.KindBarBarToken
}

// isValueLogical reports whether n is a '&&' or '||' that lowers, as a
// value, to the operand it returns rather than to Go's && or ||: one whose
// operands are not both booleans.
func (l *lowerer) isValueLogical(n *tsast.Node) bool {
	if !isLogical(n) {
		return false
	}
	b := n.AsBinaryExpression()
	return !l.isBool(b.Left) || !l.isBool(b.Right)
}

// isBool reports whether the expression e has a boolean type (one that maps
// to Go's bool).
func (l *lowerer) isBool(e *tsast.Node) bool {
	if l.staleRef(e) != nil {
		return false // it may be undefined, or anything else
	}
	r, err := l.m.ValueOf(l.typeAt(e))
	return err == nil && r.Kind() == typemap.KindBool
}

// cond lowers a condition, or the operand of '!', to a Go bool: the
// truthiness of its value, with '&&' and '||' as Go's operators over the
// truthiness of their operands.
func (l *lowerer) cond(e *tsast.Node) ast.Expr {
	if c := skipParens(e); isLogical(c) {
		b := c.AsBinaryExpression()
		tok := token.LAND
		if b.OperatorToken.Kind == tsast.KindBarBarToken {
			tok = token.LOR
		}
		return binary(l.cond(b.Left), tok, l.cond(b.Right))
	}
	return l.truthy(l.exprOrMissing(e), e, false)
}

// truthy returns the Go bool expression that tests v, the lowered value of
// e, for truthiness, or with negate for falsiness (see the top of this
// file). Constants are tested at compile time. v's expression is evaluated
// exactly once, unless it is a variable.
func (l *lowerer) truthy(v value, e *tsast.Node, negate bool) ast.Expr {
	not := func(x ast.Expr) ast.Expr {
		if negate {
			return unary(token.NOT, x)
		}
		return x
	}
	eq, and := token.NEQ, token.LAND
	if negate {
		eq, and = token.EQL, token.LOR
	}
	switch v.rep.Kind() {
	case typemap.KindBool:
		return not(v.x)
	case typemap.KindString:
		if lit, ok := v.x.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			return ident(boolName((lit.Value != `""`) != negate))
		}
		return binary(v.x, eq, strLit(""))
	case typemap.KindFloat64:
		switch {
		case v.k != nil:
			return ident(boolName((v.k.v != 0 && v.k.v == v.k.v) != negate))
		case v.pure && isIdent(v.x):
			// n != 0 && n == n, or n == 0 || n != n.
			ne := token.NEQ
			if negate {
				ne = token.EQL
			}
			return binary(binary(v.x, ne, intLit(0)), and, binary(v.x, oppositeEq(ne), v.x))
		}
		return not(rtCall("Truthy", v.x))
	case typemap.KindOpt, typemap.KindNullish:
		switch v.rep.Elem().Kind() {
		case typemap.KindString:
			return binary(methodCall(v.x, "ValueOr", strLit("")), eq, strLit(""))
		case typemap.KindBool:
			return not(methodCall(v.x, "ValueOr", ident("false")))
		case typemap.KindFloat64:
			return not(rtCall("Truthy", methodCall(v.x, "ValueOr", intLit(0))))
		case typemap.KindArray, typemap.KindFunc, typemap.KindError, typemap.KindStruct, typemap.KindClass, typemap.KindIface, typemap.KindUnion, typemap.KindTuple, typemap.KindMap, typemap.KindSet, typemap.KindDict:
			return not(methodCall(v.x, "IsPresent"))
		}
	case typemap.KindArray, typemap.KindFunc, typemap.KindError, typemap.KindStruct, typemap.KindClass, typemap.KindIface, typemap.KindUnion, typemap.KindTuple, typemap.KindMap, typemap.KindSet, typemap.KindDict:
		return binary(v.x, eq, ident("nil"))
	case typemap.KindUndefined, typemap.KindNull, typemap.KindNullOrUndefined:
		return ident(boolName(negate))
	case typemap.KindMixed:
		return not(rtCall("TruthyAny", v.x))
	}
	l.internal(e, "testing the truthiness of a value of representation %s", v.rep)
	return ident("false")
}

// oppositeEq returns != for == and == for !=.
func oppositeEq(tok token.Token) token.Token {
	if tok == token.EQL {
		return token.NEQ
	}
	return token.EQL
}

// deliverLogical lowers n, a '&&' or '||' that returns an operand (see
// isValueLogical), into an if statement that delivers its value to s: the
// left operand if it decides the result (it is truthy for '||', falsy for
// '&&'), else the right operand, which is evaluated only then.
//
// A chain of one operator, a || b || c, which is (a || b) || c, delivers
// the operands in turn, as a || (b || c), which has the same value: an
// else-if chain rather than nested function literals.
func (l *lowerer) deliverLogical(n *tsast.Node, s sink) []ast.Stmt {
	op := n.AsBinaryExpression().OperatorToken.Kind
	var operands []*tsast.Node
	var collect func(e *tsast.Node)
	collect = func(e *tsast.Node) {
		c := skipParens(e)
		if l.isValueLogical(c) && c.AsBinaryExpression().OperatorToken.Kind == op {
			collect(c.AsBinaryExpression().Left)
			operands = append(operands, c.AsBinaryExpression().Right)
			return
		}
		operands = append(operands, e)
	}
	collect(n)
	return l.deliverChain(n, op == tsast.KindBarBarToken, operands, s)
}

// deliverChain delivers to s the value of operands joined with '||' (or, if
// not or, '&&'), n being the whole expression.
func (l *lowerer) deliverChain(n *tsast.Node, or bool, operands []*tsast.Node, s sink) []ast.Stmt {
	if len(operands) == 1 {
		return l.deliver(operands[0], s)
	}
	first := operands[0]
	// right delivers the rest of the chain, which is evaluated only if the
	// first operand does not decide.
	right := func() []ast.Stmt { return l.deliverChain(n, or, operands[1:], s) }
	left := l.open(first)
	falsy := left.stale // the values that left may have where it is falsy
	if or {
		left.stale = left.stale.without()
	}
	if left.x == nil {
		// The literal undefined or null: falsy.
		if or {
			return right()
		}
		return l.deliverValue(left, s, first)
	}
	orig := left
	if simple(left) {
		// A literal decides at compile time.
		if id, ok := l.truthy(left, first, false).(*ast.Ident); ok && (id.Name == "true" || id.Name == "false") {
			if (id.Name == "true") == or {
				return l.deliverValue(left, s, first)
			}
			return right()
		}
	}

	stmt := &ast.IfStmt{}
	// The left operand's value where it decides the result.
	decided := left
	if or && (left.rep.Kind() == typemap.KindOpt || left.rep.Kind() == typemap.KindNullish) && s.kind != sinkDiscard && !s.rep.Equal(left.rep) {
		// The result is the value held: if v, ok := o.Get(); ok && <v is
		// truthy> { deliver v }.
		v, ok := l.scope.Fresh("v"), l.scope.Fresh("ok")
		stmt.Init = &ast.AssignStmt{Lhs: []ast.Expr{ident(v), ident(ok)}, Tok: token.DEFINE, Rhs: []ast.Expr{methodCall(left.x, "Get")}}
		decided = value{x: ident(v), rep: left.rep.Elem(), pure: true, stale: left.stale}
		stmt.Cond = binary(ident(ok), token.LAND, l.truthy(decided, first, false))
		then := l.deliverValue(decided, s, first)
		stmt.Body = &ast.BlockStmt{List: then}
		return l.ifElse(stmt, right(), s, n)
	}
	if !simple(left) {
		// Evaluate the left operand once: if v := a; <v is truthy>.
		v := l.scope.Fresh("v")
		stmt.Init = assignStmt(ident(v), token.DEFINE, l.typed(left, left.rep, first))
		left = value{x: ident(v), rep: left.rep, pure: true, stale: left.stale}
		decided = left
	}
	if !or && falsy != nil && s.kind != sinkDiscard && present(left.rep).IsReference() {
		// A falsy object: null or undefined, which the result may not hold.
		decided = l.staleAbsent(left, s.rep, first)
	} else if !or && left.rep.IsReference() && !s.rep.IsZero() && !s.rep.IsReference() {
		// A falsy array or function is its absent value (nil): null or
		// undefined.
		absent := left.rep.Absent()
		if absent.IsZero() {
			absent = typemap.Undefined
		}
		decided = value{rep: absent, pure: true}
	} else if !or && left.rep.Kind() == typemap.KindNullish && left.rep.Elem().IsReference() && s.rep.Kind() == typemap.KindNullish && !s.rep.Equal(left.rep) {
		// A falsy array or function that may be null or undefined is
		// whichever it is: rt.AbsentAs[U](v).
		decided = value{x: rtGenericCall("AbsentAs", l.goType(s.rep.Elem(), first), left.x), rep: s.rep, pure: true}
	}

	// then delivers the left operand where it decides (truthy for '||',
	// falsy for '&&'), els the rest of the chain. The test is for a truthy
	// left operand, so for '&&' the branches swap.
	then, els := l.deliverValue(decided, s, first), right()
	negate := false
	if !or {
		if stmt.Init != nil && s.kind == sinkReturn {
			// The return of els follows the if, outside the scope of v:
			// if v := a; <v is falsy> { return v }; return b.
			negate = true
		} else {
			then, els = els, then
		}
	}
	switch {
	case len(then) == 0 && len(els) == 0:
		// Neither branch does anything: evaluate the left operand.
		return l.deliverValue(orig, sink{kind: sinkDiscard}, first)
	case len(then) == 0:
		// if <the opposite test> { … } rather than an empty then branch.
		negate, then, els = !negate, els, nil
	}
	stmt.Cond = l.truthy(left, first, negate)
	stmt.Body = &ast.BlockStmt{List: then}
	return l.ifElse(stmt, els, s, n)
}

// simple reports whether v may be evaluated more than once: it has no
// effects and is a variable or a literal.
func simple(v value) bool {
	if !v.pure {
		return false
	}
	switch x := v.x.(type) {
	case *ast.Ident:
		return true
	case *ast.BasicLit:
		return x.Kind == token.STRING || v.k != nil
	}
	return v.k != nil
}
