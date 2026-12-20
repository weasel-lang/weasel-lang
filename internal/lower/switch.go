package lower

import (
	"go/ast"
	"go/token"
	"strconv"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// The switch statement.
//
// A JavaScript switch on a number, string or boolean lowers to a Go
// expression switch. The two agree on what matters:
//
//   - the value is evaluated once, then the case expressions top to bottom,
//     only until one matches (Go evaluates a case's list left to right and
//     stops at the match too);
//   - default is taken only if no case matches, wherever it is written, and
//     the cases written after it are evaluated before it is taken;
//   - Go's == on float64 is JavaScript's ===: NaN matches nothing, and -0
//     matches 0;
//   - break leaves the switch, and continue goes on with the enclosing loop.
//
// A clause whose body can complete normally falls into the next one, in
// source order, default included; in Go it ends with fallthrough. A body
// that ends in break needs neither (the break is left out), and the last
// clause has nowhere to fall. Empty case clauses before a case clause share
// its Go case:
//
//	switch (x) {                     switch x {
//	  case 1:                        case 1, 2:
//	  case 2: f(); break;                f()
//	  default: g();                  default:
//	  case 3: h();                       g()
//	}                                    fallthrough
//	                                 case 3:
//	                                     h()
//	                                 }
//
// switch (true) is Go's tagless switch. Go rejects two equal constant cases
// in one switch, which JavaScript allows (the second never matches): a
// repeated number or string constant is wrapped in rt.Num or rt.Val, which
// keeps it a run-time value.
//
// JavaScript gives the whole switch one scope, Go each clause its own. A
// variable declared in one clause and used outside it (in a later clause it
// falls into, or in a closure there) is declared before the Go switch, in a
// block of its own, with a flag that its declaration sets: JavaScript throws
// a ReferenceError for an access before the declaration has run, which
// happens when the switch starts at a later clause, and the lowering checks
// the flag at each such access with rt.TDZ, which traps:
//
//	switch (x) {                     {
//	  case 1: let y = 0;                 var y float64
//	  case 2: y = 5; log(y);             var yInit bool
//	}                                    switch x {
//	                                     case 1:
//	                                         y = 0
//	                                         yInit = true
//	                                         fallthrough
//	                                     case 2:
//	                                         y = rt.TDZ(5.0, yInit, "y")
//	                                         log(rt.TDZ(y, yInit, "y"))
//	                                     }
//	                                 }

// switchStmt lowers a switch statement: the Go switch, inside a block that
// declares the variables used across clauses, if there are any.
func (l *lowerer) switchStmt(n *tsast.Node) []ast.Stmt {
	s := n.AsSwitchStatement()
	// The value is evaluated in the enclosing scope, before the switch's.
	tag := l.expr(s.Expression)
	tagless := skipParens(s.Expression).Kind == tsast.KindTrueKeyword

	defer l.enter()()
	clauses := s.CaseBlock.AsCaseBlock().Clauses.Nodes
	var all []*tsast.Node
	for _, c := range clauses {
		all = append(all, c.Statements()...)
	}
	l.declareBlock(all, false)
	pre, flags := l.hoistClauseVariables(all)

	sw := at(l, &ast.SwitchStmt{Body: &ast.BlockStmt{}}, n)
	if !tagless {
		sw.Tag = l.typed(tag, tag.rep, s.Expression)
	}
	seen := map[string]bool{}
	var list []ast.Expr
	for i, c := range clauses {
		last := i == len(clauses)-1
		stmts := c.Statements()
		if c.Kind == tsast.KindCaseClause {
			list = append(list, l.caseExpr(c.AsCaseClause().Expression, tag.rep, seen))
			if len(stmts) == 0 && !last && clauses[i+1].Kind == tsast.KindCaseClause {
				continue // case 1: case 2: …, one Go case
			}
		}
		body := l.block(stmts, false)
		switch {
		case endsInBreak(body):
			body = body[:len(body)-1]
		case !last && l.completesList(body):
			body = attachLabels(append(body, &ast.BranchStmt{Tok: token.FALLTHROUGH}))
		}
		// A case clause has no position of its own: a line directive
		// cannot precede the 'case' keyword.
		sw.Body.List = append(sw.Body.List, &ast.CaseClause{List: list, Body: body})
		list = nil
	}

	if len(pre) == 0 {
		return []ast.Stmt{sw}
	}
	// The value is read before the declarations, which may hide a variable
	// of the same name that it reads.
	if sw.Tag != nil && mentions(sw.Tag, pre) {
		v := l.scope.Fresh("v")
		pre = append([]ast.Stmt{at(l, assignStmt(ident(v), token.DEFINE, sw.Tag), s.Expression)}, pre...)
		sw.Tag = ident(v)
	}
	// A flag that no access checks (they were left out as unreachable code)
	// is used, as Go requires.
	for _, f := range flags {
		if !readsFlag(sw, f) {
			pre = append(pre, blank(ident(f)))
		}
	}
	return []ast.Stmt{at(l, &ast.BlockStmt{List: append(pre, sw)}, n)}
}

// hoistClauseVariables declares the variables of the switch's clauses that
// are used outside their own clause (analysis.crossClause), with their
// initialization flags, and returns the declarations and the flags' names.
func (l *lowerer) hoistClauseVariables(stmts []*tsast.Node) (pre []ast.Stmt, flags []string) {
	for _, s := range stmts {
		if s.Kind != tsast.KindVariableStatement {
			continue
		}
		var names []*tsast.Node
		for _, vd := range declarations(s.AsVariableStatement().DeclarationList) {
			names = append(names, boundNames(vd)...)
		}
		for _, d := range names {
			sym := l.a.symbolOf(d)
			if !l.a.crossClause[sym] || isNeverVar(l.c, sym) {
				continue
			}
			name := l.nameOf(sym, d)
			pre = append(pre, at(l, varDecl(name, l.goType(l.declaredRep(sym, d), d), nil), d))
			if l.a.reads[sym] == 0 {
				pre = append(pre, at(l, blank(ident(name)), d))
			}
			flag := l.scope.Fresh(name + "Init")
			l.tdz[sym] = flag
			flags = append(flags, flag)
			pre = append(pre, at(l, varDecl(flag, ident("bool"), nil), d))
		}
	}
	return pre, flags
}

// caseExpr lowers the expression of a case clause, converted to rep, the
// representation of the switch's value. A number or string constant that an
// earlier case of the switch has (seen) is wrapped, since Go rejects equal
// constant cases.
func (l *lowerer) caseExpr(e *tsast.Node, rep typemap.Rep, seen map[string]bool) ast.Expr {
	v := l.convert(l.expr(e), rep, e)
	var key string
	switch {
	case v.k != nil:
		key = "n" + strconv.FormatFloat(v.k.v+0, 'g', -1, 64) // -0 is 0 here, as in Go
	default:
		s, ok := stringConst(v.x)
		if !ok {
			return v.x
		}
		key = "s" + s
	}
	if !seen[key] {
		seen[key] = true
		return v.x
	}
	if v.k != nil {
		return rtCall("Num", v.x)
	}
	return rtCall("Val", v.x)
}

// stringConst returns the value of x if it is a Go constant string
// expression: a string literal, or a sum of them.
func stringConst(x ast.Expr) (string, bool) {
	switch x := x.(type) {
	case *ast.BasicLit:
		if x.Kind == token.STRING {
			s, err := strconv.Unquote(x.Value)
			return s, err == nil
		}
	case *ast.ParenExpr:
		return stringConst(x.X)
	case *ast.BinaryExpr:
		if x.Op == token.ADD {
			a, ok1 := stringConst(x.X)
			b, ok2 := stringConst(x.Y)
			return a + b, ok1 && ok2
		}
	}
	return "", false
}

// endsInBreak reports whether a clause body ends in an unlabelled break,
// which leaves the switch, as the end of a Go case does.
func endsInBreak(body []ast.Stmt) bool {
	if len(body) == 0 {
		return false
	}
	b, ok := body[len(body)-1].(*ast.BranchStmt)
	return ok && b.Tok == token.BREAK && b.Label == nil
}

// tdzFlag returns the initialization flag to check at the reference ref to
// the variable s, or "" if there is none to check: s is declared in a case
// clause and used outside it (see switchStmt), and ref is outside it.
func (l *lowerer) tdzFlag(s tsc.Symbol, ref *tsast.Node) string {
	flag, ok := l.tdz[s]
	if !ok || inClauseBody(ref, clauseOf(l.a.decls[s])) {
		return ""
	}
	return flag
}

// tdzCheck returns x, an access to the variable named by ref that is checked
// with flag, wrapped in rt.TDZ: the value read, or the value stored.
func tdzCheck(x ast.Expr, flag string, ref *tsast.Node) ast.Expr {
	return rtCall("TDZ", x, ident(flag), strLit(ref.Text()))
}

// mentions reports whether x uses a name that one of the declarations decls
// declares.
func mentions(x ast.Expr, decls []ast.Stmt) bool {
	declared := map[string]bool{}
	for _, d := range decls {
		if ds, ok := d.(*ast.DeclStmt); ok {
			for _, spec := range ds.Decl.(*ast.GenDecl).Specs {
				for _, name := range spec.(*ast.ValueSpec).Names {
					declared[name.Name] = true
				}
			}
		}
	}
	found := false
	ast.Inspect(x, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && declared[id.Name] {
			found = true
		}
		return !found
	})
	return found
}

// readsFlag reports whether the switch reads the variable flag anywhere but
// as the target of an assignment.
func readsFlag(sw *ast.SwitchStmt, flag string) bool {
	found := false
	ast.Inspect(sw, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for _, r := range n.Rhs {
				ast.Inspect(r, func(m ast.Node) bool {
					if id, ok := m.(*ast.Ident); ok && id.Name == flag {
						found = true
					}
					return !found
				})
			}
			return false
		case *ast.Ident:
			found = found || n.Name == flag
		}
		return !found
	})
	return found
}
