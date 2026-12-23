package lower

import (
	"go/ast"
	"slices"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
)

// Early accesses (WSL-T-0027).
//
// A let, const or class is in its temporal dead zone from the start of its
// block until its declaration has been evaluated, and JavaScript throws a
// ReferenceError for an access in it. tsc reports such an access in the code
// of the block itself, but not one in a function, as it does not know when
// the function runs. Lowering gives a variable that such an access may reach
// an initialization flag, and checks those accesses with it (rt.TDZ):
//
//	function show() { log(x); }      func show() { log(rt.TDZ(x, xInit, "x")) }
//	show();                          show()
//	let x = 1;                       x = 1
//	                                 xInit = true
//
// Which accesses those are rests on one observation: a function runs only if
// some code that ran before it evaluated an expression that yields it: its
// name, for a function declaration, or itself, for an arrow function or a
// method of an object literal; and a member of a class only if that code
// named the class (or a subclass of it). So the functions that may run before
// a declaration ends are among those that are named, directly or through one
// another, by the code of the block up to there. This holds however the
// function is called: by a library function, through a variable, a property
// or an interface, or by a function outside the block that it was passed to.
// An access in any other function, and one in the block's own code, is not
// checked, and a variable without a checked access has no flag. (reach
// computes the set; to be named counts as to be called.)
//
// Only code inside the block counts: a function outside it cannot name one
// inside it, and if it runs the block again, that makes a new variable.
//
// A function that is the initial value of a variable, or part of an object or
// array literal that is, can only be got at through that variable: it counts
// as named where the variable is. So const f = (n) => … f(n - 1) … is not
// checked, nor is a function that only later code uses. The default of a
// parameter property (constructor(public cb = () => x)) can be got at through
// this.cb too once the constructor's body starts, without the parameter's
// name: it also counts as named where the constructor is.
//
// A clause of a switch is a block whose code may be preceded by that of any
// other clause; an access from outside the clause is always checked, since
// the switch may start after the declaration (see switch.go).
//
// The same set answers a second question. A let without an initializer is
// undefined until it is assigned, whatever its type says, which tsc too
// checks only in the block's own code. A read in a function is safe if a
// statement before it, in the function or around it, has assigned the
// variable, or if the function is not among those that may run before the
// end of the first statement of the block that assigns it. If a variable has
// other reads (unset), its Go variable holds undefined too (see declaredRep),
// and they are lowered as reads of a value that may be undefined although
// their type excludes it: as stale reads are (see staleread.go).

// tdzFacts is what the analysis finds.
type tdzFacts struct {
	// early holds the accesses to check, and flagged the variables that
	// have one.
	early   map[*tsast.Node]bool
	flagged map[tsc.Symbol]bool
	// unset holds the reads of a variable declared without an initializer
	// that may come before its first assignment, and mayBeUnset the
	// variables that have one.
	unset      map[*tsast.Node]bool
	mayBeUnset map[tsc.Symbol]bool
	// unsupported holds the uses, one per variable, of a parameter or a loop
	// variable, which has no flag, that may come early (see
	// unsupportedEarly).
	unsupported []*tsast.Node

	// classes maps each class to its declaration, and classRefs to its
	// uses as a value outside its own body.
	classes   map[tsc.Symbol]*tsast.Node
	classRefs map[tsc.Symbol][]*tsast.Node
	// bound holds the functions that are got at only through the variable
	// they are part of the initial value of (or, for a parameter property,
	// also through the object: see call), and boundTo lists them by variable.
	bound   map[*tsast.Node]bool
	boundTo map[tsc.Symbol][]*tsast.Node
}

// findEarly runs the analysis. It needs decls and refs.
func (a *analysis) findEarly(root *tsast.Node) {
	a.tdz = tdzFacts{
		early: map[*tsast.Node]bool{}, flagged: map[tsc.Symbol]bool{},
		unset: map[*tsast.Node]bool{}, mayBeUnset: map[tsc.Symbol]bool{},
		classes: map[tsc.Symbol]*tsast.Node{}, classRefs: map[tsc.Symbol][]*tsast.Node{},
		bound: map[*tsast.Node]bool{}, boundTo: map[tsc.Symbol][]*tsast.Node{},
	}
	f := &a.tdz
	walk(root, func(n *tsast.Node) {
		if n.Kind == tsast.KindClassDeclaration && n.Name() != nil {
			f.classes[a.c.SymbolAtLocation(n.Name())] = n
		}
	})
	walk(root, func(n *tsast.Node) {
		switch n.Kind {
		case tsast.KindIdentifier:
			if tsast.IsDeclarationName(n) && !isShorthandName(n) {
				return
			}
			s := refSymbol(a.c, n)
			if d := f.classes[s]; d != nil && isClassValueUse(n) && !within(n, d) {
				f.classRefs[s] = append(f.classRefs[s], n)
			}
		case tsast.KindVariableDeclaration, tsast.KindBindingElement, tsast.KindParameter:
			if name := n.Name(); name != nil && tsast.IsIdentifier(name) && n.Initializer() != nil {
				s := a.symbolOf(n)
				a.valueFunctions(n.Initializer(), func(fn *tsast.Node) {
					f.bound[fn] = true
					f.boundTo[s] = append(f.boundTo[s], fn)
				})
			}
		}
	})
	a.earlyIn(root, root.AsSourceFile().Statements.Nodes)
	walk(root, func(n *tsast.Node) {
		switch n.Kind {
		case tsast.KindBlock:
			a.earlyIn(n, n.AsBlock().Statements.Nodes)
		case tsast.KindCaseClause, tsast.KindDefaultClause:
			a.earlyIn(n, n.Statements())
		case tsast.KindForStatement, tsast.KindForOfStatement, tsast.KindForInStatement:
			a.earlyInLoop(n)
		}
		if isFunctionNode(n) {
			a.earlyInParameters(n)
		}
	})
}

// valueFunctions calls f on each function that the value of e holds and that
// nothing gets at while e is evaluated: e itself, or a part of the object or
// array literal, or of a branch of the conditional, that e is.
func (a *analysis) valueFunctions(e *tsast.Node, f func(*tsast.Node)) {
	switch e = skipParens(e); e.Kind {
	case tsast.KindArrowFunction:
		f(e)
	case tsast.KindArrayLiteralExpression:
		for _, x := range e.Elements() {
			a.valueFunctions(x, f)
		}
	case tsast.KindConditionalExpression:
		c := e.AsConditionalExpression()
		a.valueFunctions(c.WhenTrue, f)
		a.valueFunctions(c.WhenFalse, f)
	case tsast.KindObjectLiteralExpression:
		for _, p := range e.AsObjectLiteralExpression().Properties.Nodes {
			switch p.Kind {
			case tsast.KindMethodDeclaration, tsast.KindGetAccessor, tsast.KindSetAccessor:
				f(p)
			case tsast.KindPropertyAssignment:
				a.valueFunctions(p.Initializer(), f)
			}
		}
	}
}

// isFunctionNode reports whether n is a function whose code runs when it is
// called, or an instance field, whose initializer runs in the constructor: a
// node that container returns, but for the source file.
func isFunctionNode(n *tsast.Node) bool {
	return n.Kind == tsast.KindFunctionDeclaration || n.Kind == tsast.KindArrowFunction || isFunctionMember(n) || isLiteralMethod(n)
}

// within reports whether n is inside the node outer, and not outer itself.
func within(n, outer *tsast.Node) bool {
	for p := n.Parent; p != nil; p = p.Parent {
		if p == outer {
			return true
		}
	}
	return false
}

// inType reports whether n is part of a type (typeof x), which reads nothing.
func inType(n *tsast.Node) bool {
	for p := n.Parent; p != nil; p = p.Parent {
		if tsast.IsTypeNode(p) {
			return true
		}
		if tsast.IsStatement(p) || isFunctionNode(p) {
			return false
		}
	}
	return false
}

// reach collects the functions inside root that may have run by some point
// in root: those that the code visited so far names, directly or through one
// another (see the top of this file).
type reach struct {
	a    *analysis
	root *tsast.Node
	runs map[*tsast.Node]bool
}

func (a *analysis) newReach(root *tsast.Node) *reach {
	return &reach{a: a, root: root, runs: map[*tsast.Node]bool{}}
}

// visit adds the functions that the code n names where it runs.
func (r *reach) visit(n *tsast.Node) {
	if n == nil {
		return
	}
	f := &r.a.tdz
	switch {
	case tsast.IsTypeNode(n), n.Kind == tsast.KindInterfaceDeclaration, n.Kind == tsast.KindTypeAliasDeclaration:
		return
	case n.Kind == tsast.KindFunctionDeclaration:
		return // where it is named
	case n.Kind == tsast.KindClassDeclaration:
		r.classDeclaration(n)
		return
	case isFunctionNode(n):
		if !f.bound[n] {
			r.call(n)
		}
		return
	case n.Kind == tsast.KindIdentifier:
		if tsast.IsDeclarationName(n) && !isShorthandName(n) {
			return
		}
		s := refSymbol(r.a.c, n)
		if d := r.a.decls[s]; d != nil && d.Kind == tsast.KindFunctionDeclaration {
			r.call(d)
		}
		for _, fn := range f.boundTo[s] {
			r.call(fn)
		}
		if d := f.classes[s]; d != nil {
			r.class(d)
		}
		return
	}
	r.children(n)
}

func (r *reach) children(n *tsast.Node) {
	n.ForEachChild(func(c *tsast.Node) bool {
		r.visit(c)
		return false
	})
}

// call adds the function fn, and those that its code names. A constructor
// also makes the default values of its parameter properties reachable, as
// properties of the object.
func (r *reach) call(fn *tsast.Node) {
	if r.runs[fn] || !within(fn, r.root) {
		return
	}
	r.runs[fn] = true
	r.children(fn)
	if fn.Kind != tsast.KindConstructor {
		return
	}
	for _, p := range fn.Parameters() {
		if tsast.IsParameterPropertyDeclaration(p, fn) {
			for _, f := range r.a.tdz.boundTo[r.a.symbolOf(p)] {
				r.call(f)
			}
		}
	}
}

// class adds the members of the class d and of those it extends.
func (r *reach) class(d *tsast.Node) {
	for d != nil && !r.runs[d] {
		r.runs[d] = true
		for _, m := range d.Members() {
			if isFunctionNode(m) {
				r.call(m)
			}
		}
		var base *tsast.Node
		for _, e := range tsast.GetExtendsHeritageClauseElements(d) {
			base = r.a.tdz.classes[r.a.c.SymbolAtLocation(skipParens(e.Expression()))]
		}
		d = base
	}
}

// classDeclaration evaluates the class declaration d: the initializers of its
// static fields.
func (r *reach) classDeclaration(d *tsast.Node) {
	for _, m := range d.Members() {
		if isFunctionNode(m) {
			continue
		}
		walk(m, func(n *tsast.Node) {
			if n.Kind == tsast.KindThisKeyword || n.Kind == tsast.KindSuperKeyword {
				r.class(d)
			}
		})
		r.children(m)
	}
}

// declare evaluates the declaration d of a variable, a parameter or a pattern's
// element, and calls declared for each name that it declares, once the name has
// its value.
func (r *reach) declare(d *tsast.Node, declared func(d *tsast.Node)) {
	r.visit(d.Initializer())
	name := d.Name()
	switch {
	case name == nil: // a hole in an array pattern
	case tsast.IsBindingPattern(name):
		for _, e := range name.AsBindingPattern().Elements.Nodes {
			if e.Kind == tsast.KindBindingElement {
				r.declare(e, declared)
			}
		}
	default:
		declared(d)
	}
}

// earlyIn finds the early accesses to the variables and classes that the
// statements stmts of block declare, and the reads that may come before their
// first assignment.
func (a *analysis) earlyIn(block *tsast.Node, stmts []*tsast.Node) {
	f := &a.tdz
	if !a.declaresCaptured(stmts) {
		return
	}
	root := block
	if isClause(block) {
		root = block.Parent
	}
	r := a.newReach(root)
	if isClause(block) {
		for _, c := range root.AsCaseBlock().Clauses.Nodes {
			if c != block {
				r.children(c)
			} else if c.Kind == tsast.KindCaseClause {
				r.visit(c.AsCaseClause().Expression)
			}
		}
	}
	// Variables that no statement so far has assigned, with their reads that
	// are not known to be safe.
	type pending struct {
		s     tsc.Symbol
		reads []*tsast.Node
	}
	var unassigned []pending
	for _, stmt := range stmts {
		switch stmt.Kind {
		case tsast.KindVariableStatement:
			for _, d := range declarations(stmt.AsVariableStatement().DeclarationList) {
				r.declare(d, func(d *tsast.Node) {
					s := a.symbolOf(d)
					for _, ref := range a.refs[s] {
						if r.runs[container(ref)] && !inType(ref) && !unreachable(ref) {
							f.early[ref], f.flagged[s] = true, true
						}
					}
				})
				if reads := a.unprovenReads(d, block); len(reads) > 0 {
					unassigned = append(unassigned, pending{a.symbolOf(d), reads})
				}
			}
			continue
		case tsast.KindClassDeclaration:
			r.visit(stmt)
			s := a.c.SymbolAtLocation(stmt.Name())
			for _, ref := range f.classRefs[s] {
				if r.runs[container(ref)] {
					f.early[ref], f.flagged[s] = true, true
				}
			}
			continue
		}
		r.visit(stmt)
		rest := unassigned[:0]
		for _, p := range unassigned {
			if !a.assigns(stmt, p.s) {
				rest = append(rest, p)
				continue
			}
			for _, ref := range p.reads {
				if r.runs[container(ref)] || inStaticField(ref) {
					a.markUnset(p.s, ref)
				}
			}
		}
		unassigned = rest
	}
	for _, p := range unassigned {
		for _, ref := range p.reads {
			a.markUnset(p.s, ref)
		}
	}
}

func (a *analysis) markUnset(s tsc.Symbol, ref *tsast.Node) {
	a.tdz.unset[ref], a.tdz.mayBeUnset[s] = true, true
}

// declaresCaptured reports whether one of the statements declares a variable
// or a class that some function (or static field) uses.
func (a *analysis) declaresCaptured(stmts []*tsast.Node) bool {
	for _, stmt := range stmts {
		switch stmt.Kind {
		case tsast.KindVariableStatement:
			for _, vd := range declarations(stmt.AsVariableStatement().DeclarationList) {
				for _, d := range boundNames(vd) {
					for _, ref := range a.refs[a.symbolOf(d)] {
						if container(ref) != container(d) || inStaticField(ref) {
							return true
						}
					}
				}
			}
		case tsast.KindClassDeclaration:
			if len(a.tdz.classRefs[a.c.SymbolAtLocation(stmt.Name())]) > 0 {
				return true
			}
		}
	}
	return false
}

// inStaticField reports whether n is in the initializer of a static field and
// not in a function there: code of the block that tsc's check for
// assignments does not follow.
func inStaticField(n *tsast.Node) bool {
	for p := n.Parent; p != nil && !isFunctionNode(p); p = p.Parent {
		if p.Kind == tsast.KindPropertyDeclaration {
			return true
		}
	}
	return false
}

// earlyInLoop finds the early accesses to the variables of the loop n.
func (a *analysis) earlyInLoop(n *tsast.Node) {
	if n.Kind == tsast.KindForStatement {
		// Accesses in the initializers: see forStmt.
		if init := n.AsForStatement().Initializer; init != nil && init.Kind == tsast.KindVariableDeclarationList {
			for _, d := range declarations(init) {
				for _, ref := range a.unprovenReads(d, n) {
					a.markUnset(a.symbolOf(d), ref)
				}
			}
		}
		return
	}
	loop := n.AsForInOrOfStatement()
	if loop.Initializer.Kind != tsast.KindVariableDeclarationList {
		return
	}
	r := a.newReach(n)
	for _, vd := range declarations(loop.Initializer) {
		for _, d := range boundNames(vd) {
			// The loop's operand sees variables that never get a value.
			for _, ref := range a.refs[a.symbolOf(d)] {
				if within(ref, loop.Expression) && !inType(ref) {
					a.tdz.unsupported = append(a.tdz.unsupported, ref)
					break
				}
			}
		}
		a.unsupportedEarly(r, []*tsast.Node{vd})
	}
}

// earlyInParameters finds the early accesses to the parameters of the
// function n, from the default values.
func (a *analysis) earlyInParameters(n *tsast.Node) {
	if n.Kind == tsast.KindPropertyDeclaration {
		return
	}
	r := a.newReach(n)
	a.unsupportedEarly(r, n.Parameters())
}

// unsupportedEarly records, for each name that the declarations ds declare, a
// parameter or a loop variable, the first use of it in a function that may
// run before the name has its value, or that is written in the default value
// of a name before it, where Go has no variable for it yet.
func (a *analysis) unsupportedEarly(r *reach, ds []*tsast.Node) {
	var earlier []*tsast.Node // the initial and default values evaluated so far
	var declare func(d *tsast.Node)
	declare = func(d *tsast.Node) {
		init := d.Initializer()
		r.visit(init)
		name := d.Name()
		if name != nil && tsast.IsIdentifier(name) {
			for _, ref := range a.refs[a.symbolOf(d)] {
				if !inType(ref) && (r.runs[container(ref)] || slices.ContainsFunc(earlier, func(e *tsast.Node) bool { return within(ref, e) })) {
					a.tdz.unsupported = append(a.tdz.unsupported, ref)
					break
				}
			}
		}
		if init != nil {
			earlier = append(earlier, init)
		}
		if name != nil && tsast.IsBindingPattern(name) {
			for _, e := range name.AsBindingPattern().Elements.Nodes {
				if e.Kind == tsast.KindBindingElement {
					declare(e)
				}
			}
		}
	}
	for _, d := range ds {
		declare(d)
	}
}

// --- Assignments ---

// unprovenReads returns the reads, in functions, of the variable that d
// declares in block without an initializer, which no statement before the read
// is known to have assigned. It is empty if the variable's type has
// undefined.
func (a *analysis) unprovenReads(d, block *tsast.Node) []*tsast.Node {
	if d.Initializer() != nil || !tsast.IsIdentifier(d.Name()) {
		return nil
	}
	s := a.symbolOf(d)
	if !excludesUndefined(a.c.TypeOfSymbol(s)) {
		return nil
	}
	var out []*tsast.Node
	for _, ref := range a.refs[s] {
		if container(ref) == container(d) && !inStaticField(ref) || inType(ref) || unreachable(ref) {
			continue // tsc checks the first
		}
		if _, plain := writeKind(ref); !plain && !a.assignedBefore(ref, s, block) {
			out = append(out, ref)
		}
	}
	return out
}

// excludesUndefined reports whether undefined is not a value of the type t.
func excludesUndefined(t tsc.Type) bool {
	switch t.Kind() {
	case tsc.KindInvalid, tsc.KindAny, tsc.KindUnknown, tsc.KindUndefined, tsc.KindVoid, tsc.KindNever:
		return false
	}
	for _, m := range t.UnionMembers() {
		if !excludesUndefined(m) {
			return false
		}
	}
	return true
}

// assignedBefore reports whether a statement before the reference ref, in the
// same function or, for an arrow function or a method of an object literal,
// before the function was created, assigns the variable s of block.
func (a *analysis) assignedBefore(ref *tsast.Node, s tsc.Symbol, block *tsast.Node) bool {
	for n := ref; n != block && n.Parent != nil; n = n.Parent {
		if isFunctionNode(n) && n.Kind != tsast.KindArrowFunction && !isLiteralMethod(n) {
			return false // called at any time after its block was entered
		}
		var stmts []*tsast.Node
		switch p := n.Parent; {
		case p.Kind == tsast.KindBlock:
			stmts = p.AsBlock().Statements.Nodes
		case p.Kind == tsast.KindSourceFile:
			stmts = p.AsSourceFile().Statements.Nodes
		case isClause(p):
			stmts = p.Statements()
		}
		for _, stmt := range stmts {
			if stmt == n {
				break
			}
			if a.assigns(stmt, s) {
				return true
			}
		}
	}
	return false
}

// assigns reports whether the variable s is assigned wherever the statement
// n has completed normally. It knows the common forms only: an assignment
// whose target, or a target of whose pattern, is s, also as the value of
// another assignment, in the statements that always run it. An assignment
// inside a pattern's default value may not run, and does not count.
func (a *analysis) assigns(n *tsast.Node, s tsc.Symbol) bool {
	if n == nil {
		return false
	}
	switch n.Kind {
	case tsast.KindExpressionStatement:
		e := skipParens(n.Expression())
		for e.Kind == tsast.KindBinaryExpression && e.AsBinaryExpression().OperatorToken.Kind == tsast.KindEqualsToken {
			b := e.AsBinaryExpression()
			if a.isTarget(b.Left, s) {
				return true
			}
			e = skipParens(b.Right)
		}
	case tsast.KindBlock:
		for _, stmt := range n.AsBlock().Statements.Nodes {
			if a.assigns(stmt, s) || leaves(stmt) {
				return true
			}
		}
	case tsast.KindIfStatement:
		i := n.AsIfStatement()
		return i.ElseStatement != nil && (a.assigns(i.ThenStatement, s) || leaves(i.ThenStatement)) &&
			(a.assigns(i.ElseStatement, s) || leaves(i.ElseStatement))
	case tsast.KindTryStatement:
		t := n.AsTryStatement()
		if t.FinallyBlock != nil && a.assigns(t.FinallyBlock, s) {
			return true
		}
		return a.assigns(t.TryBlock, s) && (t.CatchClause == nil || a.assigns(t.CatchClause.AsCatchClause().Block, s))
	}
	return false
}

// isTarget reports whether the variable s is the assignment target t, or one
// of the targets of the pattern t.
func (a *analysis) isTarget(t *tsast.Node, s tsc.Symbol) bool {
	switch t = skipParens(t); t.Kind {
	case tsast.KindIdentifier:
		return refSymbol(a.c, t) == s
	case tsast.KindBinaryExpression: // a target with a default value
		return a.isTarget(t.AsBinaryExpression().Left, s)
	case tsast.KindSpreadElement, tsast.KindSpreadAssignment:
		return a.isTarget(t.Expression(), s)
	case tsast.KindPropertyAssignment:
		return a.isTarget(t.Initializer(), s)
	case tsast.KindShorthandPropertyAssignment:
		return refSymbol(a.c, t.Name()) == s
	case tsast.KindArrayLiteralExpression:
		return slices.ContainsFunc(t.Elements(), func(e *tsast.Node) bool { return a.isTarget(e, s) })
	case tsast.KindObjectLiteralExpression:
		return slices.ContainsFunc(t.AsObjectLiteralExpression().Properties.Nodes, func(e *tsast.Node) bool { return a.isTarget(e, s) })
	}
	return false
}

// leaves reports whether the statement n is a jump out of the statements
// around it.
func leaves(n *tsast.Node) bool {
	switch n.Kind {
	case tsast.KindReturnStatement, tsast.KindThrowStatement, tsast.KindBreakStatement, tsast.KindContinueStatement:
		return true
	}
	return false
}

// --- Lowering ---

// initFlag gives the variable s, whose Go name is name, an initialization
// flag, if it needs one, and returns the flag's name, else "".
func (l *lowerer) initFlag(s tsc.Symbol, name string) string {
	if !l.a.tdz.flagged[s] && !l.a.crossClause[s] || isNeverVar(l.c, s) {
		return ""
	}
	flag := l.scope.Fresh(name + "Init")
	l.tdz[s] = flag
	return flag
}

// tdzFlag returns the initialization flag to check at the reference ref to
// the variable s, or "" if there is none to check.
func (l *lowerer) tdzFlag(s tsc.Symbol, ref *tsast.Node) string {
	flag, ok := l.tdz[s]
	if !ok || !l.a.tdz.early[ref] && !(l.a.crossClause[s] && !inClauseBody(ref, clauseOf(l.a.decls[s]))) {
		return ""
	}
	return flag
}

// tdzCheck returns x, an access to the variable named by ref that is checked
// with flag, wrapped in rt.TDZ: the value read, or the value stored.
func tdzCheck(x ast.Expr, flag string, ref *tsast.Node) ast.Expr {
	return rtCall("TDZ", x, ident(flag), strLit(ref.Text()))
}

// isChecked reports whether the reference n, to a variable or a class, throws
// if it comes early.
func (l *lowerer) isChecked(n *tsast.Node) bool {
	return tsast.IsIdentifier(n) && (l.a.tdz.early[n] || l.tdzFlag(refSymbol(l.c, n), n) != "")
}

// rejectEarly reports the uses of variables without a flag that may come
// early, and reports whether there is one.
func (l *lowerer) rejectEarly() bool {
	for _, ref := range l.a.tdz.unsupported {
		l.unsupported(ref, "A function that uses the parameter or loop variable '%s' and is created before '%s' has its value is not supported yet: JavaScript throws a ReferenceError if it runs too early. Create the function in the body instead.", ref.Text(), ref.Text())
	}
	return len(l.a.tdz.unsupported) > 0
}

// mayBeUnset reports whether the variable s, whose type excludes undefined,
// may be read before it is assigned (see the top of this file).
func (l *lowerer) mayBeUnset(s tsc.Symbol) bool { return l.a.tdz.mayBeUnset[s] }
