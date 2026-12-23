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
				for _, b := range boundNames(d) {
					l.declare(b, exported)
				}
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
//  1. the variables declared ahead (analysis.ahead), with their
//     initialization flags (see tdz.go), and the hoisted functions, as var
//     declarations, in source order;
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
	var flags []string
	if !topLevel {
		// The flags first: the hoisted functions check them.
		for _, s := range stmts {
			if s.Kind != tsast.KindVariableStatement {
				continue
			}
			for _, vd := range declarations(s.AsVariableStatement().DeclarationList) {
				for _, d := range boundNames(vd) {
					sym := l.a.symbolOf(d)
					if l.a.crossClause[sym] {
						continue // see hoistClauseVariables
					}
					if flag := l.initFlag(sym, l.names[sym]); flag != "" {
						flags = append(flags, flag)
					}
				}
			}
		}
	}
	for _, s := range stmts {
		switch {
		case topLevel:
		case s.Kind == tsast.KindVariableStatement:
			for _, vd := range declarations(s.AsVariableStatement().DeclarationList) {
				for _, d := range boundNames(vd) {
					sym := l.a.symbolOf(d)
					if !l.a.ahead[sym] || l.a.crossClause[sym] || isNeverVar(l.c, sym) {
						continue // declared here, or before a switch
					}
					name := l.names[sym]
					decls = append(decls, at(l, varDecl(name, l.goType(l.declaredRep(sym, d), d), nil), d))
					if l.a.reads[sym] == 0 {
						decls = append(decls, at(l, blank(ident(name)), d))
					}
					if flag, ok := l.tdz[sym]; ok {
						decls = append(decls, at(l, varDecl(flag, ident("bool"), nil), d))
					}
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
	for _, f := range flags {
		// Go requires a use, also where the accesses are left out.
		if !readsFlag(defs, f) && !readsFlag(list, f) {
			decls = append(decls, blank(ident(f)))
		}
	}
	out := append(decls, defs...)
	return append(out, attachLabels(list)...)
}

// stmt lowers one statement.
func (l *lowerer) stmt(n *tsast.Node) []ast.Stmt {
	switch n.Kind {
	case tsast.KindExpressionStatement:
		if isSuperStmt(n) {
			return l.superStmt(n)
		}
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
	case tsast.KindForInStatement:
		return []ast.Stmt{l.forInStmt(n)}
	case tsast.KindDoStatement:
		return []ast.Stmt{l.doStmt(n)}
	case tsast.KindLabeledStatement:
		return l.labeledStmt(n)
	case tsast.KindSwitchStatement:
		return l.switchStmt(n)
	case tsast.KindBreakStatement, tsast.KindContinueStatement:
		return []ast.Stmt{at(l, l.exitStmt(n, jumpTarget(n)), n)}
	case tsast.KindReturnStatement:
		return l.returnStmt(n)
	case tsast.KindThrowStatement:
		return []ast.Stmt{at(l, l.throwStmt(n), n)}
	case tsast.KindTryStatement:
		return l.tryStmt(n)
	case tsast.KindInterfaceDeclaration, tsast.KindTypeAliasDeclaration:
		return nil // types only: see registerShapes
	case tsast.KindClassDeclaration:
		return l.classStmt(n)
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

// varStmt lowers a let or const statement. A variable declared ahead (or
// before a switch, see switchStmt) is assigned its initial value here; any
// other is declared here: name := x, or var name float64 = c for a numeric
// constant c (which := would make an int), or var name T without a value. A
// conditional initializer (or a '&&' or '||' that returns an operand) is
// assigned branch by branch (see deliver). The initialization flag of a
// variable that has one is set here, once it has its value.
func (l *lowerer) varStmt(n *tsast.Node) []ast.Stmt {
	var out []ast.Stmt
	for _, d := range declarations(n.AsVariableStatement().DeclarationList) {
		if tsast.IsBindingPattern(d.Name()) {
			out = append(out, l.patternDecl(d)...)
			continue
		}
		sym := l.a.symbolOf(d)
		init := d.Initializer()
		if isNeverVar(l.c, sym) {
			// const _x: never = s: no value; the initializer, of type
			// never too, is code that never runs (see neverValue).
			if init != nil {
				out = append(out, l.exprStmt(init)...)
			}
			continue
		}
		name := l.nameOf(sym, d)
		rep := l.declaredRep(sym, d)
		ahead := l.a.ahead[sym] || l.a.crossClause[sym]
		var initialized []ast.Stmt
		if flag, ok := l.tdz[sym]; ok {
			initialized = []ast.Stmt{at(l, assignStmt(ident(flag), token.ASSIGN, ident("true")), d)}
		}
		if init != nil && l.branches(init) {
			// const x = c ? a : b: var x T; if c { x = a } else { x = b }.
			if !ahead {
				out = append(out, at(l, varDecl(name, l.goType(rep, d), nil), d))
			}
			out = append(out, l.deliver(init, sink{kind: sinkStore, rep: rep, name: name})...)
			out = append(out, initialized...)
			if l.a.reads[sym] == 0 && !l.a.crossClause[sym] {
				out = append(out, at(l, blank(ident(name)), d))
			}
			continue
		}
		if ahead {
			if init != nil {
				v := l.slot(init, rep)
				out = append(out, at(l, assignStmt(ident(name), token.ASSIGN, v.x), d))
			}
			out = append(out, initialized...)
			continue
		}
		var s ast.Stmt
		if init == nil {
			s = varDecl(name, l.goType(rep, d), nil)
		} else {
			v := l.slot(init, rep)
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
					v := l.slot(e, rep)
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
			loop.Init = l.inClause(assign)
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
// directive inside it would only clutter it. A composite literal assigned
// in it is parenthesized: Go would take the brace of &P{…} for the start of
// the loop's body.
func (l *lowerer) inClause(s ast.Stmt) ast.Stmt {
	delete(l.unit.Positions, s)
	if a, ok := s.(*ast.AssignStmt); ok {
		for i, x := range a.Rhs {
			if u, ok := x.(*ast.UnaryExpr); ok && u.Op == token.AND {
				a.Rhs[i] = &ast.ParenExpr{X: x}
			}
		}
	}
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
// iterator re-reads the length at every step, as JavaScript does, and
// for (const ch of s) over a string to for ch := range rt.StrValues(s),
// which yields its code points as strings. The other operands are lowered by
// iterate, and a loop over pairs, such as a map's entries, by forOfPairs.
func (l *lowerer) forOfStmt(n *tsast.Node) ast.Stmt {
	f := n.AsForInOrOfStatement()
	defer l.enter()()
	decls := declarations(f.Initializer)
	if len(decls) != 1 {
		l.internal(f.Initializer, "for…of with %d declarations", len(decls))
		return &ast.EmptyStmt{}
	}
	d := decls[0]
	it, ok := l.iterate(f.Expression)
	if !ok {
		return &ast.EmptyStmt{}
	}
	if it.pairs {
		return l.forOfPairs(n, d, it)
	}
	seq, elem := it.seq, it.elem
	loop := &ast.RangeStmt{X: seq}
	var prefix []ast.Stmt
	if tsast.IsBindingPattern(d.Name()) {
		// for (const { a, b } of xs): the element destructured at the
		// top of the body.
		p := bindingPattern(d.Name())
		v := l.scope.Fresh("v")
		if p.reads() {
			loop.Key, loop.Tok = ident(v), token.DEFINE
		}
		defer l.enter()()
		prefix = l.destructure(p, value{x: ident(v), rep: elem, pure: true})
		loop.Body = l.body(f.Statement, prefix)
		return at(l, loop, n)
	}
	name := l.declare(d, false)
	sym := l.a.symbolOf(d)
	if rep := l.declaredRep(sym, d); !rep.Equal(elem) {
		l.internal(d, "the loop variable is %s, the elements %s", rep, elem)
	}
	if len(l.a.refs[sym]) > 0 {
		loop.Key, loop.Tok = ident(name), token.DEFINE
		if l.a.reads[sym] == 0 {
			prefix = append(prefix, at(l, blank(ident(name)), d))
		}
	}
	loop.Body = l.body(f.Statement, prefix)
	return at(l, loop, n)
}

// doStmt lowers do { body } while (c) to a Go for loop whose condition is
// skipped on the first iteration:
//
//	for first := true; first || c; first = false { body }
//
// so that continue, which runs the post statement, goes on to the
// condition, as in JavaScript. do { … } while (true) is for { … }.
func (l *lowerer) doStmt(n *tsast.Node) ast.Stmt {
	d := n.AsDoStatement()
	defer l.enter()()
	cond := l.loopCond(d.Expression)
	if cond == nil {
		return at(l, &ast.ForStmt{Body: l.body(d.Statement, nil)}, n)
	}
	first := l.scope.Fresh("first")
	loop := &ast.ForStmt{
		Init: assignStmt(ident(first), token.DEFINE, ident("true")),
		Cond: binary(ident(first), token.LOR, cond),
		Post: assignStmt(ident(first), token.ASSIGN, ident("false")),
		Body: l.body(d.Statement, nil),
	}
	return at(l, loop, n)
}

// --- Labels ---

// label is the Go label of a labelled statement.
type label struct {
	name string
	// kept reports that the statement is a loop or a switch, which the
	// label labels in Go too. A label of a block is placed after the block
	// (see labeledStmt).
	kept bool
}

// labeledStmt lowers a labelled loop, switch or block. A label that no break or
// continue names is left out, since Go rejects a label that is not used.
// Otherwise its Go name comes from the function's label scope, renamed if it
// is a Go keyword or taken by another label of the Go function (JavaScript
// allows the same label on statements that are not nested). Labels in a row
// (a: b: for …) share one Go label.
//
// A loop or switch keeps the label: break label and continue label are
// Go's. Go cannot
// break out of a block, so a labelled block is followed by its label, and
// break label jumps there:
//
//	found: { … break found; … }    { … goto found; … }
//	                               found:
//
// Unlabelled break and continue inside the block still refer to the
// enclosing loop, as in JavaScript. The goto leaves blocks only, and no
// variable comes into scope between it and the label, as Go requires.
func (l *lowerer) labeledStmt(n *tsast.Node) []ast.Stmt {
	chain := []*tsast.Node{n}
	inner := n.AsLabeledStatement().Statement
	for inner.Kind == tsast.KindLabeledStatement {
		chain = append(chain, inner)
		inner = inner.AsLabeledStatement().Statement
	}
	if !labelUsed(chain, inner) {
		// tsc reports an unused label only as a suggestion.
		return l.stmt(inner)
	}
	g := label{
		name: l.fn.labels.Fresh(chain[len(chain)-1].AsLabeledStatement().Label.Text()),
		kept: isLoop(inner) || inner.Kind == tsast.KindSwitchStatement,
	}
	for _, c := range chain {
		l.labels[c] = g
	}
	stmts := l.stmt(inner)
	if len(stmts) == 0 || !jumpsTo(stmts, g.name) {
		// The jumps were left out as unreachable code.
		return stmts
	}
	// The labels have no position of their own, so that no line directive
	// comes before them and they are printed outdented, as gofmt does; the
	// statements they label have positions.
	if g.kept {
		// A for loop may come after the statements of its initializer, and
		// a switch may be the last statement of a block that declares the
		// variables of its clauses.
		list := stmts
		if b, ok := list[len(list)-1].(*ast.BlockStmt); ok && inner.Kind == tsast.KindSwitchStatement {
			list = b.List
		}
		last := len(list) - 1
		list[last] = &ast.LabeledStmt{Label: ident(g.name), Stmt: list[last]}
		return stmts
	}
	// block attaches the label to the statement that follows, if any.
	return append(stmts, &ast.LabeledStmt{Label: ident(g.name), Stmt: &ast.EmptyStmt{Implicit: true}})
}

// attachLabels attaches each label that labels an empty statement (the end
// of a labelled block, see labeledStmt) to the statement after it, if there
// is one, so that the label is not printed with a lone ';'. The statement
// is not a declaration whose scope the label would be in, so a goto to the
// label is still allowed.
func attachLabels(list []ast.Stmt) []ast.Stmt {
	out := list[:0]
	for i := 0; i < len(list); i++ {
		s := list[i]
		if ls, ok := s.(*ast.LabeledStmt); ok && i+1 < len(list) {
			if _, empty := ls.Stmt.(*ast.EmptyStmt); empty {
				ls.Stmt = list[i+1]
				i++
			}
		}
		out = append(out, s)
	}
	return out
}

// jumpsTo reports whether stmts hold a break, continue or goto with the Go
// label name, outside function literals (which have labels of their own).
func jumpsTo(stmts []ast.Stmt, name string) bool {
	found := false
	for _, s := range stmts {
		ast.Inspect(s, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncLit:
				return false
			case *ast.BranchStmt:
				found = found || n.Label != nil && n.Label.Name == name
			}
			return !found
		})
	}
	return found
}

// isLoop reports whether the statement n is a loop.
func isLoop(n *tsast.Node) bool {
	switch n.Kind {
	case tsast.KindForStatement, tsast.KindForOfStatement, tsast.KindForInStatement, tsast.KindWhileStatement, tsast.KindDoStatement:
		return true
	}
	return false
}

// labelUsed reports whether a break or continue in the statement inner names
// one of the labels of chain. Labels do not reach into nested functions.
func labelUsed(chain []*tsast.Node, inner *tsast.Node) bool {
	names := map[string]bool{}
	for _, c := range chain {
		names[c.AsLabeledStatement().Label.Text()] = true
	}
	used := false
	walkExpr(inner, func(e *tsast.Node) bool {
		switch e.Kind {
		case tsast.KindFunctionDeclaration, tsast.KindArrowFunction:
			return false
		case tsast.KindBreakStatement, tsast.KindContinueStatement:
			if lab := e.Label(); lab != nil && names[lab.Text()] {
				used = true
			}
		}
		return !used
	})
	return used
}

// jump lowers break and continue (see exitStmt for one that leaves a try
// statement). With a label, it names the labelled
// statement's Go label: break and continue for a loop, break for a switch,
// goto for a block.
func (l *lowerer) jump(n *tsast.Node) ast.Stmt {
	tok := token.BREAK
	if n.Kind == tsast.KindContinueStatement {
		tok = token.CONTINUE
	}
	lab := n.Label()
	if lab == nil {
		return &ast.BranchStmt{Tok: tok}
	}
	g, ok := l.labels[labelTarget(n)]
	switch {
	case !ok || tok == token.CONTINUE && !g.kept: // tsc allows continue only to a loop
		l.internal(n, "the label '%s' names no enclosing statement that the jump can target", lab.Text())
		return &ast.EmptyStmt{}
	case !g.kept:
		tok = token.GOTO
	}
	return &ast.BranchStmt{Tok: tok, Label: ident(g.name)}
}

// labelTarget returns the labelled statement that the labelled break or
// continue n names, or nil.
func labelTarget(n *tsast.Node) *tsast.Node {
	name := n.Label().Text()
	for p := n.Parent; p != nil; p = p.Parent {
		switch p.Kind {
		case tsast.KindFunctionDeclaration, tsast.KindArrowFunction, tsast.KindSourceFile:
			return nil
		case tsast.KindLabeledStatement:
			if p.AsLabeledStatement().Label.Text() == name {
				return p
			}
		}
	}
	return nil
}

// returnStmt lowers a return statement (see returnFromTry for one in a try
// or catch block). In a function without a result,
// the returned expression (TypeScript allows a void call or undefined) is
// evaluated as a statement before the return. A returned conditional (or
// '&&' or '||' that returns an operand) returns from each branch (see
// deliver).
func (l *lowerer) returnStmt(n *tsast.Node) []ast.Stmt {
	if l.try != nil {
		return l.returnFromTry(n)
	}
	r := l.fn.result
	e := n.Expression()
	if r.Kind() == typemap.KindVoid {
		var out []ast.Stmt
		if e != nil {
			out = l.exprStmt(e)
		}
		return append(out, at(l, &ast.ReturnStmt{}, n))
	}
	if e == nil {
		v := l.convert(value{rep: typemap.Undefined, pure: true}, r, n)
		return []ast.Stmt{at(l, &ast.ReturnStmt{Results: []ast.Expr{v.x}}, n)}
	}
	if l.branches(e) {
		return l.deliver(e, sink{kind: sinkReturn, rep: r})
	}
	v := l.open(e)
	if v.never {
		// return f(), f never returning: f() and the panic Go requires.
		return l.neverStmts(v, e)
	}
	v = l.convert(v, r, e)
	return []ast.Stmt{at(l, &ast.ReturnStmt{Results: []ast.Expr{v.x}}, n)}
}

// exprStmt lowers an expression statement. Assignments, ++, -- and calls
// lower to Go statements of their own; a conditional, '??', and a '&&' or
// '||' of operands other than booleans to if statements; a literal, which does nothing, to nothing; any other
// expression to _ = x, since Go does not allow an unused expression.
func (l *lowerer) exprStmt(e *tsast.Node) []ast.Stmt {
	e = skipParens(e)
	switch e.Kind {
	case tsast.KindBinaryExpression:
		op := e.AsBinaryExpression().OperatorToken.Kind
		if tsast.IsAssignmentOperator(op) {
			return l.assignStmts(e)
		}
		if op == tsast.KindQuestionQuestionToken {
			return l.nullishStmts(e)
		}
		if l.isValueLogical(e) {
			return l.deliver(e, sink{kind: sinkDiscard})
		}
	case tsast.KindConditionalExpression:
		return l.deliver(e, sink{kind: sinkDiscard})
	case tsast.KindPropertyAccessExpression, tsast.KindElementAccessExpression, tsast.KindCallExpression:
		if isChainTop(e) {
			return l.deliver(e, sink{kind: sinkDiscard})
		}
	case tsast.KindPrefixUnaryExpression, tsast.KindPostfixUnaryExpression:
		if op := unaryOperator(e); op == tsast.KindPlusPlusToken || op == tsast.KindMinusMinusToken {
			return l.incStmts(e)
		}
	case tsast.KindStringLiteral, tsast.KindNumericLiteral, tsast.KindNoSubstitutionTemplateLiteral,
		tsast.KindTrueKeyword, tsast.KindFalseKeyword:
		return nil
	}
	return l.discard(l.raw(e), e)
}

// discard returns the statements that evaluate v, the lowered expression e,
// for its effects only.
func (l *lowerer) discard(v value, e *tsast.Node) []ast.Stmt {
	switch {
	case v.never:
		return []ast.Stmt{l.neverStmt(v, e)}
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
	case typemap.KindNullish:
		return typemap.NullishUndefined.Apply(nil, rep)
	}
	return &ast.CallExpr{Fun: &ast.ParenExpr{X: l.goType(rep, node)}, Args: []ast.Expr{ident("nil")}}
}
