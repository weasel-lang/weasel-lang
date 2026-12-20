package lower

import (
	"go/ast"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Errors and throw (WSL-T-0015) lower to the runtime of
// rtsrc/rt/exception.go:
//
//	throw e                  rt.Throw(e)
//	new Error("m")           rt.NewError("m")        (and rt.NewTypeError, rt.NewRangeError)
//	new Error(), (undefined) rt.NewError()
//	new Error(s), s?: string rt.NewError(s.ValueOr(""))
//	e.message, e.name        e.Message, e.Name
//	`${e}`, "x" + e          e.String()              (Error.prototype.toString)
//
// rt.Throw never returns, but Go does not know that: a function with a
// result whose end only throws gets the panic("unreachable") that Go
// requires (see implicitReturn), and a case clause that ends in a throw
// does not fall through (see completes).
//
// The try statement (WSL-T-0016) runs its blocks as function literals:
//
//	try { a } catch (e) { b } finally { c }   rt.Try(func() { a }, func(e any) { b }, func() { c })
//	try { a } catch { b }                     rt.Try(func() { a }, func(any) { b }, nil)
//	try { a } finally { c }                   rt.Try(func() { a }, nil, func() { c })
//	e instanceof TypeError                    rt.InstanceOfTypeError(e)
//	e.message, e narrowed to Error            rt.AsError(e).Message
//
// The catch binding, of type unknown, is Go any (WSL-A-0003); a binding that
// is never read is left out (func(any)). Where the checker has narrowed it
// to an error, Rule 0 converts it with rt.AsError (typemap.AssertError). No
// return, break or continue leaves a block (the subset rejects that until
// WSL-T-0017), so the function literals have no result, and a jump inside
// one targets a statement inside it.

// errorConstructors maps the error constructors to their runtime functions.
var errorConstructors = map[string]string{"Error": "NewError", "TypeError": "NewTypeError", "RangeError": "NewRangeError"}

// throwStmt lowers throw e to rt.Throw(e). A catch binding that is not
// narrowed, of type unknown, is rethrown as the Go any it is.
func (l *lowerer) throwStmt(n *tsast.Node) ast.Stmt {
	e := n.Expression()
	v := l.expr(e)
	if v.rep.Kind() != typemap.KindUnknown {
		v = l.convert(v, typemap.Error, e)
	}
	return &ast.ExprStmt{X: rtCall("Throw", v.x)}
}

// instanceOf lowers x instanceof C, C being Error, TypeError or RangeError,
// to rt.InstanceOfError(x), rt.InstanceOfTypeError(x) or
// rt.InstanceOfRangeError(x). x is a catch binding (Go any) or an error,
// which may be nil: an *rt.Error in an any, which the runtime's checks
// handle, nil included.
func (l *lowerer) instanceOf(n *tsast.Node) value {
	b := n.AsBinaryExpression()
	right := skipParens(b.Right)
	name, ok := "", false
	if tsast.IsIdentifier(right) {
		name, ok = typemap.ErrorName(l.c.SymbolAtLocation(right))
	}
	if !ok {
		l.internal(n, "unexpected right operand of 'instanceof'")
		return bad(typemap.Bool)
	}
	v := l.expr(b.Left)
	if k := v.rep.Kind(); k != typemap.KindUnknown && k != typemap.KindError {
		l.internal(b.Left, "'instanceof' on a value of representation %s", v.rep)
		return bad(typemap.Bool)
	}
	return value{x: rtCall("InstanceOf"+name, v.x), rep: typemap.Bool, pure: v.pure}
}

// tryStmt lowers a try statement to rt.Try(body, catch, finally), each block
// a function literal, nil for an absent clause.
func (l *lowerer) tryStmt(n *tsast.Node) ast.Stmt {
	t := n.AsTryStatement()
	block := func(b *tsast.Node, params *ast.FieldList) *ast.FuncLit {
		defer l.enter()()
		return &ast.FuncLit{Type: &ast.FuncType{Params: params}, Body: &ast.BlockStmt{List: l.block(b.AsBlock().Statements.Nodes, false)}}
	}
	var catch, finally ast.Expr = ident("nil"), ident("nil")
	if c := t.CatchClause; c != nil {
		catch = l.catchClause(c)
	}
	if f := t.FinallyBlock; f != nil {
		finally = block(f, &ast.FieldList{})
	}
	return &ast.ExprStmt{X: rtCall("Try", block(t.TryBlock, &ast.FieldList{}), catch, finally)}
}

// catchClause lowers a catch clause to func(e any) { … }, or func(any) { … }
// when there is no binding or the block never reads it.
func (l *lowerer) catchClause(n *tsast.Node) *ast.FuncLit {
	c := n.AsCatchClause()
	defer l.enter()()
	param := &ast.Field{Type: ident("any")}
	if d := c.VariableDeclaration; d != nil {
		if sym := l.a.symbolOf(d); l.a.reads[sym] > 0 {
			param.Names = []*ast.Ident{ident(l.declare(d, false))}
		}
	}
	body := l.block(c.Block.AsBlock().Statements.Nodes, false)
	return &ast.FuncLit{Type: &ast.FuncType{Params: &ast.FieldList{List: []*ast.Field{param}}}, Body: &ast.BlockStmt{List: body}}
}

// newError lowers new Error(message), new TypeError(message) or
// new RangeError(message), the one 'new' of the subset. A message that is
// undefined is no message, as in JavaScript: rt.NewError() for the literal
// undefined, and the empty string, which an absent message reads as, for a
// string that may be undefined.
func (l *lowerer) newError(n *tsast.Node) value {
	callee := skipParens(n.Expression())
	name, ok := "", false
	if tsast.IsIdentifier(callee) {
		name, ok = typemap.ErrorName(l.c.SymbolAtLocation(callee))
	}
	if !ok {
		l.internal(n, "unexpected 'new' expression")
		return bad(typemap.Error)
	}
	fn := errorConstructors[name]
	args := n.Arguments()
	if len(args) == 0 {
		return value{x: rtCall(fn), rep: typemap.Error}
	}
	if len(args) > 1 {
		l.internal(n, "'new %s' with %d arguments", name, len(args))
		return bad(typemap.Error)
	}
	m := l.expr(args[0])
	switch {
	case m.rep.Kind() == typemap.KindString:
		return value{x: rtCall(fn, m.x), rep: typemap.Error}
	case m.rep.Kind() == typemap.KindUndefined && m.x == nil:
		return value{x: rtCall(fn), rep: typemap.Error}
	case m.rep.Kind() == typemap.KindOpt && m.rep.Elem().Kind() == typemap.KindString && m.rep.Absent().Kind() == typemap.KindUndefined:
		return value{x: rtCall(fn, methodCall(m.x, "ValueOr", strLit(""))), rep: typemap.Error}
	}
	l.internal(args[0], "a message of representation %s for 'new %s'", m.rep.Describe(), name)
	return bad(typemap.Error)
}

// errorMember lowers the member access n if it reads message or name of an
// error: e.Message or e.Name. It reports false for any other access.
func (l *lowerer) errorMember(n *tsast.Node) (value, bool) {
	field := map[string]string{"message": "Message", "name": "Name"}[n.Name().Text()]
	if field == "" {
		return value{}, false
	}
	r, err := l.m.ValueOf(l.c.TypeAtLocation(n.Expression()))
	if err != nil || r.Kind() != typemap.KindError {
		return value{}, false
	}
	v := l.convert(l.expr(n.Expression()), typemap.Error, n.Expression())
	return value{x: &ast.SelectorExpr{X: operand(v.x, precPrimary), Sel: ident(field)}, rep: typemap.String}, true
}

// neverStmt returns the statement that calls v, a call of a function that
// never returns (value.never), and records that it does not complete (see
// completes): a case clause that ends with it does not fall through, and a
// function with a result that ends with it gets the panic Go requires (see
// implicitReturn).
func (l *lowerer) neverStmt(v value, e *tsast.Node) ast.Stmt {
	s := at(l, &ast.ExprStmt{X: v.x}, e)
	l.noReturn[s] = true
	return s
}

// neverStmts returns the call v (see neverStmt) followed by
// panic("unreachable"), for a place where Go requires a terminating
// statement: in place of a return, or in a function literal that delivers a
// value.
func (l *lowerer) neverStmts(v value, e *tsast.Node) []ast.Stmt {
	return []ast.Stmt{l.neverStmt(v, e), at(l, &ast.ExprStmt{X: &ast.CallExpr{Fun: ident("panic"), Args: []ast.Expr{strLit("unreachable")}}}, e)}
}
