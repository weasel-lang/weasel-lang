package lower

import (
	"slices"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
)

// analysis holds facts about the program's variables and functions that
// lowering needs before it lowers any statement:
//
//   - every reference to each declaration, and whether it reads the value;
//   - which nested function declarations are hoisted (declared and assigned
//     at the top of their block, because they are used before the
//     declaration or recursively) and which are lowered in place;
//   - which variables are declared ahead (at the top of their block, or at
//     package level for top-level variables), because they are used before
//     their declaration, by a hoisted function, or by a top-level function;
//   - which variables are assigned by a function other than the one
//     declaring them (closureWritten), which any call may change;
//   - which variables declared in a case clause of a switch are used
//     outside that clause (crossClause);
//   - which accesses may come before the variable's declaration has run or
//     before its first assignment (tdz).
type analysis struct {
	c *tsc.Checker
	// decls maps the symbol of each variable, parameter and function the
	// program declares to its declaration.
	decls map[tsc.Symbol]*tsast.Node
	// refs lists the references to each declared symbol, in source order.
	refs map[tsc.Symbol][]*tsast.Node
	// reads counts the references that read the value: all but the targets
	// of a plain '=' assignment and those in unreachable code.
	reads map[tsc.Symbol]int
	// closureWritten holds the variables assigned in a function other than
	// the one that declares them.
	closureWritten map[tsc.Symbol]bool
	// hoisted holds the nested function declarations lowered at the top of
	// their block.
	hoisted map[*tsast.Node]bool
	// ahead holds the variables declared at the top of their block (or at
	// package level).
	ahead map[tsc.Symbol]bool
	// crossClause holds the variables declared directly in a case or
	// default clause of a switch that are referenced outside the clause's
	// statements: in another clause, or in a case expression. JavaScript
	// gives the whole switch one scope, Go each clause its own, so they are
	// declared before the Go switch (see switchStmt).
	crossClause map[tsc.Symbol]bool
	// tdz holds the accesses that may come before the declaration or the
	// first assignment (see tdz.go).
	tdz tdzFacts
}

// heap stands for the properties of every object in the sets of variables
// that mayWrite and readsUnordered return: a read of a property (o.p, the
// field o.P) is a memory read that Go does not order with the calls around
// it, as a variable read is, and any call that runs program code (see
// runsProgramCode) may write a property.
var heap tsc.Symbol

// refSymbol returns the symbol that the identifier n refers to: for the name
// of a shorthand property assignment ({ x }), the variable it reads.
func refSymbol(c *tsc.Checker, n *tsast.Node) tsc.Symbol {
	if p := n.Parent; p != nil && p.Kind == tsast.KindShorthandPropertyAssignment && p.Name() == n {
		return c.ShorthandAssignmentValueSymbol(p)
	}
	return c.SymbolAtLocation(n)
}

// isShorthandName reports whether n is the name of a shorthand property
// assignment, which is a declaration name (of the property) and a reference
// (to the variable) at once.
func isShorthandName(n *tsast.Node) bool {
	p := n.Parent
	return p != nil && p.Kind == tsast.KindShorthandPropertyAssignment && p.Name() == n
}

// isConsoleCallee reports whether callee is a member of the global console
// (console.log, console.error), which calls no program code.
func (a *analysis) isConsoleCallee(callee *tsast.Node) bool {
	if callee.Kind != tsast.KindPropertyAccessExpression {
		return false
	}
	recv := callee.Expression()
	return tsast.IsIdentifier(recv) && recv.Text() == "console" && a.decls[a.c.SymbolAtLocation(recv)] == nil
}

func analyze(c *tsc.Checker, file *tsast.SourceFile) *analysis {
	a := &analysis{
		c:              c,
		decls:          map[tsc.Symbol]*tsast.Node{},
		refs:           map[tsc.Symbol][]*tsast.Node{},
		reads:          map[tsc.Symbol]int{},
		closureWritten: map[tsc.Symbol]bool{},
		hoisted:        map[*tsast.Node]bool{},
		ahead:          map[tsc.Symbol]bool{},
		crossClause:    map[tsc.Symbol]bool{},
	}
	root := file.AsNode()

	// Declarations first: a reference may come before its declaration.
	var functions, variables []*tsast.Node
	walk(root, func(n *tsast.Node) {
		switch n.Kind {
		case tsast.KindVariableDeclaration, tsast.KindParameter, tsast.KindFunctionDeclaration, tsast.KindBindingElement:
			name := n.Name()
			if name == nil || !tsast.IsIdentifier(name) {
				return // a destructuring pattern: its binding elements declare the names
			}
			if s := c.DeclarationSymbol(n); !s.IsZero() {
				a.decls[s] = n
				if n.Kind == tsast.KindParameter && tsast.IsParameterPropertyDeclaration(n, n.Parent) {
					a.reads[s]++ // the constructor assigns it to its property
				}
			}
			switch {
			case n.Kind == tsast.KindFunctionDeclaration:
				functions = append(functions, n)
			case n.Kind == tsast.KindVariableDeclaration, n.Kind == tsast.KindBindingElement && variableOf(n) != nil:
				variables = append(variables, n)
			}
		}
	})

	// References.
	walk(root, func(n *tsast.Node) {
		if !tsast.IsIdentifier(n) || tsast.IsDeclarationName(n) && !isShorthandName(n) {
			return
		}
		s := refSymbol(c, n)
		decl, ok := a.decls[s]
		if !ok {
			return
		}
		a.refs[s] = append(a.refs[s], n)
		write, plain := writeKind(n)
		if !plain && !unreachable(n) {
			a.reads[s]++
		}
		if write && container(n) != declContainer(decl) {
			a.closureWritten[s] = true
		}
	})

	// Hoisting: a nested function declaration is hoisted if it is
	// referenced before its end (counting a reference inside a hoisted
	// function as made at the top of that function's block). Hoisting one
	// function can move references to another, hence the fixed point.
	for changed := true; changed; {
		changed = false
		for _, f := range functions {
			if a.hoisted[f] || isTopLevel(f) {
				continue
			}
			if a.usedBefore(a.symbolOf(f), f.Parent, f.End()) {
				a.hoisted[f] = true
				changed = true
			}
		}
	}

	a.findEarly(root)

	// Variables declared ahead.
	for _, v := range variables {
		stmt := declStatement(v)
		if stmt == nil || stmt.Kind != tsast.KindVariableStatement {
			continue // a loop variable: its scope is the loop
		}
		s := a.symbolOf(v)
		if c := stmt.Parent; isClause(c) {
			for _, r := range a.refs[s] {
				if !inClauseBody(r, c) && !unreachable(r) {
					a.crossClause[s] = true
					break
				}
			}
		}
		if isTopLevel(stmt) && tsast.HasSyntacticModifier(stmt, tsast.ModifierFlagsExport) ||
			a.tdz.flagged[s] || a.usedBefore(s, stmt.Parent, v.End()) || v.Kind == tsast.KindBindingElement && a.usedIn(s, variableOf(v).Initializer()) {
			a.ahead[s] = true
		}
	}
	return a
}

// isClause reports whether n is a case or default clause.
func isClause(n *tsast.Node) bool {
	return n != nil && (n.Kind == tsast.KindCaseClause || n.Kind == tsast.KindDefaultClause)
}

// inClauseBody reports whether the node n is inside one of the statements of
// the case or default clause c (not in its case expression).
func inClauseBody(n, c *tsast.Node) bool {
	for p := n; p.Parent != nil; p = p.Parent {
		if p.Parent == c {
			return c.Kind == tsast.KindDefaultClause || p != c.AsCaseClause().Expression
		}
	}
	return false
}

// clauseOf returns the case or default clause whose statements declare the
// variable decl directly, or nil.
func clauseOf(decl *tsast.Node) *tsast.Node {
	if stmt := declStatement(decl); stmt != nil && isClause(stmt.Parent) {
		return stmt.Parent
	}
	return nil
}

// variableOf returns the variable declaration that declares decl: decl
// itself, or for a binding element of a destructuring pattern the
// declaration whose pattern holds it; nil for a parameter's binding element.
func variableOf(decl *tsast.Node) *tsast.Node {
	for n := decl; n != nil; n = n.Parent {
		switch n.Kind {
		case tsast.KindVariableDeclaration:
			return n
		case tsast.KindBindingElement, tsast.KindObjectBindingPattern, tsast.KindArrayBindingPattern:
		default:
			return nil
		}
	}
	return nil
}

// declStatement returns the statement (a variable statement, for or for…of
// loop, or catch clause) of the variable declaration that declares decl (see
// variableOf), or nil.
func declStatement(decl *tsast.Node) *tsast.Node {
	v := variableOf(decl)
	if v == nil || v.Parent == nil {
		return nil
	}
	if v.Parent.Kind == tsast.KindCatchClause {
		return v.Parent
	}
	return v.Parent.Parent // VariableDeclaration → list → statement
}

// symbolOf returns the symbol a declaration declares.
func (a *analysis) symbolOf(decl *tsast.Node) tsc.Symbol {
	return a.c.DeclarationSymbol(decl)
}

// usedBefore reports whether the symbol s, declared in block, has a
// reference whose effective position (see effectivePos) is before end.
func (a *analysis) usedBefore(s tsc.Symbol, block *tsast.Node, end int) bool {
	for _, r := range a.refs[s] {
		if a.effectivePos(r, block) < end {
			return true
		}
	}
	return false
}

// usedIn reports whether the expression e has a reference to the symbol s: a
// function in the initializer of the pattern that declares s.
func (a *analysis) usedIn(s tsc.Symbol, e *tsast.Node) bool {
	return e != nil && slices.ContainsFunc(a.refs[s], func(r *tsast.Node) bool { return within(r, e) })
}

// effectivePos returns where the Go code for the reference r runs, as a
// position in the TypeScript source, for a declaration in block: r's own
// position, unless r is inside a function that is hoisted (to the top of its
// block) or is a top-level function (a Go package-level function, which can
// run at any time).
func (a *analysis) effectivePos(r, block *tsast.Node) int {
	pos := r.Pos()
	for n := r.Parent; n != nil && n != block; n = n.Parent {
		if n.Kind == tsast.KindFunctionDeclaration && (a.hoisted[n] || isTopLevel(n)) {
			pos = min(pos, n.Parent.Pos())
		}
		if isFunctionMember(n) && n.Parent != nil && n.Parent.Parent != nil {
			// A Go method or function of a top-level class (see
			// classes.go), which can run at any time.
			pos = min(pos, n.Parent.Parent.Pos())
		}
	}
	return pos
}

// isConst reports whether the symbol cannot be assigned: a const variable or
// a function declaration.
func (a *analysis) isConst(s tsc.Symbol) bool {
	d := a.decls[s]
	switch {
	case d == nil:
		return true
	case d.Kind == tsast.KindFunctionDeclaration:
		return true
	case d.Kind == tsast.KindVariableDeclaration, d.Kind == tsast.KindBindingElement:
		v := variableOf(d)
		return v != nil && v.Parent.Flags&tsast.NodeFlagsConst != 0
	}
	return false
}

// mayWrite returns the variables that evaluating the expression n may
// assign: those it assigns itself, and, if it runs program code (see
// runsProgramCode), every variable that some function assigns
// (closureWritten). It includes heap if n may write a property or a tuple's
// element: if it assigns one, or runs program code.
func (a *analysis) mayWrite(n *tsast.Node) map[tsc.Symbol]bool {
	out := map[tsc.Symbol]bool{}
	calls := false
	walkExpr(n, func(e *tsast.Node) bool {
		if isLiteralMethod(e) {
			return false // defining a method runs none of it
		}
		switch e.Kind {
		case tsast.KindArrowFunction:
			return false // defining a function runs none of it
		case tsast.KindCallExpression:
			if a.runsProgramCode(e) {
				calls = true
				out[heap] = true
			}
		case tsast.KindNewExpression:
			calls = true // a constructor of the program, or of an error, which calls none but is harmless
			out[heap] = true
		case tsast.KindPropertyAccessExpression:
			if write, _ := writeKind(e); write && !isDictAccess(a.c, e) {
				out[heap] = true // (a dictionary's is written by a call, as an array's element is)
			}
			if classAccess(a.c, e) == accessAccessor || isIfaceType(a.c, a.c.TypeAtLocation(e.Expression())) {
				calls = true // a getter or setter (of a class, or of an interface's object)
				out[heap] = true
			}
		case tsast.KindElementAccessExpression:
			// An element of a tuple is a field. (An array's is written by
			// a call, Set, which Go orders with the calls that read it.)
			if write, _ := writeKind(e); write && isTupleType(a.c, a.c.TypeAtLocation(e.Expression())) {
				out[heap] = true
			}
		case tsast.KindIdentifier:
			if write, _ := writeKind(e); write {
				if s := a.c.SymbolAtLocation(e); a.decls[s] != nil {
					out[s] = true
				}
			}
		}
		return true
	})
	if calls {
		for s := range a.closureWritten {
			out[s] = true
		}
	}
	return out
}

// runsProgramCode reports whether the call n may run code of the program: a
// function, method or function value of the program, or a library function
// that is given one to call (xs.map(f), m.forEach(f), Array.from(ys, f)). It
// is true unless the library declares the callee and no parameter that gets
// an argument may be a function: push, m.get and Math.max run no program
// code, also where the elements are functions (xs.push(f)), as a parameter
// of the type T is one that the library cannot call. So a library function
// supported later counts without being listed here. (The set methods and the
// functions that take an iterable call methods of their argument, but the
// subset accepts only the library's own objects there.)
//
// A library function that runs no program code assigns no variable and no
// property that Go reads as a field (heap): it changes at most the inside of
// an array, a map, a set or a dictionary, which Go reads through calls. (The
// conversion of an object to a string runs none either: the subset has no
// toString or valueOf of the program's own.)
func (a *analysis) runsProgramCode(n *tsast.Node) bool {
	callee := skipParens(n.Expression())
	if a.isConsoleCallee(callee) {
		return false
	}
	name := callee
	if callee.Kind == tsast.KindPropertyAccessExpression {
		name = callee.Name()
		if a.mayBeFunction(a.c.TypeAtLocation(callee.Expression())) {
			return true // f.call(…)
		}
	} else if !tsast.IsIdentifier(callee) {
		return true
	}
	if !a.c.SymbolAtLocation(name).IsStandardLibrary() {
		return true
	}
	// The signature as the library declares it, in which an element is a T.
	decl := a.c.ResolvedSignature(n).Declaration()
	if decl == nil {
		return true
	}
	sig := a.c.SignatureFromDeclaration(decl)
	args, spread := n.Arguments(), false // a spread's elements may reach any parameter
	for _, arg := range args {
		spread = spread || arg.Kind == tsast.KindSpreadElement
	}
	for i := range sig.Parameters() {
		if !spread && i >= len(args) {
			break // it and those after it get no argument
		}
		t := a.c.TypeOfParameter(sig, i)
		if k := t.Kind(); (k == tsc.KindAny || k == tsc.KindUnknown) && !spread && !sig.HasRestParameter() {
			t = a.c.TypeAtLocation(args[i]) // String(x), of a parameter that takes anything
		}
		if a.mayBeFunction(t) {
			return true
		}
	}
	return false
}

// mayBeFunction reports whether a value of type t may be a function: t, or a
// member of the union t, can be called, or t says nothing about its values.
func (a *analysis) mayBeFunction(t tsc.Type) bool {
	if k := t.Kind(); k == tsc.KindInvalid || k == tsc.KindAny || k == tsc.KindUnknown {
		return true
	}
	for _, m := range t.UnionMembers() {
		if a.mayBeFunction(m) {
			return true
		}
	}
	return len(a.c.CallSignatures(t)) > 0
}

// readsUnordered returns the variables that the Go code for the expression n
// reads outside a function call. Go evaluates the calls in an expression in
// order, but leaves open when it reads a variable relative to them (and gc
// reads it after a later call); a read that the lowering puts inside a call
// (an argument, a method receiver) happens at that call. Constants are
// left out: nothing can change them.
//
// A property of a data shape is read outside a call (o.P), so the result
// includes heap and the variables of the object's expression; so does an
// element of a tuple. The message and name of an error are read so too.
func (a *analysis) readsUnordered(n *tsast.Node) map[tsc.Symbol]bool {
	out := map[tsc.Symbol]bool{}
	var visit func(e *tsast.Node) bool
	visit = func(e *tsast.Node) bool {
		if isLiteralMethod(e) {
			return false
		}
		switch e.Kind {
		case tsast.KindPropertyAccessExpression:
			switch classAccess(a.c, e) {
			case accessNone:
				if isShapeType(a.c, a.c.TypeAtLocation(e.Expression())) {
					out[heap] = true
					walkExpr(e.Expression(), visit)
				} else if a.isErrorField(e) {
					walkExpr(e.Expression(), visit) // e.Message, which nothing assigns, but e may be
				}
			case accessStatic:
				out[heap] = true // a static field: a package-level variable
			default:
				// A field (o.x), or the receiver of a method or getter
				// call, which a later argument may change.
				out[heap] = true
				walkExpr(e.Expression(), visit)
			}
			return false
		case tsast.KindShorthandPropertyAssignment:
			if s := a.c.ShorthandAssignmentValueSymbol(e); a.decls[s] != nil && !a.isConst(s) {
				out[s] = true
			}
			return false
		case tsast.KindElementAccessExpression:
			if isTupleType(a.c, a.c.TypeAtLocation(e.Expression())) {
				out[heap] = true // t[0] is the field t.V0
				walkExpr(e.Expression(), visit)
			}
			return false
		case tsast.KindCallExpression,
			tsast.KindArrowFunction, tsast.KindPostfixUnaryExpression,
			tsast.KindSpreadElement: // xs.Spread(), rt.SpreadMap(xs, …)
			return false
		case tsast.KindPrefixUnaryExpression:
			switch e.AsPrefixUnaryExpression().Operator {
			case tsast.KindTildeToken, tsast.KindPlusPlusToken, tsast.KindMinusMinusToken:
				return false
			}
		case tsast.KindBinaryExpression:
			switch op := e.AsBinaryExpression().OperatorToken.Kind; {
			case op == tsast.KindPercentToken, op == tsast.KindAsteriskAsteriskToken, tsast.IsAssignmentOperator(op):
				return false
			case op == tsast.KindAmpersandToken, op == tsast.KindBarToken, op == tsast.KindCaretToken,
				op == tsast.KindLessThanLessThanToken, op == tsast.KindGreaterThanGreaterThanToken,
				op == tsast.KindGreaterThanGreaterThanGreaterThanToken:
				return false // the operands are arguments of rt.ToInt32 and rt.ToUint32
			}
		case tsast.KindIdentifier:
			if s := refSymbol(a.c, e); a.decls[s] != nil && !a.isConst(s) {
				out[s] = true
			}
		}
		return true
	}
	walkExpr(n, visit)
	return out
}

// isErrorField reports whether the property access n reads the message or
// name of an error, a field of the rt.Error (see lowerer.errorMember). (Those
// of an object of a subclass of Error are fields of a class: see
// classAccess.)
func (a *analysis) isErrorField(n *tsast.Node) bool {
	name := n.Name().Text()
	return (name == "message" || name == "name") && a.c.SymbolAtLocation(n.Name()).IsStandardLibrary()
}

// writeKind reports whether the identifier (or property access) n is
// assigned (the target of an assignment, compound assignment, ++ or --, also
// as a target in a destructuring assignment such as [a, o.p] = xs), and
// whether it is the target of a plain '=' assignment, which does not read
// it.
func writeKind(n *tsast.Node) (write, plain bool) {
	if n.Parent == nil {
		return false, false
	}
	t := tsast.GetAssignmentTarget(n)
	if t == nil {
		return false, false
	}
	switch t.Kind {
	case tsast.KindBinaryExpression:
		return true, t.AsBinaryExpression().OperatorToken.Kind == tsast.KindEqualsToken
	case tsast.KindForInStatement, tsast.KindForOfStatement:
		return true, true
	}
	return true, false
}

// unreachable reports whether n is in a statement that the binder found
// unreachable (after a return, break or continue, or after an if whose
// branches all end so): lowering leaves such statements out (see
// lowerer.block), so references there do not count as reads.
func unreachable(n *tsast.Node) bool {
	for p := n; p != nil; p = p.Parent {
		if p.Flags&tsast.NodeFlagsUnreachable != 0 {
			return true
		}
		switch p.Kind {
		case tsast.KindFunctionDeclaration, tsast.KindArrowFunction, tsast.KindSourceFile:
			return false
		}
		if isFunctionMember(p) || isLiteralMethod(p) {
			return false
		}
	}
	return false
}

// container returns the function (declaration or arrow function) or source
// file that n is in.
func container(n *tsast.Node) *tsast.Node {
	for p := n.Parent; p != nil; p = p.Parent {
		switch p.Kind {
		case tsast.KindFunctionDeclaration, tsast.KindArrowFunction, tsast.KindSourceFile:
			return p
		}
		if isFunctionMember(p) || isLiteralMethod(p) {
			return p
		}
	}
	return nil
}

// isFunctionMember reports whether n is a class member whose code is a Go
// function of its own (see classes.go): a method, a constructor, an
// accessor, or an instance field, whose initializer runs in the
// constructor. A static field's initializer runs in the top-level code.
func isFunctionMember(n *tsast.Node) bool {
	switch n.Kind {
	case tsast.KindMethodDeclaration:
		return !isLiteralMethod(n)
	case tsast.KindConstructor, tsast.KindGetAccessor, tsast.KindSetAccessor:
		return true
	case tsast.KindPropertyDeclaration:
		return !tsast.HasStaticModifier(n)
	}
	return false
}

// isLiteralMethod reports whether n is a method of an object literal
// (o = { m() { … } }): a function value, created where the literal is
// evaluated, as an arrow function is.
func isLiteralMethod(n *tsast.Node) bool {
	return n.Kind == tsast.KindMethodDeclaration && n.Parent != nil && n.Parent.Kind == tsast.KindObjectLiteralExpression
}

// memberAccess classifies a property access as classAccess does.
type memberAccess int

const (
	accessNone     memberAccess = iota // not a member of a class
	accessField                        // a field of an object
	accessMethod                       // a method of an object
	accessAccessor                     // a getter or setter of an object
	accessStatic                       // a static field or method of a class
)

// classAccess classifies the property access n by what it reaches: a
// member of an object of a class, a static member of a class (C.x), or
// neither.
func classAccess(c *tsc.Checker, n *tsast.Node) memberAccess {
	if n.Kind != tsast.KindPropertyAccessExpression {
		return accessNone
	}
	recv := skipParens(n.Expression())
	if tsast.IsIdentifier(recv) && c.SymbolAtLocation(recv).IsClass() {
		return accessStatic
	}
	if !isClassType(c, c.TypeAtLocation(recv)) {
		return accessNone
	}
	switch s := c.SymbolAtLocation(n.Name()); {
	case s.IsMethod():
		return accessMethod
	case s.IsAccessor():
		return accessAccessor
	}
	return accessField
}

// isClassType reports whether t is the instance type of a class (or the
// this type of one), possibly with null or undefined.
func isClassType(c *tsc.Checker, t tsc.Type) bool {
	if members := t.UnionMembers(); members != nil {
		found := false
		for _, m := range members {
			switch k := m.Kind(); {
			case k == tsc.KindUndefined || k == tsc.KindNull:
			case isClassType(c, m):
				found = true
			default:
				return false
			}
		}
		return found
	}
	if t.IsThisType() {
		return true
	}
	return t.Kind() == tsc.KindObject && t.Symbol().IsClass() && len(c.ConstructSignatures(t)) == 0
}

// declContainer returns the function or source file whose variable the
// declaration decl declares: the function itself for a parameter.
func declContainer(decl *tsast.Node) *tsast.Node {
	if decl.Kind == tsast.KindParameter {
		return decl.Parent
	}
	return container(decl)
}

// isTopLevel reports whether the statement n is a statement of the source
// file itself.
func isTopLevel(n *tsast.Node) bool {
	return n.Parent != nil && n.Parent.Kind == tsast.KindSourceFile
}

// walk calls f on every node under root, in source order (root excluded).
func walk(root *tsast.Node, f func(*tsast.Node)) {
	var visit func(n *tsast.Node) bool
	visit = func(n *tsast.Node) bool {
		f(n)
		n.ForEachChild(visit)
		return false
	}
	root.ForEachChild(visit)
}

// walkExpr calls f on n and the nodes under it, in source order, and does not
// go into the children of a node for which f returns false.
func walkExpr(n *tsast.Node, f func(*tsast.Node) bool) {
	var visit func(n *tsast.Node) bool
	visit = func(n *tsast.Node) bool {
		if f(n) {
			n.ForEachChild(visit)
		}
		return false
	}
	visit(n)
}
