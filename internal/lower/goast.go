package lower

import (
	"go/ast"
	"go/token"
	"strconv"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Small builders for the Go syntax tree. Every call builds fresh nodes, so
// that no node is shared between two places in the tree (emit maps nodes to
// positions by identity).

func ident(name string) *ast.Ident { return ast.NewIdent(name) }

// rtSel returns rt.name.
func rtSel(name string) *ast.SelectorExpr {
	return &ast.SelectorExpr{X: ident(typemap.RuntimePackage), Sel: ident(name)}
}

// rtCall returns rt.name(args...).
func rtCall(name string, args ...ast.Expr) *ast.CallExpr {
	return &ast.CallExpr{Fun: rtSel(name), Args: args}
}

// rtGenericCall returns rt.name[typ](args...).
func rtGenericCall(name string, typ ast.Expr, args ...ast.Expr) *ast.CallExpr {
	return &ast.CallExpr{Fun: &ast.IndexExpr{X: rtSel(name), Index: typ}, Args: args}
}

// methodCall returns x.name(args...).
func methodCall(x ast.Expr, name string, args ...ast.Expr) *ast.CallExpr {
	return &ast.CallExpr{Fun: &ast.SelectorExpr{X: operand(x, precUnary+1), Sel: ident(name)}, Args: args}
}

func strLit(s string) *ast.BasicLit {
	return &ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(s)}
}

func assignStmt(lhs ast.Expr, tok token.Token, rhs ast.Expr) *ast.AssignStmt {
	return &ast.AssignStmt{Lhs: []ast.Expr{lhs}, Tok: tok, Rhs: []ast.Expr{rhs}}
}

// varDecl returns var name typ = value; value may be nil.
func varDecl(name string, typ ast.Expr, value ast.Expr) *ast.DeclStmt {
	spec := &ast.ValueSpec{Names: []*ast.Ident{ident(name)}, Type: typ}
	if value != nil {
		spec.Values = []ast.Expr{value}
	}
	return &ast.DeclStmt{Decl: &ast.GenDecl{Tok: token.VAR, Specs: []ast.Spec{spec}}}
}

// blank returns _ = x, which uses x.
func blank(x ast.Expr) *ast.AssignStmt { return assignStmt(ident("_"), token.ASSIGN, x) }

// iife returns func() result { body }(), an immediately invoked function
// literal: the lowering of an assignment, ++ or -- used as a value.
func iife(result ast.Expr, body ...ast.Stmt) *ast.CallExpr {
	ft := &ast.FuncType{Params: &ast.FieldList{}}
	if result != nil {
		ft.Results = &ast.FieldList{List: []*ast.Field{{Type: result}}}
	}
	return &ast.CallExpr{Fun: &ast.FuncLit{Type: ft, Body: &ast.BlockStmt{List: body}}}
}

// Operator precedence, as Go defines it, for placing parentheses. The
// printer prints the tree as it is: a binary expression inside another with
// a higher precedence needs an explicit ParenExpr.
const (
	precOr      = 1 // ||
	precAnd     = 2 // &&
	precCompare = 3 // == != < <= > >=
	precAdd     = 4 // + - | ^
	precMul     = 5 // * / % << >> & &^
	precUnary   = 6 // unary operators
	precPrimary = 7 // operands, calls, selectors
)

// precOf returns the precedence of the Go expression x.
func precOf(x ast.Expr) int {
	switch x := x.(type) {
	case *ast.BinaryExpr:
		return x.Op.Precedence()
	case *ast.UnaryExpr, *ast.StarExpr:
		return precUnary
	}
	return precPrimary
}

// operand returns x parenthesized if it binds less tightly than prec, the
// precedence of the context it is placed in.
func operand(x ast.Expr, prec int) ast.Expr {
	if precOf(x) < prec {
		return &ast.ParenExpr{X: x}
	}
	return x
}

// binary returns x op y with the parentheses the precedences need. Go's
// binary operators are left-associative, so a right operand of the same
// precedence is parenthesized. Comparisons nested in comparisons are always
// parenthesized: they share one precedence level in Go, unlike in
// JavaScript, and read better that way.
func binary(x ast.Expr, op token.Token, y ast.Expr) *ast.BinaryExpr {
	p := op.Precedence()
	lp := p
	if p == precCompare {
		lp = p + 1
	}
	return &ast.BinaryExpr{X: operand(x, lp), Op: op, Y: operand(y, p+1)}
}

// unary returns op x.
func unary(op token.Token, x ast.Expr) *ast.UnaryExpr {
	return &ast.UnaryExpr{Op: op, X: operand(x, precUnary)}
}

// isTerminating reports whether the Go statement s is a terminating
// statement as the Go specification defines it, for the statements lowering
// generates (no select or type switch).
func isTerminating(s ast.Stmt) bool {
	switch s := s.(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.BranchStmt:
		return s.Tok == token.GOTO
	case *ast.ExprStmt:
		if c, ok := s.X.(*ast.CallExpr); ok {
			if id, ok := c.Fun.(*ast.Ident); ok && id.Name == "panic" {
				return true
			}
		}
	case *ast.BlockStmt:
		return isTerminatingList(s.List)
	case *ast.IfStmt:
		return s.Else != nil && isTerminating(s.Body) && isTerminating(s.Else)
	case *ast.ForStmt:
		return s.Cond == nil && !hasBreak(s.Body, "")
	case *ast.SwitchStmt:
		return switchTerminates(s, "")
	case *ast.LabeledStmt:
		switch t := s.Stmt.(type) {
		case *ast.ForStmt:
			return t.Cond == nil && !hasBreak(t.Body, s.Label.Name)
		case *ast.SwitchStmt:
			return switchTerminates(t, s.Label.Name)
		}
		return isTerminating(s.Stmt)
	}
	return false
}

// switchTerminates reports whether the switch s, labelled label (or ""), is
// a terminating statement: no break leaves it, it has a default clause, and
// each clause ends in a terminating statement or a fallthrough.
func switchTerminates(s *ast.SwitchStmt, label string) bool {
	if hasBreak(s.Body, label) {
		return false
	}
	hasDefault := false
	for _, c := range s.Body.List {
		cc := c.(*ast.CaseClause)
		hasDefault = hasDefault || cc.List == nil
		if len(cc.Body) == 0 {
			return false
		}
		last := cc.Body[len(cc.Body)-1]
		for {
			ls, ok := last.(*ast.LabeledStmt)
			if !ok {
				break
			}
			last = ls.Stmt
		}
		if b, ok := last.(*ast.BranchStmt); !(ok && b.Tok == token.FALLTHROUGH) && !isTerminating(last) {
			return false
		}
	}
	return hasDefault
}

// completes reports whether control can reach the end of the Go statement s:
// unlike a terminating statement, a break, continue or fallthrough does not
// complete either, nor does a throw (rt.Throw, see isThrow) or a call of a
// function that never returns (of result type never, see
// lowerer.neverStmt), which Go does not know, nor a try statement whose
// blocks do not (see tryCompletes). So where completes and
// isTerminating disagree, Go still needs a terminating statement after the
// call (see lowerer.implicitReturn), and go vet does not see the code after
// it as unreachable.
func (l *lowerer) completes(s ast.Stmt) bool {
	switch s := s.(type) {
	case *ast.ReturnStmt, *ast.BranchStmt:
		return false
	case *ast.ExprStmt:
		if c := rtCallOf(s, "Try"); c != nil {
			return l.tryCompletes(c)
		}
		return !isTerminating(s) && !isThrow(s) && !l.noReturn[s]
	case *ast.BlockStmt:
		return l.completesList(s.List)
	case *ast.IfStmt:
		return s.Else == nil || l.completes(s.Body) || l.completes(s.Else)
	case *ast.ForStmt:
		return s.Cond != nil || hasBreak(s.Body, "")
	case *ast.SwitchStmt:
		return l.switchCompletes(s, "")
	case *ast.LabeledStmt:
		switch t := s.Stmt.(type) {
		case *ast.ForStmt:
			return t.Cond != nil || hasBreak(t.Body, s.Label.Name)
		case *ast.SwitchStmt:
			return l.switchCompletes(t, s.Label.Name)
		}
		return l.completes(s.Stmt)
	}
	return true
}

// completesList reports whether control can reach the end of a statement
// list.
func (l *lowerer) completesList(list []ast.Stmt) bool {
	return len(list) == 0 || l.completes(list[len(list)-1])
}

// switchCompletes reports whether control can reach the end of the switch s,
// labelled label (or ""): a break leaves it, it has no default clause, or a
// clause completes (and does not fall through).
func (l *lowerer) switchCompletes(s *ast.SwitchStmt, label string) bool {
	if hasBreak(s.Body, label) {
		return true
	}
	hasDefault := false
	for _, c := range s.Body.List {
		cc := c.(*ast.CaseClause)
		hasDefault = hasDefault || cc.List == nil
		if l.completesList(cc.Body) {
			return true
		}
	}
	return !hasDefault
}

// isThrow reports whether s is the lowering of a throw statement, a call
// rt.Throw(…).
func isThrow(s ast.Stmt) bool { return rtCallOf(s, "Throw") != nil }

// rtCallOf returns the call if s is a statement rt.name(…), else nil.
func rtCallOf(s ast.Stmt, name string) *ast.CallExpr {
	e, ok := s.(*ast.ExprStmt)
	if !ok {
		return nil
	}
	c, ok := e.X.(*ast.CallExpr)
	if !ok {
		return nil
	}
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	if pkg, ok := sel.X.(*ast.Ident); !ok || pkg.Name != typemap.RuntimePackage || sel.Sel.Name != name {
		return nil
	}
	return c
}

// tryCompletes reports whether control can reach the end of a try
// statement, the call rt.Try(body, catch, finally) (see tryStmt): as for
// JavaScript's reachability, when the try block or the catch block can
// complete, and the finally block, if any, can complete too.
func (l *lowerer) tryCompletes(c *ast.CallExpr) bool {
	block := func(i int) (*ast.FuncLit, bool) {
		f, ok := c.Args[i].(*ast.FuncLit)
		return f, ok
	}
	body, _ := block(0)
	catch, hasCatch := block(1)
	finally, hasFinally := block(2)
	if body == nil {
		return true
	}
	ends := l.completesList(body.Body.List) || hasCatch && l.completesList(catch.Body.List)
	return ends && (!hasFinally || l.completesList(finally.Body.List))
}

// isTerminatingList reports whether a statement list ends in a terminating
// statement.
func isTerminatingList(list []ast.Stmt) bool {
	return len(list) > 0 && isTerminating(list[len(list)-1])
}

// hasBreak reports whether body holds a break that leaves the loop whose body
// it is: an unlabelled one that is not inside a nested loop (or switch), or,
// if the loop has the label label, a break with that label. Function
// literals have breaks of their own.
func hasBreak(body *ast.BlockStmt, label string) bool {
	found := false
	var inspect func(n ast.Node, nested bool)
	inspect = func(n ast.Node, nested bool) {
		ast.Inspect(n, func(c ast.Node) bool {
			if found || c == nil {
				return false
			}
			switch c := c.(type) {
			case *ast.FuncLit:
				return false
			case *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
				if c != n {
					inspect(c, true)
					return false
				}
			case *ast.BranchStmt:
				if c.Tok == token.BREAK && (c.Label == nil && !nested || c.Label != nil && c.Label.Name == label) {
					found = true
				}
			}
			return true
		})
	}
	inspect(body, false)
	return found
}
