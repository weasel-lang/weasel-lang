package lower

import (
	"go/ast"
	"go/token"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// declareBlock gives the names that the statements of one block declare
// (variables and function declarations, in source order) their Go names in
// the current scope, before any nested scope declares its own: the
// discipline of package names. topLevel says the block is the source file,
// whose exported declarations get exported Go names.
func (l *lowerer) declareBlock(stmts []*tsast.Node, topLevel bool) {
	for _, s := range stmts {
		exported := topLevel && tsast.HasSyntacticModifier(s, tsast.ModifierFlagsExport)
		switch s.Kind {
		case tsast.KindVariableStatement:
			for _, d := range declarations(s.AsVariableStatement().DeclarationList) {
				l.declare(d, exported)
			}
		case tsast.KindFunctionDeclaration:
			l.declare(s, exported)
		}
	}
}

// declarations returns the declarations of a variable declaration list.
func declarations(list *tsast.Node) []*tsast.Node {
	return list.AsVariableDeclarationList().Declarations.Nodes
}

// block lowers the statements of a block (a function body, a block
// statement, or with topLevel the source file, whose names are declared
// already) into a Go statement list:
//
//  1. the variables declared ahead (analysis.ahead) and the hoisted
//     functions, as var declarations, in source order;
//  2. the hoisted functions' definitions, assigned in source order, so that
//     they can call each other and themselves;
//  3. the statements, in order, with nested functions that are not hoisted
//     defined in place (f := func…).
//
// At top level, the variables declared ahead are package-level variables
// and the functions are package-level functions, so neither appears here.
// Statements after one that Go sees as terminating (return, break,
// continue, or an if whose branches all end so) are unreachable in
// JavaScript too, and are left out, since go vet reports unreachable code;
// so are the statements the binder marks unreachable.
func (l *lowerer) block(stmts []*tsast.Node, topLevel bool) []ast.Stmt {
	if !topLevel {
		l.declareBlock(stmts, false)
	}
	var decls, defs, list []ast.Stmt
	for _, s := range stmts {
		switch {
		case topLevel:
		case s.Kind == tsast.KindVariableStatement:
			for _, d := range declarations(s.AsVariableStatement().DeclarationList) {
				sym := l.a.symbolOf(d)
				if !l.a.ahead[sym] {
					continue
				}
				name := l.names[sym]
				decls = append(decls, at(l, varDecl(name, l.goType(l.declaredRep(sym, d), d), nil), d))
				if l.a.reads[sym] == 0 {
					decls = append(decls, at(l, blank(ident(name)), d))
				}
			}
		case s.Kind == tsast.KindFunctionDeclaration && l.a.hoisted[s]:
			name := l.names[l.a.symbolOf(s)]
			decls = append(decls, at(l, varDecl(name, l.goType(l.signature(s), s), nil), s))
			typ, body := l.function(s)
			defs = append(defs, at(l, assignStmt(ident(name), token.ASSIGN, &ast.FuncLit{Type: typ, Body: body}), s))
		}
	}
	for _, s := range stmts {
		if isTerminatingList(list) {
			break
		}
		if s.Flags&tsast.NodeFlagsUnreachable != 0 {
			continue
		}
		if s.Kind == tsast.KindFunctionDeclaration {
			if topLevel || l.a.hoisted[s] {
				continue
			}
			sym := l.a.symbolOf(s)
			name := l.names[sym]
			typ, body := l.function(s)
			list = append(list, at(l, assignStmt(ident(name), token.DEFINE, &ast.FuncLit{Type: typ, Body: body}), s))
			if l.a.reads[sym] == 0 {
				list = append(list, at(l, blank(ident(name)), s))
			}
			continue
		}
		list = append(list, l.stmt(s)...)
	}
	out := append(decls, defs...)
	return append(out, list...)
}

// stmt lowers one statement.
func (l *lowerer) stmt(n *tsast.Node) []ast.Stmt {
	switch n.Kind {
	case tsast.KindExpressionStatement:
		return l.exprStmt(n.Expression())
	case tsast.KindVariableStatement:
		return l.varStmt(n)
	case tsast.KindBlock:
		defer l.enter()()
		return []ast.Stmt{at(l, &ast.BlockStmt{List: l.block(n.AsBlock().Statements.Nodes, false)}, n)}
	case tsast.KindIfStatement:
		return []ast.Stmt{l.ifStmt(n)}
	case tsast.KindWhileStatement:
		w := n.AsWhileStatement()
		loop := &ast.ForStmt{Cond: l.loopCond(w.Expression), Body: l.body(w.Statement, nil)}
		return []ast.Stmt{at(l, loop, n)}
	case tsast.KindForStatement:
		return l.forStmt(n)
	case tsast.KindForOfStatement:
		return []ast.Stmt{l.forOfStmt(n)}
	case tsast.KindBreakStatement:
		return []ast.Stmt{at(l, &ast.BranchStmt{Tok: token.BREAK}, n)}
	case tsast.KindContinueStatement:
		return []ast.Stmt{at(l, &ast.BranchStmt{Tok: token.CONTINUE}, n)}
	case tsast.KindReturnStatement:
		return l.returnStmt(n)
	}
	l.internal(n, "unexpected statement %s", describeKind(n))
	return nil
}

// body lowers the body of an if, while or for: a block, or a single
// statement, which gets a block of its own. prefix comes first in the block.
func (l *lowerer) body(n *tsast.Node, prefix []ast.Stmt) *ast.BlockStmt {
	defer l.enter()()
	var list []ast.Stmt
	if n.Kind == tsast.KindBlock {
		list = l.block(n.AsBlock().Statements.Nodes, false)
	} else {
		list = l.block([]*tsast.Node{n}, false)
	}
	return &ast.BlockStmt{List: append(prefix, list...)}
}

// varStmt lowers a let or const statement. A variable declared ahead is
// assigned its initial value here; any other is declared here: name := x,
// or var name float64 = c for a numeric constant c (which := would make an
// int), or var name T without a value.
func (l *lowerer) varStmt(n *tsast.Node) []ast.Stmt {
	var out []ast.Stmt
	for _, d := range declarations(n.AsVariableStatement().DeclarationList) {
		sym := l.a.symbolOf(d)
		name := l.nameOf(sym, d)
		rep := l.declaredRep(sym, d)
		init := d.Initializer()
		if l.a.ahead[sym] {
			if init != nil {
				v := l.convert(l.expr(init), rep, init)
				out = append(out, at(l, assignStmt(ident(name), token.ASSIGN, v.x), d))
			}
			continue
		}
		var s ast.Stmt
		if init == nil {
			s = varDecl(name, l.goType(rep, d), nil)
		} else {
			v := l.convert(l.expr(init), rep, init)
			switch {
			case v.k != nil:
				s = varDecl(name, l.goType(rep, d), v.x)
			case isNil(v.x):
				s = varDecl(name, l.goType(rep, d), nil)
			default:
				s = assignStmt(ident(name), token.DEFINE, v.x)
			}
		}
		out = append(out, at(l, s, d))
		if l.a.reads[sym] == 0 {
			out = append(out, at(l, blank(ident(name)), d))
		}
	}
	return out
}

func isNil(x ast.Expr) bool {
	id, ok := x.(*ast.Ident)
	return ok && id.Name == "nil"
}

// ifStmt lowers an if statement; an else-if chain stays a chain.
func (l *lowerer) ifStmt(n *tsast.Node) *ast.IfStmt {
	s := n.AsIfStatement()
	out := &ast.IfStmt{Cond: l.cond(s.Expression), Body: l.body(s.ThenStatement, nil)}
	if e := s.ElseStatement; e != nil {
		if e.Kind == tsast.KindIfStatement {
			out.Else = l.ifStmt(e)
		} else {
			out.Else = l.body(e, nil)
		}
	}
	return at(l, out, n)
}

// cond lowers a condition, a boolean.
func (l *lowerer) cond(e *tsast.Node) ast.Expr {
	return l.convert(l.expr(e), typemap.Bool, e).x
}

// loopCond lowers the condition of a loop: none for the literal true, so
// that Go, like TypeScript, sees for { … } without a break as never ending
// (a function may end with such a loop without a return after it).
func (l *lowerer) loopCond(e *tsast.Node) ast.Expr {
	if e == nil || e.Kind == tsast.KindTrueKeyword {
		return nil
	}
	return l.cond(e)
}

// forStmt lowers a C-style for loop. Variables declared in its initializer
// are declared with := in the Go for clause, which gives each iteration its
// own copy (Go 1.22 and later), as JavaScript's let does.
func (l *lowerer) forStmt(n *tsast.Node) []ast.Stmt {
	f := n.AsForStatement()
	defer l.enter()()
	loop := &ast.ForStmt{}
	var before, prefix []ast.Stmt
	if init := f.Initializer; init != nil {
		if init.Kind == tsast.KindVariableDeclarationList {
			assign := &ast.AssignStmt{Tok: token.DEFINE}
			for _, d := range declarations(init) {
				l.declare(d, false)
			}
			for _, d := range declarations(init) {
				sym := l.a.symbolOf(d)
				name := l.nameOf(sym, d)
				if l.a.usedBefore(sym, n, d.End()) {
					l.unsupported(d, "A loop variable used in its own initializer is not supported yet.")
				}
				rep := l.declaredRep(sym, d)
				var x ast.Expr
				if e := d.Initializer(); e != nil {
					v := l.convert(l.expr(e), rep, e)
					x = l.typed(v, rep, d)
				} else {
					x = l.zero(rep, d)
				}
				assign.Lhs = append(assign.Lhs, ident(name))
				assign.Rhs = append(assign.Rhs, x)
				if l.a.reads[sym] == 0 {
					prefix = append(prefix, at(l, blank(ident(name)), d))
				}
			}
			loop.Init = assign
		} else if stmts := l.exprStmt(init); len(stmts) == 1 && isSimple(stmts[0]) {
			loop.Init = l.inClause(stmts[0])
		} else {
			before = stmts
		}
	}
	loop.Cond = l.loopCond(f.Condition)
	if inc := f.Incrementor; inc != nil {
		if stmts := l.exprStmt(inc); len(stmts) == 1 && isSimple(stmts[0]) {
			loop.Post = l.inClause(stmts[0])
		} else if len(stmts) > 0 {
			loop.Post = &ast.ExprStmt{X: iife(nil, stmts...)}
		}
	}
	loop.Body = l.body(f.Statement, prefix)
	return append(before, at(l, loop, n))
}

// inClause returns s, a statement for a Go for clause, without its own
// position: the for statement's line directive covers the clause, and a
// directive inside it would only clutter it.
func (l *lowerer) inClause(s ast.Stmt) ast.Stmt {
	delete(l.unit.Positions, s)
	return s
}

// isSimple reports whether s may be the init or post statement of a Go for
// clause.
func isSimple(s ast.Stmt) bool {
	switch s.(type) {
	case *ast.AssignStmt, *ast.IncDecStmt, *ast.ExprStmt:
		return true
	}
	return false
}

// forOfStmt lowers for (const x of xs) to for x := range xs.Values(), whose
// iterator re-reads the length at every step, as JavaScript does.
func (l *lowerer) forOfStmt(n *tsast.Node) ast.Stmt {
	f := n.AsForInOrOfStatement()
	defer l.enter()()
	decls := declarations(f.Initializer)
	if len(decls) != 1 {
		l.internal(f.Initializer, "for…of with %d declarations", len(decls))
		return &ast.EmptyStmt{}
	}
	d := decls[0]
	name := l.declare(d, false)
	sym := l.a.symbolOf(d)
	arr := l.expr(f.Expression)
	if arr.rep.Kind() != typemap.KindArray {
		l.internal(f.Expression, "for…of over a value of representation %s", arr.rep)
		return &ast.EmptyStmt{}
	}
	if rep := l.declaredRep(sym, d); !rep.Equal(arr.rep.Elem()) {
		l.internal(d, "the loop variable is %s, the elements %s", rep, arr.rep.Elem())
	}
	loop := &ast.RangeStmt{X: methodCall(arr.x, "Values")}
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

// returnStmt lowers a return statement. In a function without a result,
// the returned expression (TypeScript allows a void call or undefined) is
// evaluated as a statement before the return.
func (l *lowerer) returnStmt(n *tsast.Node) []ast.Stmt {
	r := l.fn.result
	e := n.Expression()
	if r.Kind() == typemap.KindVoid {
		var out []ast.Stmt
		if e != nil {
			out = l.exprStmt(e)
		}
		return append(out, at(l, &ast.ReturnStmt{}, n))
	}
	var v value
	if e == nil {
		v = l.convert(value{rep: typemap.Undefined, pure: true}, r, n)
	} else {
		v = l.convert(l.expr(e), r, e)
	}
	return []ast.Stmt{at(l, &ast.ReturnStmt{Results: []ast.Expr{v.x}}, n)}
}

// exprStmt lowers an expression statement. Assignments, ++, -- and calls
// lower to Go statements of their own; a literal, which does nothing, to
// nothing; any other expression to _ = x, since Go does not allow an unused
// expression.
func (l *lowerer) exprStmt(e *tsast.Node) []ast.Stmt {
	e = skipParens(e)
	switch e.Kind {
	case tsast.KindBinaryExpression:
		if tsast.IsAssignmentOperator(e.AsBinaryExpression().OperatorToken.Kind) {
			return l.assignStmts(e)
		}
	case tsast.KindPrefixUnaryExpression, tsast.KindPostfixUnaryExpression:
		if op := unaryOperator(e); op == tsast.KindPlusPlusToken || op == tsast.KindMinusMinusToken {
			return l.incStmts(e)
		}
	case tsast.KindStringLiteral, tsast.KindNumericLiteral, tsast.KindNoSubstitutionTemplateLiteral,
		tsast.KindTrueKeyword, tsast.KindFalseKeyword:
		return nil
	}
	v := l.expr(e)
	switch {
	case v.rep.Kind() == typemap.KindVoid || isCall(v.x):
		return []ast.Stmt{at(l, &ast.ExprStmt{X: v.x}, e)}
	case v.x == nil || v.pure && v.k != nil:
		return nil // undefined, a constant
	}
	return []ast.Stmt{at(l, blank(l.typed(v, v.rep, e)), e)}
}

func isCall(x ast.Expr) bool {
	_, ok := x.(*ast.CallExpr)
	return ok
}

// unaryOperator returns the operator of a prefix or postfix expression.
func unaryOperator(e *tsast.Node) tsast.Kind {
	if e.Kind == tsast.KindPrefixUnaryExpression {
		return e.AsPrefixUnaryExpression().Operator
	}
	return e.AsPostfixUnaryExpression().Operator
}

// skipParens removes parentheses and 'as const' around an expression.
func skipParens(e *tsast.Node) *tsast.Node {
	for {
		switch e.Kind {
		case tsast.KindParenthesizedExpression, tsast.KindAsExpression:
			e = e.Expression()
		default:
			return e
		}
	}
}

// typed returns v's Go expression in a form whose Go type is rep's, for a
// place where Go would give an untyped constant a default type: x := v, a
// for clause, an argument of type any. A numeric constant becomes a
// floating-point constant (see floatTyped), nil a typed nil.
func (l *lowerer) typed(v value, rep typemap.Rep, node *tsast.Node) ast.Expr {
	switch {
	case v.k != nil:
		return floatTyped(v.x, v.k)
	case isNil(v.x):
		return l.zero(rep, node)
	}
	return v.x
}

// zero returns the Go zero value of rep, typed: the value of a variable
// declared without an initializer.
func (l *lowerer) zero(rep typemap.Rep, node *tsast.Node) ast.Expr {
	switch rep.Kind() {
	case typemap.KindFloat64:
		return &ast.CallExpr{Fun: ident("float64"), Args: []ast.Expr{&ast.BasicLit{Kind: token.INT, Value: "0"}}}
	case typemap.KindBool:
		return ident("false")
	case typemap.KindString:
		return strLit("")
	case typemap.KindOpt:
		return typemap.NoneOf.Apply(nil, rep)
	}
	return &ast.CallExpr{Fun: &ast.ParenExpr{X: l.goType(rep, node)}, Args: []ast.Expr{ident("nil")}}
}
