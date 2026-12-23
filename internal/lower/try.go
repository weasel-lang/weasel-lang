package lower

import (
	"go/ast"
	"go/token"
	"strconv"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// The try statement (WSL-T-0016, WSL-T-0017) runs its blocks as function
// literals. When no return, break or continue leaves the try or catch
// block, the literals have no result:
//
//	try { a } catch (e) { b } finally { c }   rt.Try(func() { a }, func(e any) { b }, func() { c })
//	try { a } catch { b }                     rt.Try(func() { a }, func(any) { b }, nil)
//	try { a } finally { c }                   rt.Try(func() { a }, nil, func() { c })
//	e instanceof TypeError                    rt.InstanceOfTypeError(e)
//	e.message, e narrowed to Error            rt.AsError(e).Message
//
// The catch binding, of type unknown, is Go any (WSL-A-0003); a binding that
// is never read is left out (func(any)). Where the checker has narrowed it
// to an error, Rule 0 converts it with rt.AsError (typemap.AssertError).
//
// A Go return, break, continue or goto cannot leave a function literal. So
// when one of the first two blocks has a return, break or continue whose
// target is outside the try statement (an exit), the blocks return an
// rt.Completion: rt.Normal at their end, and for each exit a code of its
// own, numbered from 1 per try statement in source order, after which
// rt.TryC runs the finally block and returns the code. The real jump comes
// after the call:
//
//	for (const x of xs) {                     for x := range xs.Values() {
//	    try {                                     if exit := rt.TryC(func() rt.Completion {
//	        if (x < 0) return x;                      if x < 0 {
//	        if (x === 0) continue;                        result = x
//	    } finally {                                       return 1
//	        log(x);                                   }
//	    }                                             if x == 0 {
//	}                                                     return 2
//	                                                  }
//	                                                  return rt.Normal
//	                                              }, nil, func() {
//	                                                  log(x)
//	                                              }); exit == 1 {
//	                                                  return result
//	                                              } else if exit == 2 {
//	                                                  continue
//	                                              }
//	                                          }
//
// The dispatch is an if chain rather than a switch, because a break in a Go
// switch would leave the switch instead of the loop or switch it targets.
// Since nothing that lowering adds between the try statement and the target
// is a Go loop or switch, an unlabelled break or continue in the dispatch
// targets the same statement as in JavaScript; a labelled one names the
// target's Go label, and a break of a labelled block is its goto (see
// labeledStmt). A returned value is evaluated before the finally block
// runs, as in JavaScript: it is assigned to a variable of the function's
// result type, declared before the outermost try statement that returns,
// and shared by the try statements nested in it. In a nested try statement,
// an exit that also leaves the enclosing try statement is that statement's
// exit in turn: the inner dispatch returns the outer code, and so on up to
// the outermost. A try statement that cannot complete normally has no
// condition on its last exit (or none at all for a single one), so that
// Go, go vet and completes see the end of the dispatch as unreachable. The
// subset rejects jumps out of a finally block (ESLint's no-unsafe-finally),
// so the finally block is always a func().

// tryExits collects the exits of the try statement whose try or catch block
// is being lowered: the returns, breaks and continues whose target is
// outside it.
type tryExits struct {
	// stmt is the try statement.
	stmt *tsast.Node
	// finally reports that its finally block is being lowered, which no
	// jump leaves (the subset rejects that).
	finally bool
	// exits are the exits, exits[i] with code i+1.
	exits []tryExit
}

// tryExit is one exit of a try statement.
type tryExit struct {
	// jump is the first return, break or continue that exits this way; the
	// others have the same kind and target.
	jump *tsast.Node
	// target is the loop, switch or labelled statement that the break or
	// continue targets; nil for a return.
	target *tsast.Node
}

// code returns the completion code of the exit by jump to target, adding the
// exit if it is new.
func (t *tryExits) code(jump, target *tsast.Node) int {
	for i, e := range t.exits {
		if e.jump.Kind == jump.Kind && e.target == target && labelled(e.jump) == labelled(jump) {
			return i + 1
		}
	}
	t.exits = append(t.exits, tryExit{jump: jump, target: target})
	return len(t.exits)
}

// labelled reports whether the return, break or continue n has a label.
func labelled(n *tsast.Node) bool {
	return n.Kind != tsast.KindReturnStatement && n.Label() != nil
}

// leaves reports whether a jump to target leaves the try statement: target
// encloses it, or is nil for a return.
func (t *tryExits) leaves(target *tsast.Node) bool {
	if target == nil {
		return true
	}
	for p := t.stmt.Parent; p != nil; p = p.Parent {
		if p == target {
			return true
		}
	}
	return false
}

// jumpTarget returns the statement that the break or continue n targets: the
// labelled statement it names, or the nearest enclosing loop (or switch, for
// break). It returns nil for a return.
func jumpTarget(n *tsast.Node) *tsast.Node {
	if n.Kind == tsast.KindReturnStatement {
		return nil
	}
	if n.Label() != nil {
		return labelTarget(n)
	}
	for p := n.Parent; p != nil; p = p.Parent {
		switch {
		case p.Kind == tsast.KindFunctionDeclaration, p.Kind == tsast.KindArrowFunction, p.Kind == tsast.KindSourceFile:
			return nil
		case isLoop(p), n.Kind == tsast.KindBreakStatement && p.Kind == tsast.KindSwitchStatement:
			return p
		}
	}
	return nil
}

// exitStmt lowers the jump n (a return, break or continue) to target (see
// jumpTarget): if it leaves the try statement whose block is being lowered,
// to return code, the code of the exit; otherwise to the Go jump itself,
// where a return returns the result variable, if the function has a result
// (see returnStmt for a return that does not leave a try statement).
func (l *lowerer) exitStmt(n, target *tsast.Node) ast.Stmt {
	if t := l.try; t != nil && t.leaves(target) {
		if t.finally {
			l.internal(n, "a jump out of a 'finally' block")
			return &ast.EmptyStmt{}
		}
		return &ast.ReturnStmt{Results: []ast.Expr{&ast.BasicLit{Kind: token.INT, Value: strconv.Itoa(t.code(n, target))}}}
	}
	if n.Kind != tsast.KindReturnStatement {
		return l.jump(n)
	}
	if l.fn.result.Kind() == typemap.KindVoid {
		return &ast.ReturnStmt{}
	}
	if l.fn.retVar == "" {
		l.internal(n, "a return out of a 'try' statement without a result variable")
		return &ast.EmptyStmt{}
	}
	return &ast.ReturnStmt{Results: []ast.Expr{ident(l.fn.retVar)}}
}

// returnFromTry lowers the return n out of a try or catch block: the value,
// if the function has a result, is assigned to the result variable (a
// returned conditional branch by branch, see deliver), and the block returns
// the exit's code (see exitStmt).
func (l *lowerer) returnFromTry(n *tsast.Node) []ast.Stmt {
	r := l.fn.result
	e := n.Expression()
	var out []ast.Stmt
	switch {
	case r.Kind() == typemap.KindVoid:
		if e != nil {
			out = l.exprStmt(e)
		}
	case l.fn.retVar == "":
		l.internal(n, "a return out of a 'try' statement without a result variable")
	case e == nil:
		v := l.convert(value{rep: typemap.Undefined, pure: true}, r, n)
		out = []ast.Stmt{at(l, assignStmt(ident(l.fn.retVar), token.ASSIGN, v.x), n)}
	case l.branches(e):
		out = l.deliver(e, sink{kind: sinkStore, rep: r, name: l.fn.retVar})
	default:
		v := l.open(e)
		if v.never {
			// return f(), f never returning: f() and the panic Go requires.
			return l.neverStmts(v, e)
		}
		out = l.deliverValue(v, sink{kind: sinkStore, rep: r, name: l.fn.retVar}, e)
	}
	return append(out, at(l, l.exitStmt(n, nil), n))
}

// hasReturn reports whether the try or catch block of the try statement n
// holds a return statement (outside nested functions).
func hasReturn(n *tsast.Node) bool {
	t := n.AsTryStatement()
	found := false
	visit := func(e *tsast.Node) bool {
		switch e.Kind {
		case tsast.KindFunctionDeclaration, tsast.KindArrowFunction:
			return false
		case tsast.KindReturnStatement:
			found = true
		}
		return !found
	}
	walkExpr(t.TryBlock, visit)
	if c := t.CatchClause; c != nil {
		walkExpr(c, visit)
	}
	return found
}

// tryStmt lowers a try statement (see the comment at the top of this file):
// to rt.Try(body, catch, finally) when no jump leaves its try or catch
// block, else to rt.TryC and the dispatch on its completion code.
func (l *lowerer) tryStmt(n *tsast.Node) []ast.Stmt {
	t := n.AsTryStatement()
	outer := l.try
	defer func() { l.try = outer }()

	// The variable for a returned value, declared before the outermost try
	// statement that returns a value.
	var before []ast.Stmt
	if r := l.fn.result; l.fn.retVar == "" && r.Kind() != typemap.KindVoid && hasReturn(n) {
		l.fn.retVar = l.scope.Fresh("result")
		defer func() {
			l.fn.retVar = ""
		}()
		before = []ast.Stmt{at(l, varDecl(l.fn.retVar, l.goType(r, n), nil), n)}
	}

	exits := &tryExits{stmt: n}
	l.try = exits
	block := func(b *tsast.Node) []ast.Stmt {
		defer l.enter()()
		return l.block(b.AsBlock().Statements.Nodes, false)
	}
	body := block(t.TryBlock)
	var catchParam *ast.Field
	var catch []ast.Stmt
	if c := t.CatchClause; c != nil {
		catchParam, catch = l.catchClause(c)
	}
	var finally []ast.Stmt
	if f := t.FinallyBlock; f != nil {
		l.try = &tryExits{stmt: n, finally: true}
		finally = block(f)
	}
	l.try = outer

	lit := func(params []*ast.Field, list []ast.Stmt, result ast.Expr) *ast.FuncLit {
		typ := &ast.FuncType{Params: &ast.FieldList{List: params}}
		if result != nil {
			typ.Results = &ast.FieldList{List: []*ast.Field{{Type: result}}}
		}
		return &ast.FuncLit{Type: typ, Body: &ast.BlockStmt{List: list}}
	}
	var finallyLit ast.Expr = ident("nil")
	if t.FinallyBlock != nil {
		finallyLit = lit(nil, finally, nil)
	}

	if len(exits.exits) == 0 {
		var catchLit ast.Expr = ident("nil")
		if catchParam != nil {
			catchLit = lit([]*ast.Field{catchParam}, catch, nil)
		}
		return []ast.Stmt{at(l, &ast.ExprStmt{X: rtCall("Try", lit(nil, body, nil), catchLit, finallyLit)}, n)}
	}

	// The completion form. A block that can complete returns rt.Normal at
	// its end; one that cannot but does not end in a terminating statement
	// (it throws) ends with the panic Go requires.
	completion := rtSel("Completion")
	normal := l.completesList(body) || catchParam != nil && l.completesList(catch)
	end := func(list []ast.Stmt, b *tsast.Node) []ast.Stmt {
		switch {
		case isTerminatingList(list):
			return list
		case l.completesList(list):
			return append(list, at(l, &ast.ReturnStmt{Results: []ast.Expr{rtSel("Normal")}}, b))
		}
		return append(list, at(l, &ast.ExprStmt{X: &ast.CallExpr{Fun: ident("panic"), Args: []ast.Expr{strLit("unreachable")}}}, b))
	}
	var catchLit ast.Expr = ident("nil")
	if catchParam != nil {
		catchLit = lit([]*ast.Field{catchParam}, end(catch, t.CatchClause), rtSel("Completion"))
	}
	call := rtCall("TryC", lit(nil, end(body, t.TryBlock), completion), catchLit, finallyLit)
	if t.FinallyBlock != nil && !l.completesList(finally) {
		// The finally block always throws: nothing after it runs.
		s := at(l, &ast.ExprStmt{X: call}, n)
		l.noReturn[s] = true
		return l.withResult(n, before, []ast.Stmt{s})
	}

	// The dispatch, lowered where the try statement is: each exit is the
	// real jump there, or an exit of the enclosing try statement.
	jumps := make([]ast.Stmt, len(exits.exits))
	for i, e := range exits.exits {
		jumps[i] = at(l, l.exitStmt(e.jump, e.target), e.jump)
	}
	codeIs := func(x ast.Expr, i int) ast.Expr {
		return binary(x, token.EQL, &ast.BasicLit{Kind: token.INT, Value: strconv.Itoa(i + 1)})
	}
	if len(jumps) == 1 {
		if !normal {
			return l.withResult(n, before, []ast.Stmt{at(l, &ast.ExprStmt{X: call}, n), jumps[0]})
		}
		return l.withResult(n, before, []ast.Stmt{at(l, &ast.IfStmt{Cond: codeIs(call, 0), Body: &ast.BlockStmt{List: jumps}}, n)})
	}
	// if exit := rt.TryC(…); exit == 1 { … } else if exit == 2 { … } …
	var chain ast.Stmt
	for i := len(jumps) - 1; i >= 0; i-- {
		body := &ast.BlockStmt{List: []ast.Stmt{jumps[i]}}
		switch {
		case chain == nil && !normal:
			chain = body
		default:
			s := &ast.IfStmt{Cond: codeIs(ident("exit"), i), Body: body}
			if chain != nil {
				s.Else = chain
			}
			chain = s
		}
	}
	first := chain.(*ast.IfStmt)
	first.Init = assignStmt(ident("exit"), token.DEFINE, call)
	return l.withResult(n, before, []ast.Stmt{at(l, first, n)})
}

// withResult returns stmts, the lowering of the try statement n, after
// decl, the declaration of the result variable if this statement declares
// it (see tryStmt). The declaration is left out if no block assigns the
// variable (a return was left out as unreachable code); if a block assigns
// it but the dispatch does not read it (a finally block always throws),
// _ = result uses it, as Go requires.
func (l *lowerer) withResult(n *tsast.Node, decl, stmts []ast.Stmt) []ast.Stmt {
	if len(decl) == 0 {
		return stmts
	}
	name := l.fn.retVar
	assigned, read := false, false
	var inspect func(n ast.Node, inLit bool)
	inspect = func(n ast.Node, inLit bool) {
		ast.Inspect(n, func(c ast.Node) bool {
			switch c := c.(type) {
			case *ast.FuncLit:
				if !inLit {
					inspect(c.Body, true)
					return false
				}
			case *ast.Ident:
				if c.Name == name {
					assigned = assigned || inLit
					read = read || !inLit
				}
			}
			return true
		})
	}
	for _, s := range stmts {
		inspect(s, false)
	}
	switch {
	case !assigned:
		return stmts
	case !read:
		decl = append(decl, at(l, blank(ident(name)), n))
	}
	return append(decl, stmts...)
}

// catchClause lowers a catch clause to the parameter and the body of its
// function literal: e any, or any when there is no binding or the block
// never reads it.
func (l *lowerer) catchClause(n *tsast.Node) (*ast.Field, []ast.Stmt) {
	c := n.AsCatchClause()
	defer l.enter()()
	param := &ast.Field{Type: ident("any")}
	if d := c.VariableDeclaration; d != nil {
		if sym := l.a.symbolOf(d); l.a.reads[sym] > 0 {
			param.Names = []*ast.Ident{ident(l.declare(d, false))}
		}
	}
	return param, l.block(c.Block.AsBlock().Statements.Nodes, false)
}
