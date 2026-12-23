package subset

import (
	"errors"
	"slices"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// The checks of the allow-list entries (see entry.check). Each returns true
// to go on into the node's children, and false if it rejected the node or
// walked the children itself.

// --- Names ---

// identifier checks a reference: it must be to the program's own
// declarations, or to the library globals the subset supports (undefined,
// console as the receiver of console.log and console.error, which
// propertyAccess has checked, and the globals for numbers of
// globalIdentifier).
func (v *validator) identifier(n *ast.Node) bool {
	if ast.IsDeclarationName(n) {
		return true
	}
	s := v.c.SymbolAtLocation(n)
	if s.IsZero() {
		if n.Text() == "undefined" {
			return true
		}
		return v.reject(n, "The name '%s' is not supported yet.", n.Text())
	}
	if isCatchBinding(s) {
		return v.catchBindingReference(n)
	}
	if !isLibrary(s) {
		if s.IsClass() {
			return v.classReference(n)
		}
		return true
	}
	switch n.Text() {
	case "undefined":
		return true
	case "console":
		if p := n.Parent; p != nil && p.Kind == ast.KindPropertyAccessExpression && p.Expression() == n {
			return true
		}
		v.report(diag.UnsupportedLibrary, n, "'console' is supported only in calls such as 'console.log(…)' and 'console.error(…)'.")
		return false
	}
	return v.globalIdentifier(n, n.Text())
}

// --- Declarations ---

// variableDeclarationList allows let and const, not var, using or await
// using.
func (v *validator) variableDeclarationList(n *ast.Node) bool {
	switch {
	case n.Flags&ast.NodeFlagsUsing != 0:
		return v.reject(n, "'using' declarations are not supported yet.")
	case n.Flags&ast.NodeFlagsBlockScoped == 0:
		return v.reject(n, "'var' declarations are not supported yet: declare the variable with 'let' or 'const'.")
	}
	return true
}

// variableDeclaration allows a plain name with an optional annotation and
// initializer, and checks that the variable's type has a Go representation.
func (v *validator) variableDeclaration(n *ast.Node) bool {
	d := n.AsVariableDeclaration()
	name := n.Name()
	if ast.IsBindingPattern(name) {
		return v.patternDeclaration(n)
	}
	if d.ExclamationToken != nil {
		return v.reject(n, "Definite assignment assertions ('let %s!: …') are not supported yet.", name.Text())
	}
	m := v.mark()
	v.walk(d.Type)
	annotationFailed := v.since(m)
	m, denials := v.mark(), v.denials
	v.walk(d.Initializer)
	initializerFailed, initializerDenied := v.since(m), v.denials > denials
	// A type inferred from a rejected initializer is not reported again,
	// unless it is any (that deny rule has precedence over "not supported
	// yet"), and not even then if a deny rule rejected the initializer (as
	// '1 as any' or 'eval(s)'): that diagnostic names the cause.
	if isNever(v.c.TypeOfSymbol(v.c.SymbolAtLocation(name))) && d.Initializer != nil {
		// const _exhaustive: never = s, an exhaustiveness check: code
		// that never runs (the lowering declares no Go variable).
		return false
	}
	if !annotationFailed && !(d.Type == nil && initializerDenied) {
		anyOnly := d.Type == nil && initializerFailed
		v.checkType(name, d.Type, describe("variable", name), v.c.TypeOfSymbol(v.c.SymbolAtLocation(name)), anyOnly, false)
	}
	return false
}

// function checks a function declaration or arrow function: no async,
// generator, generic or bodiless (overload) functions; its parameters; and
// that its result type has a Go representation.
func (v *validator) function(n *ast.Node) bool {
	kind := "function"
	if n.Kind == ast.KindArrowFunction {
		kind = "arrow function"
	}
	switch {
	case ast.HasSyntacticModifier(n, ast.ModifierFlagsAsync):
		return v.reject(n, "Async functions are not supported yet.")
	case n.BodyData().AsteriskToken != nil:
		return v.reject(n, "Generator functions are not supported yet.")
	case len(n.TypeParameters()) > 0:
		return v.reject(n, "Generic functions are not supported yet.")
	case n.Body() == nil && !ast.HasAbstractModifier(n):
		return v.reject(n, "Function declarations without a body (overload signatures) are not supported yet.")
	}
	if mods := n.Modifiers(); mods != nil {
		v.walkAll(mods.Nodes)
	}
	m := v.mark()
	v.walkAll(n.Parameters())
	paramsFailed := v.since(m)
	m = v.mark()
	v.walk(n.Type())
	annotationFailed := v.since(m)
	m, denials := v.mark(), v.denials
	v.walk(n.Body())
	bodyFailed, bodyDenied := v.since(m), v.denials > denials

	// An inferred result type is not reported again if it may derive from
	// a rejected parameter or body, unless it is any and the body was not
	// rejected by a deny rule (as for variables).
	if annotationFailed || n.Type() == nil && (paramsFailed || bodyDenied) {
		return false
	}
	at := n
	if name := n.Name(); name != nil {
		at = name
	}
	what := "the result of the " + kind
	if name := n.Name(); name != nil && ast.IsIdentifier(name) {
		what = "the result of " + describe(kind, name)
	}
	ret := v.c.ReturnTypeOfSignature(v.c.SignatureFromDeclaration(n))
	if v.contextResult == n && v.isNeverArray(ret) {
		// () => [], a never[], where the context says what the array holds
		// (see arrayFrom).
		return false
	}
	v.checkType(at, n.Type(), what, ret, n.Type() == nil && bodyFailed, true)
	return false
}

// parameter allows a parameter with a plain name: required, optional
// (x?: T), with a default value (x = e, an expression checked as any other),
// or a rest parameter (...xs: T[]); tsc has checked their order. It checks
// that the parameter's type (inside the function: T for x?: T is
// T | undefined, for x = e it is T) has a Go representation.
func (v *validator) parameter(n *ast.Node) bool {
	p := n.AsParameterDeclaration()
	name := n.Name()
	switch {
	case ast.IsBindingPattern(name):
		return v.patternParameter(n)
	case name.Text() == "this":
		return v.reject(n, "'this' parameters are not supported yet.")
	}
	if v.unusedParam == n {
		// Not used, and always undefined (see arrayFromLength): its type
		// may be unknown.
		if p.Type != nil && p.Type.Kind != ast.KindUnknownKeyword && p.Type.Kind != ast.KindUndefinedKeyword {
			v.walk(p.Type)
		}
		return false
	}
	if mods := n.Modifiers(); mods != nil {
		v.walkAll(mods.Nodes)
	}
	m := v.mark()
	v.walk(p.Type)
	typeFailed := v.since(m)
	m, denials := v.mark(), v.denials
	v.walk(p.Initializer)
	if v.since(m) && (p.Type == nil || v.denials > denials) {
		// The type is inferred from the rejected default value, or a deny
		// rule names the cause (as for variables).
		return false
	}
	if pt := v.c.TypeOfSymbol(v.c.SymbolAtLocation(name)); !typeFailed && p.DotDotDotToken != nil && v.isTuple(pt) {
		at := name
		if p.Type != nil {
			at = p.Type
		}
		v.report(diag.UnsupportedType, at, "A rest parameter of the tuple type '%s' is not supported yet: a rest parameter must have an array type. Declare a parameter for each element instead.", v.str(pt))
	} else if !typeFailed && !(isNever(pt) && p.DotDotDotToken == nil && p.QuestionToken == nil && p.Initializer == nil) {
		v.checkType(name, p.Type, describe("parameter", name), pt, false, false)
	}
	return false
}

// export allows 'export' on top-level function declarations, variable
// statements and class declarations.
func (v *validator) export(n *ast.Node) bool {
	p := n.Parent
	if p != nil && (p.Kind == ast.KindFunctionDeclaration || p.Kind == ast.KindVariableStatement || p.Kind == ast.KindClassDeclaration) &&
		p.Parent != nil && p.Parent.Kind == ast.KindSourceFile {
		return true
	}
	return v.reject(n, "'export' is supported only on top-level function declarations, variable statements and classes.")
}

// checkType reports t, the type of what (such as "variable 'x'"), if the type
// mapping has no Go representation for it: with WSL2004 if the type is or
// contains any, else with WSL2001. If anyOnly, only the first is reported.
// result says t is a function's result type, which may also be void. The
// diagnostic points at the annotation, if there is one, else at at.
func (v *validator) checkType(at, annotation *ast.Node, what string, t tsc.Type, anyOnly, result bool) {
	var err error
	if result {
		_, err = v.m.Result(t)
	} else {
		_, err = v.m.Of(t)
	}
	var u *typemap.Unsupported
	if !errors.As(err, &u) {
		return
	}
	if u.Subject == "any" || u.Part == "any" {
		v.denied(diag.AnyType, at, "The type of %s is '%s', which is not allowed: 'any' switches off type checking, so weasel-ts cannot choose a Go representation. Write the specific type in a type annotation instead.", what, u.Subject)
		return
	}
	if anyOnly {
		return
	}
	if annotation != nil {
		at = annotation
	}
	v.diags = append(v.diags, u.Diagnostic(tsc.PositionOf(at)))
}

// --- Statements ---

func (v *validator) ifStatement(n *ast.Node) bool {
	v.condition(n.AsIfStatement().Expression)
	return true
}

func (v *validator) whileStatement(n *ast.Node) bool {
	v.condition(n.AsWhileStatement().Expression)
	return true
}

func (v *validator) forStatement(n *ast.Node) bool {
	v.condition(n.AsForStatement().Condition)
	return true
}

// condition checks a condition (of an if, a loop or '?:'), the operand of
// '!', or an operand of '&&' or '||' whose value is only tested (see
// tested): JavaScript's truthiness is supported for the types where it is
// exact and meaningful (see testable). Arrays, functions, errors and objects
// are always truthy, so a test of one that cannot be null or undefined is
// rejected as a mistake. A logical '&&' or '||'
// is not checked here: binary checks its operands.
func (v *validator) condition(e *ast.Node) {
	if e == nil {
		return
	}
	if isLogical(ast.SkipParentheses(e)) {
		return
	}
	t := v.typeOf(e)
	if v.anyIn(t) || v.testable(t) {
		return
	}
	switch {
	case v.isArray(t):
		v.report(diag.UnsupportedSyntax, e, "A condition of type '%s' is not supported: an array is always truthy, even when it is empty, so the condition would always hold. Test its length instead, as in 'xs.length > 0'.", v.str(t))
	case v.isFunction(t):
		v.report(diag.UnsupportedSyntax, e, "A condition of type '%s' is not supported: a function is always truthy, so the condition would always hold. Did you mean to call it?", v.str(t))
	case v.isCollection(t):
		v.report(diag.UnsupportedSyntax, e, "A condition of type '%s' is not supported: a Map or a Set is always truthy, even when it is empty, so the condition would always hold. Test its size instead, as in 'm.size > 0'.", v.str(t))
	case v.isDict(t):
		v.report(diag.UnsupportedSyntax, e, "A condition of type '%s' is not supported: an object is always truthy, even when it has no properties, so the condition would always hold.", v.str(t))
	case v.isErrorValue(t):
		v.report(diag.UnsupportedSyntax, e, "A condition of type '%s' is not supported: an error is always truthy, so the condition would always hold.", v.str(t))
	case v.isShape(t) || v.isClassInstance(t) || v.isIface(t) || v.isUnion(t):
		v.report(diag.UnsupportedSyntax, e, "A condition of type '%s' is not supported: an object is always truthy, so the condition would always hold. Test an object only where it may be null or undefined.", v.str(t))
	default:
		v.report(diag.UnsupportedSyntax, e, "A condition of type '%s' is not supported yet: conditions must be numbers, strings or booleans, or one of these, an array, a function, an error or an object that may be null or undefined.", v.str(t))
	}
}

// testable reports whether weasel-ts supports JavaScript's truthiness test
// of a value of type t: a number (falsy if 0, -0 or NaN), a string (falsy if
// empty), a boolean, a literal type or union of literals of one of these,
// undefined and null (always falsy), any of these that may be null or
// undefined (an rt.Opt or rt.Nullish), a mixed union of these, and an array, function, error or
// object (a data shape) that may be null or undefined, which is truthy if it
// is present.
func (v *validator) testable(t tsc.Type) bool {
	r, err := v.m.ValueOf(t)
	if err != nil {
		return false
	}
	switch r.Kind() {
	case typemap.KindFloat64, typemap.KindString, typemap.KindBool, typemap.KindOpt, typemap.KindNullish,
		typemap.KindUndefined, typemap.KindNull, typemap.KindNullOrUndefined, typemap.KindMixed:
		return true
	case typemap.KindArray, typemap.KindFunc, typemap.KindError, typemap.KindStruct, typemap.KindClass, typemap.KindIface, typemap.KindUnion, typemap.KindTuple, typemap.KindMap, typemap.KindSet, typemap.KindDict:
		return hasNullish(t)
	}
	return false
}

// isLogical reports whether n is a '&&' or '||' expression.
func isLogical(n *ast.Node) bool {
	if n.Kind != ast.KindBinaryExpression {
		return false
	}
	op := n.AsBinaryExpression().OperatorToken.Kind
	return op == ast.KindAmpersandAmpersandToken || op == ast.KindBarBarToken
}

// tested reports whether only the truthiness of the value of n, a '&&' or
// '||' expression, is used: n is a condition (of an if, a loop or '?:'), the
// operand of '!', or an operand of a '&&' or '||' that is tested itself.
// Then 'a && b' is 'a' tested and then 'b' tested, whatever types the
// operands have, so the type of n itself need not have a Go representation
// (as for 'name && n > 0', of type '"" | boolean').
func tested(n *ast.Node) bool {
	p, c := parentSkippingParens(n)
	if p == nil {
		return false
	}
	switch p.Kind {
	case ast.KindIfStatement:
		return p.AsIfStatement().Expression == c
	case ast.KindWhileStatement:
		return p.AsWhileStatement().Expression == c
	case ast.KindDoStatement:
		return p.AsDoStatement().Expression == c
	case ast.KindForStatement:
		return p.AsForStatement().Condition == c
	case ast.KindConditionalExpression:
		return p.AsConditionalExpression().Condition == c
	case ast.KindPrefixUnaryExpression:
		return p.AsPrefixUnaryExpression().Operator == ast.KindExclamationToken
	case ast.KindBinaryExpression:
		return isLogical(p) && tested(p)
	}
	return false
}

// discarded reports whether the value of n is not used: n is an expression
// statement, or the right operand of a '&&' or '||' whose value is
// discarded (a && f(), as an if statement).
func discarded(n *ast.Node) bool {
	p, c := parentSkippingParens(n)
	if p == nil {
		return false
	}
	switch p.Kind {
	case ast.KindExpressionStatement:
		return true
	case ast.KindBinaryExpression:
		return isLogical(p) && p.AsBinaryExpression().Right == c && discarded(p)
	}
	return false
}

// logical checks 'a && b' and 'a || b' with JavaScript's semantics: the
// left operand is tested for truthiness, and the result is the operand
// that decides it. Where the result is only tested (see tested), each
// operand must be testable. Otherwise the left operand must be testable,
// and the type of the whole expression (which the checker computes from
// both operands, as 'number' for 'n || 0' with n of type
// 'number | undefined', but 'number | string' for 'n && s') must have a Go
// representation, unless the value is discarded (see discarded).
func (v *validator) logical(n *ast.Node) bool {
	b := n.AsBinaryExpression()
	m := v.mark()
	v.walkChildren(n)
	v.condition(b.Left)
	if tested(n) {
		v.condition(b.Right)
		return false
	}
	// The type is not reported again if an operand was reported.
	if v.since(m) || discarded(n) {
		return false
	}
	op := b.OperatorToken.Kind
	text := scanner.TokenToString(op)
	t := v.typeOf(n)
	if v.anyIn(t) {
		return false
	}
	m = v.mark()
	v.checkType(n, nil, "the '"+text+"' expression", t, false, false)
	if v.since(m) {
		return false
	}
	if !v.leftFits(b.Left, t, op == ast.KindBarBarToken) {
		always := "falsy"
		if op == ast.KindAmpersandAmpersandToken {
			always = "truthy"
		}
		v.report(diag.UnsupportedSyntax, b.Left, "'%s' with a left operand of type '%s' is not supported: the checker has concluded that the operand is always %s here, so it gives the expression the type '%s' of the right operand alone. weasel-ts does not rely on that conclusion, which assignments in called functions can invalidate. Write the right operand on its own, or test the left operand explicitly.", text, v.str(v.typeOf(b.Left)), always, v.str(t))
	}
	return false
}

// leftFits reports whether the value of left, the left operand of a '||'
// (or, if not or, '&&') of type t, can be the expression's value where it
// decides it: whether its representation converts to t's, as the lowering
// converts it. It cannot where the checker has left the left operand out of
// t, because it concluded that the operand never decides (as for b || n with
// b narrowed to false, of type number). A variable narrowed to undefined is
// represented by its declared type.
func (v *validator) leftFits(left *ast.Node, t tsc.Type, or bool) bool {
	lt := v.typeOf(left)
	if id := ast.SkipParentheses(left); absentOnly(lt) && ast.IsIdentifier(id) {
		if s := v.c.SymbolAtLocation(id); !s.IsZero() && !isLibrary(s) {
			lt = v.c.TypeOfSymbol(s)
		}
	}
	from, err1 := v.m.ValueOf(lt)
	to, err2 := v.m.ValueOf(t)
	if err1 != nil || err2 != nil {
		return false
	}
	switch {
	case from.Kind() == typemap.KindUndefined || from.Kind() == typemap.KindNull:
		// The literal undefined or null, which never decides '||'.
		if or {
			return true
		}
	case or && (from.Kind() == typemap.KindOpt || from.Kind() == typemap.KindNullish):
		// The value held, or the rt.Opt or rt.Nullish as it is.
		if _, ok := typemap.Convert(from.Elem(), to); ok {
			return true
		}
	case !or && from.IsReference():
		// A falsy array or function is its absent value.
		_, ok := typemap.Convert(from.Absent(), to)
		return ok
	case !or && from.Kind() == typemap.KindNullish && from.Elem().IsReference():
		// A falsy array or function that may be null or undefined is
		// either.
		_, ok1 := typemap.Convert(typemap.Null, to)
		_, ok2 := typemap.Convert(typemap.Undefined, to)
		return ok1 && ok2
	}
	_, ok := typemap.Convert(from, to)
	return ok
}

// forOfStatement allows for (const x of xs) and for (let x of xs) over an
// array, a string (whose code points it yields, as strings), a map, a set or
// one of their iterators (see iterate.go).
func (v *validator) forOfStatement(n *ast.Node) bool {
	s := n.AsForInOrOfStatement()
	if s.AwaitModifier != nil {
		return v.reject(n, "'for await…of' loops are not supported yet.")
	}
	if s.Initializer.Kind != ast.KindVariableDeclarationList {
		return v.reject(s.Initializer, "A 'for…of' loop that assigns an existing variable is not supported yet: declare the loop variable with 'const' or 'let'.")
	}
	t := v.typeOf(s.Expression)
	if typemap.IsCollectionType(t) && !v.mappable(t) {
		v.checkType(s.Expression, nil, "the value", t, false, false)
		return false
	}
	m := v.mark()
	v.walk(s.Expression)
	if v.since(m) {
		// The loop variable's type comes from the operand: the body is
		// checked, but not the variable.
		v.walk(s.Statement)
		return false
	} else if v.isTuple(t) {
		return v.reject(s.Expression, "A 'for…of' loop over a tuple of type '%s' is not supported yet: %s.", v.str(t), tupleAdvice)
	} else if isIteratorType(t) && !v.isIterable(s.Expression) {
		v.deferred++
	} else if !v.isIterable(s.Expression) && !v.anyIn(t) {
		return v.reject(s.Expression, "A 'for…of' loop over a value of type '%s' is not supported yet: only arrays, strings, maps, sets and their iterators can be iterated.", v.str(v.c.BaseTypeOfLiteralType(t)))
	}
	v.walk(s.Initializer)
	v.walk(s.Statement)
	return false
}

func (v *validator) doStatement(n *ast.Node) bool {
	v.condition(n.AsDoStatement().Expression)
	return true
}

// labeledStatement allows a label on a loop, a block or a switch, or on
// another labelled statement. The label itself is not a reference to check.
func (v *validator) labeledStatement(n *ast.Node) bool {
	s := n.AsLabeledStatement().Statement
	inner := s
	for inner.Kind == ast.KindLabeledStatement {
		inner = inner.AsLabeledStatement().Statement
	}
	switch inner.Kind {
	case ast.KindForStatement, ast.KindForOfStatement, ast.KindForInStatement, ast.KindWhileStatement, ast.KindDoStatement, ast.KindBlock, ast.KindSwitchStatement:
	default:
		return v.reject(n, "A label on this statement is not supported yet: only loops, blocks and switch statements can be labelled.")
	}
	v.walk(s)
	return false
}

// switchStatement allows a switch on a number, a string or a boolean (or a
// literal type or union of literals of one of these), or on a mixed union of
// these: the values that Go's == compares as JavaScript's === does, NaN and
// -0 included. The case
// clauses are checked by caseClause.
func (v *validator) switchStatement(n *ast.Node) bool {
	s := n.AsSwitchStatement()
	m := v.mark()
	v.walk(s.Expression)
	if !v.since(m) {
		if t := v.typeOf(s.Expression); !v.anyIn(t) && !v.switchable(t) {
			v.report(diag.UnsupportedSyntax, s.Expression, "A 'switch' on a value of type '%s' is not supported yet: the value must be a number, a string or a boolean.", v.str(t))
		}
	}
	v.walk(s.CaseBlock)
	return false
}

// switchable reports whether a switch on a value of type t is supported (see
// switchStatement), and so whether a case of type t matches with Go's ==.
func (v *validator) switchable(t tsc.Type) bool {
	r, err := v.m.ValueOf(t)
	if err != nil {
		return false
	}
	switch r.Kind() {
	case typemap.KindFloat64, typemap.KindString, typemap.KindBool, typemap.KindMixed:
		return true
	}
	return false
}

// caseClause checks a case or default clause: a case expression must have
// the representation of the switch's value (a number, a string or a
// boolean, as the value, or for a mixed union a value that converts to
// it), so that Go's == compares them as === does; tsc
// has checked that the types are comparable, but allows, for example, a case
// of type 'number | undefined' in a switch on a number. A function declared
// directly in a clause is not supported: JavaScript creates it when the
// switch starts, in whichever clause it is written.
func (v *validator) caseClause(n *ast.Node) bool {
	if n.Kind == ast.KindCaseClause {
		e := n.AsCaseClause().Expression
		m := v.mark()
		v.walk(e)
		discriminant := n.Parent.Parent.AsSwitchStatement().Expression
		if dt, ct := v.typeOf(discriminant), v.typeOf(e); !v.since(m) && !v.anyIn(dt, ct) && v.switchable(dt) {
			dr, _ := v.m.ValueOf(dt)
			cr, err := v.m.ValueOf(ct)
			if _, ok := typemap.Convert(cr, dr); err == nil && ok && dr.Kind() == typemap.KindMixed {
				// A value of a mixed union matches a case of any of its
				// members, which the lowering converts to the union.
				cr = dr
			}
			if err != nil || cr.Kind() != dr.Kind() {
				v.report(diag.UnsupportedSyntax, e, "A 'case' of type '%s' in a 'switch' on a value of type '%s' is not supported yet: the case must be a %s, as the value is.", v.str(ct), v.str(dt), v.str(v.c.BaseTypeOfLiteralType(dt)))
			}
		}
	}
	for _, s := range n.Statements() {
		if s.Kind == ast.KindFunctionDeclaration {
			v.reject(s, "A function declaration directly in a 'case' or 'default' clause is not supported yet: declare the function before the 'switch', or in a block inside the clause.")
			continue
		}
		v.walk(s)
	}
	return false
}

// jump allows break and continue, with or without a label, that do not leave
// a finally block (see leavesFinally); tsc has checked that the label is
// that of an enclosing statement (of a loop, for continue). The label is not
// a reference to check.
func (v *validator) jump(n *ast.Node) bool {
	v.leavesFinally(n)
	return false
}

// --- Expressions ---

// conditional checks c ? a : b: a testable condition, and a type of the whole
// expression (which the checker computes from both branches) that has a Go
// representation, or void, where the conditional is a statement or the body
// of an arrow function without a result, unless its contextual type has one
// (see fitsContext). The type is not reported again if
// a branch was reported.
func (v *validator) conditional(n *ast.Node) bool {
	m := v.mark()
	v.walkChildren(n)
	branchFailed := v.since(m)
	v.condition(n.AsConditionalExpression().Condition)
	if t := v.typeOf(n); !branchFailed && !v.anyIn(t) && !v.fitsContext(n) {
		v.checkType(n, nil, "the conditional expression", t, false, true)
	}
	return false
}

// fitsContext reports whether the conditional n has a contextual type (the
// type of the variable it initializes, the conditional it is a branch of, …)
// with a Go representation. The lowering delivers each branch in that
// representation, so the conditional's own type need not have one: in
// 'const c: string | null | undefined = a ? "s" : b ? null : undefined', the
// inner conditional has the type null | undefined.
func (v *validator) fitsContext(n *ast.Node) bool {
	ctx := v.c.ContextualType(n)
	if ctx.IsZero() {
		return false
	}
	_, err := v.m.Result(ctx)
	return err == nil && v.tupleContextFits(n, ctx)
}

// nullish checks a ?? b and x ??= y. The left operand must be a value that
// may be null or undefined: its type (for ??=, the variable's declared type)
// is null, undefined or a union with one of them. On any other type the
// right operand would never be evaluated; tsc reports that only for some
// operands, such as literals, so weasel-ts checks it itself. ??= must assign
// a variable or a property of a dictionary, whose value may always be
// missing. The type of the
// whole expression must have a Go representation.
func (v *validator) nullish(n *ast.Node) bool {
	b := n.AsBinaryExpression()
	op := b.OperatorToken.Kind
	text := scanner.TokenToString(op)
	left := ast.SkipParentheses(b.Left)
	dict := v.isDictAccess(left)
	if op == ast.KindQuestionQuestionEqualsToken && !ast.IsIdentifier(left) && !dict {
		return v.reject(b.Left, "'??=' is supported only on a variable or a property of a dictionary yet.")
	}
	m := v.mark()
	v.walkChildren(n)
	if v.since(m) {
		return false
	}
	lt := v.typeOf(b.Left)
	if op == ast.KindQuestionQuestionEqualsToken && !dict {
		lt = v.c.TypeOfSymbol(v.c.SymbolAtLocation(left))
	}
	if v.anyIn(lt) {
		return false
	}
	if !hasNullish(lt) && !(dict && op == ast.KindQuestionQuestionEqualsToken) {
		v.report(diag.UnsupportedSyntax, b.Left, "'%s' on an operand of type '%s' is not supported: the operand cannot be null or undefined here, so the right operand would never be evaluated. Use the operand on its own instead.", text, v.str(lt))
		return false
	}
	if k := lt.Kind(); dict && op == ast.KindQuestionQuestionToken && (k == tsc.KindUndefined || k == tsc.KindNull) {
		return v.reject(b.Left, "'??' on a property of a dictionary that TypeScript knows to be '%s' here, as after 'delete', is not supported yet: use the right operand on its own.", v.str(lt))
	}
	if dict && op == ast.KindQuestionQuestionEqualsToken && discarded(n) {
		return false // d[k] ??= {}, whose own type is {}
	}
	if ctx := v.c.ContextualType(n); op == ast.KindQuestionQuestionToken && !ctx.IsZero() && v.isDict(ctx) {
		return false // d ?? {}, of the same type, delivered as the context's
	}
	v.checkType(n, nil, "the '"+text+"' expression", v.typeOf(n), false, false)
	return false
}

// hasNullish reports whether t is null or undefined or a union with one of
// them.
func hasNullish(t tsc.Type) bool {
	if k := t.Kind(); k == tsc.KindUndefined || k == tsc.KindNull {
		return true
	}
	for _, m := range t.UnionMembers() {
		if k := m.Kind(); k == tsc.KindUndefined || k == tsc.KindNull {
			return true
		}
	}
	return false
}

// absentOnly reports whether t is null, undefined or null | undefined: the
// type of the literals, and of a variable narrowed to its absent values.
func absentOnly(t tsc.Type) bool {
	if k := t.Kind(); k == tsc.KindUndefined || k == tsc.KindNull {
		return true
	}
	members := t.UnionMembers()
	for _, m := range members {
		if k := m.Kind(); k != tsc.KindUndefined && k != tsc.KindNull {
			return false
		}
	}
	return len(members) > 0
}

// asConst allows 'x as const'; other type assertions are denied (see deny).
// The 'const' is not a type reference to validate.
func (v *validator) asConst(n *ast.Node) bool {
	v.walk(n.Expression())
	return false
}

// stringValue checks the value of a string literal, a no-substitution
// template or a template head, middle or tail, as tsc's scanner cooked it:
// it must not hold a lone surrogate, which a UTF-8 Go string cannot represent
// (WSL-A-0004).
func (v *validator) stringValue(n *ast.Node) bool {
	r, ok := loneSurrogate(n.Text())
	if !ok {
		return true
	}
	what := "template literal"
	if n.Kind == ast.KindStringLiteral {
		what = "string literal"
	}
	return v.reject(n, msgLoneSurrogate, what, r)
}

// msgLoneSurrogate is the message for a literal that holds a lone surrogate,
// given the kind of literal and the surrogate.
const msgLoneSurrogate = `This %s holds the lone surrogate '\u%04X', which weasel-ts cannot represent: weasel-ts strings are UTF-8 Go strings, and UTF-8 has no encoding for a surrogate that is not part of a pair. Write a character above U+FFFF as one escape, as in '\u{1F600}', or as both halves of its surrogate pair in the same literal, as in '\uD83D\uDE00'.`

// loneSurrogate returns the first lone surrogate in s, the value of a literal
// as tsc's scanner holds it. The scanner joins a surrogate pair written as two
// escapes ("\uD83D\uDE00", "\u{D83D}\u{DE00}") into the UTF-8 encoding of
// its code point, and stores each surrogate it cannot join on its own, as the
// three bytes of the generalized UTF-8 encoding of a surrogate (0xED, then
// 0xA0–0xBF, then a continuation byte). So every such sequence in a
// literal's value is a lone surrogate. 0xED is never a continuation byte, so
// the bytes can be searched directly.
func loneSurrogate(s string) (rune, bool) {
	for i := 0; i+2 < len(s); i++ {
		if s[i] == 0xED && s[i+1] >= 0xA0 && s[i+1] <= 0xBF && s[i+2]&0xC0 == 0x80 {
			return 0xD000 | rune(s[i+1]&0x3F)<<6 | rune(s[i+2]&0x3F), true
		}
	}
	return 0, false
}

// templateSpan requires a primitive, a mixed union of primitives (with null
// and undefined too, which convert to "null" and "undefined") or an error
// (which JavaScript converts with Error.prototype.toString, as
// rt.Error.String does) in a template literal placeholder.
func (v *validator) templateSpan(n *ast.Node) bool {
	e := n.AsTemplateSpan().Expression
	if t := v.typeOf(e); !v.isPrimitive(t) && !v.isMixed(t) && !v.isErrorValue(t) && !isNever(t) && !v.anyIn(t) {
		v.report(diag.UnsupportedSyntax, e, "A template literal placeholder of type '%s' is not supported yet: placeholders must be numbers, strings, booleans, mixed unions of these, or errors.", v.str(t))
	}
	return true
}

// binary checks the operand types of a binary operator. An operator that is
// not on the allow-list is reported when its token is walked.
func (v *validator) binary(n *ast.Node) bool {
	b := n.AsBinaryExpression()
	op := b.OperatorToken.Kind
	if op == ast.KindInKeyword && ast.IsPrivateIdentifier(b.Left) {
		return v.reject(n, "'%s in …' (a check that an object has a private field) is not supported yet.", b.Left.Text())
	}
	if _, ok := allowList[op]; !ok {
		return true
	}
	text := scanner.TokenToString(op)
	switch op {
	case ast.KindEqualsToken:
		if l := ast.SkipParentheses(b.Left); l.Kind == ast.KindArrayLiteralExpression || l.Kind == ast.KindObjectLiteralExpression {
			return v.destructuringAssignment(n)
		}
	case ast.KindAmpersandAmpersandToken, ast.KindBarBarToken:
		return v.logical(n)
	case ast.KindPlusToken, ast.KindPlusEqualsToken:
		lt, rt := v.typeOf(b.Left), v.typeOf(b.Right)
		numbers := v.isNumber(lt) && v.isNumber(rt)
		stringable := func(t tsc.Type) bool { return v.isPrimitive(t) || v.isMixed(t) || v.isErrorValue(t) || isNever(t) }
		concat := (v.isString(lt) || v.isString(rt)) && stringable(lt) && stringable(rt)
		if !numbers && !concat && !v.anyIn(lt, rt) {
			v.report(diag.UnsupportedSyntax, n, "'%s' on operands of type '%s' and '%s' is not supported yet: it adds numbers, or concatenates a string with a number, boolean, string, mixed union of these, or error.", text, v.str(lt), v.str(rt))
		}
	case ast.KindQuestionQuestionToken, ast.KindQuestionQuestionEqualsToken:
		return v.nullish(n)
	case ast.KindInstanceOfKeyword:
		return v.instanceOf(n)
	case ast.KindInKeyword:
		return v.inOperator(n)
	case ast.KindLessThanToken, ast.KindLessThanEqualsToken, ast.KindGreaterThanToken, ast.KindGreaterThanEqualsToken:
		// Numbers, or strings in UTF-16 code-unit order (WSL-A-0004 as
		// amended).
		lt, rt := v.typeOf(b.Left), v.typeOf(b.Right)
		if !(v.isNumber(lt) && v.isNumber(rt)) && !(v.isString(lt) && v.isString(rt)) && !v.anyIn(lt, rt) {
			v.report(diag.UnsupportedSyntax, n, "'%s' on operands of type '%s' and '%s' is not supported yet: it compares two numbers or two strings.", text, v.str(lt), v.str(rt))
		}
	case ast.KindMinusToken, ast.KindAsteriskToken, ast.KindSlashToken, ast.KindPercentToken, ast.KindAsteriskAsteriskToken,
		ast.KindMinusEqualsToken, ast.KindAsteriskEqualsToken, ast.KindSlashEqualsToken, ast.KindPercentEqualsToken, ast.KindAsteriskAsteriskEqualsToken,
		ast.KindAmpersandToken, ast.KindBarToken, ast.KindCaretToken,
		ast.KindLessThanLessThanToken, ast.KindGreaterThanGreaterThanToken, ast.KindGreaterThanGreaterThanGreaterThanToken,
		ast.KindAmpersandEqualsToken, ast.KindBarEqualsToken, ast.KindCaretEqualsToken,
		ast.KindLessThanLessThanEqualsToken, ast.KindGreaterThanGreaterThanEqualsToken, ast.KindGreaterThanGreaterThanGreaterThanEqualsToken:
		lt, rt := v.typeOf(b.Left), v.typeOf(b.Right)
		if (!v.isNumber(lt) || !v.isNumber(rt)) && !v.anyIn(lt, rt) {
			v.report(diag.UnsupportedSyntax, n, "'%s' on operands of type '%s' and '%s' is not supported yet: it takes numbers only.", text, v.str(lt), v.str(rt))
		}
	case ast.KindEqualsEqualsEqualsToken, ast.KindExclamationEqualsEqualsToken, ast.KindEqualsEqualsToken, ast.KindExclamationEqualsToken:
		// WSL-A-0003 rejects function equality. Comparing a function value
		// with undefined or null tests whether there is one (f !== undefined,
		// with f of type F | undefined, narrowed or not), which is supported.
		lt, rt := v.typeOf(b.Left), v.typeOf(b.Right)
		switch {
		case absentOnly(lt) || absentOnly(rt) || v.anyIn(lt, rt):
		case v.isFunction(lt) || v.isFunction(rt):
			v.report(diag.UnsupportedSyntax, n, "Comparing functions with '%s' is not supported yet.", text)
		case (v.isShape(lt) || v.isShape(rt) || v.isClassInstance(lt) || v.isClassInstance(rt) || v.isIface(lt) || v.isIface(rt) || v.isUnion(lt) || v.isUnion(rt)) && !v.samePresent(lt, rt):
			v.report(diag.UnsupportedSyntax, n, "Comparing an object of type '%s' with one of type '%s' is not supported: weasel-ts represents each data shape and each class by a Go struct of its own, and an object can only ever have one, so they are never the same object (WSL-A-0003 rule 5).", v.str(lt), v.str(rt))
		case (v.isTuple(lt) || v.isTuple(rt)) && !v.samePresent(lt, rt):
			v.report(diag.UnsupportedSyntax, n, "Comparing a value of type '%s' with one of type '%s' is not supported: weasel-ts represents each tuple structure by a Go struct of its own, and a tuple can only ever have one, so they are never the same tuple (WSL-A-0003 rule 5).", v.str(lt), v.str(rt))
		case (v.isCollection(lt) || v.isCollection(rt)) && !v.samePresent(lt, rt):
			v.report(diag.UnsupportedSyntax, n, "Comparing a value of type '%s' with one of type '%s' is not supported: weasel-ts keeps maps and sets with different types of keys or values apart, so they are never the same object (WSL-A-0003 rule 5).", v.str(lt), v.str(rt))
		case (v.isDict(lt) || v.isDict(rt)) && !v.samePresent(lt, rt):
			v.report(diag.UnsupportedSyntax, n, "Comparing a value of type '%s' with one of type '%s' is not supported: weasel-ts keeps dictionaries with different types of values apart, and apart from other objects, so they are never the same object (WSL-A-0003 rule 5).", v.str(lt), v.str(rt))
		case !v.samePresent(lt, rt):
			v.report(diag.UnsupportedSyntax, n, "Comparing a value of type '%s' with one of type '%s' is not supported yet: they can be equal only where both are null or undefined. Test each for null or undefined instead.", v.str(lt), v.str(rt))
		}
	}
	return true
}

// samePresent reports whether values of types a and b, compared with '===',
// have the same representation where they are present, that is, apart from
// null and undefined. tsc allows comparing a 'number | null' with a
// 'string | null', which can be equal only as null; weasel-ts does not lower
// that. A type without a representation is reported elsewhere.
func (v *validator) samePresent(a, b tsc.Type) bool {
	ra, err1 := v.m.ValueOf(a)
	rb, err2 := v.m.ValueOf(b)
	if err1 != nil || err2 != nil {
		return true
	}
	present := func(r typemap.Rep) typemap.Rep {
		if r.Kind() == typemap.KindOpt || r.Kind() == typemap.KindNullish {
			return r.Elem()
		}
		return r
	}
	pa, pb := present(ra), present(rb)
	if pa.Kind() == typemap.KindMixed || pb.Kind() == typemap.KindMixed {
		// A value of a mixed union compares with Go's == as a Go any
		// (the lowering converts the other operand); tsc has checked
		// that the types overlap.
		return true
	}
	if pa.Kind() == typemap.KindUnion || pb.Kind() == typemap.KindUnion {
		// A value of a union holds the object, which the lowering
		// compares (an object as a value of the union).
		return unionsMayMeet(pa.Present(), pb.Present())
	}
	if pa.Kind() == typemap.KindIface && (pb.Kind() == typemap.KindIface || pb.Kind() == typemap.KindClass) ||
		pb.Kind() == typemap.KindIface && pa.Kind() == typemap.KindClass {
		// Values of behavioural interfaces hold the most-derived object,
		// which the lowering compares (an object of a class as a value of
		// the interface).
		return true
	}
	if pa.Kind() == typemap.KindClass && pb.Kind() == typemap.KindClass {
		// An object of a class and one of its base class: the same object
		// is both (the lowering compares the base's part).
		return pa.Class().Inherits(pb.Class()) || pb.Class().Inherits(pa.Class())
	}
	if pa.Kind() == typemap.KindClass && pb.Kind() == typemap.KindError {
		pa, pb = pb, pa
	}
	if pa.Kind() == typemap.KindError && pb.Kind() == typemap.KindClass {
		// An error and an object of a subclass of Error: the lowering
		// compares the rt.Error inside the object.
		return pb.Class().IsError()
	}
	return pa.Like(pb) // the same array may have two types (see typemap's alias.go)
}

func (v *validator) prefixUnary(n *ast.Node) bool {
	u := n.AsPrefixUnaryExpression()
	return v.unary(n, u.Operator, u.Operand)
}

func (v *validator) postfixUnary(n *ast.Node) bool {
	u := n.AsPostfixUnaryExpression()
	return v.unary(n, u.Operator, u.Operand)
}

// unary checks a prefix or postfix operator against the allow-list, and its
// operand type: a testable one for '!' (see condition), numbers for the
// others.
func (v *validator) unary(n *ast.Node, op ast.Kind, operand *ast.Node) bool {
	text := scanner.TokenToString(op)
	if _, ok := allowList[op]; !ok {
		return v.reject(n, "The unary operator '%s' is not supported yet.", text)
	}
	t := v.typeOf(operand)
	if v.anyIn(t) {
		return true
	}
	if op == ast.KindExclamationToken {
		v.condition(operand)
	} else if !v.isNumber(t) {
		v.report(diag.UnsupportedSyntax, n, "'%s' on an operand of type '%s' is not supported yet: it takes numbers only.", text, v.str(t))
	}
	return true
}

// call allows calls of the program's own functions, of console.log and
// console.error (with primitive arguments, not errors: msgPrintError), of the array methods (see
// arrayCall), of Array.from (see arrayFrom), of the functions of Object (see objectCall), of the methods of maps and sets (see collectionCall), of the string methods (see stringCall) and of the library
// functions for numbers (see numberLibraryCall). Which
// callees are allowed is decided where the callee is checked: an identifier
// of a library function and a library member are reported there, and a call
// of a function value is allowed because every way to obtain one outside the
// subset is reported where it is obtained.
func (v *validator) call(n *ast.Node) bool {
	if v.isArrayFrom(n) {
		return v.arrayFrom(n)
	}
	if name, ok := v.objectFunction(n); ok {
		return v.objectCall(n, name)
	}
	if len(n.TypeArguments()) > 0 {
		return v.reject(n, "Explicit type arguments are not supported yet.")
	}
	if v.isIteratorCall(n) {
		return v.iteratorCall(n)
	}
	v.optionalChainValue(n)
	if callee := ast.SkipParentheses(n.Expression()); callee.Kind == ast.KindPropertyAccessExpression && ast.IsIdentifier(callee.Name()) &&
		v.isArray(v.receiverType(callee)) && arrayMethods[callee.Name().Text()] {
		return v.arrayCall(n, callee.Name().Text())
	}
	if callee := ast.SkipParentheses(n.Expression()); callee.Kind == ast.KindPropertyAccessExpression && ast.IsIdentifier(callee.Name()) &&
		v.isString(v.receiverType(callee)) && stringMethods[callee.Name().Text()] {
		return v.stringCall(n, callee.Name().Text())
	}
	if callee := ast.SkipParentheses(n.Expression()); callee.Kind == ast.KindPropertyAccessExpression && v.isCollection(v.receiverType(callee)) &&
		collectionMethod(v.receiverType(callee), callee.Name().Text()) {
		return v.collectionCall(n, callee.Name().Text())
	}
	if ok, handled := v.numberLibraryCall(n, ast.SkipParentheses(n.Expression())); handled {
		return ok
	}
	if !v.isConsoleCall(n.Expression()) {
		return true
	}
	v.walk(n.Expression())
	for _, a := range n.Arguments() {
		// An argument that was rejected itself is not reported again for
		// its type.
		m := v.mark()
		v.walk(a)
		if v.since(m) {
			continue
		}
		e := a
		if a.Kind == ast.KindSpreadElement {
			// Each element is an argument: an array of printable elements
			// is as printable as they are.
			e = a.Expression()
		}
		t := v.typeOf(e)
		if args := v.c.TypeArguments(t); a.Kind == ast.KindSpreadElement && v.isIteratorCall(e) && len(args) > 0 {
			t = args[0] // the iterator's values
		}
		if isIteratorType(t) {
			v.deferred++ // reported where it comes from
		} else if v.holdsError(t) {
			v.report(diag.UnsupportedLibrary, e, msgPrintError, v.str(t))
		} else if v.reportUnprintableIface(e, t) {
		} else if r, err := v.m.ValueOf(t); err == nil && !maskable(r) {
			v.report(diag.UnsupportedLibrary, e, "Printing a value of type '%s' is not supported yet: the arrays in its keys and in its values leave out different values, one null and the other undefined, which weasel-ts cannot tell apart when it prints them. Print the keys and the values separately.", v.str(t))
		} else if !v.isPrintable(t) && !v.anyIn(t) {
			v.report(diag.UnsupportedLibrary, e, "Printing a value of type '%s' is not supported yet: console.log and console.error print numbers, strings, booleans, null and undefined, and arrays and objects of these (not functions or errors inside them).", v.str(t))
		}
	}
	return false
}

// isConsoleCall reports whether callee is console.log or console.error.
func (v *validator) isConsoleCall(callee *ast.Node) bool {
	if callee.Kind != ast.KindPropertyAccessExpression || !ast.IsIdentifier(callee.Name()) {
		return false
	}
	recv, ok := v.global(callee.Expression())
	member := callee.Name().Text()
	return ok && recv == "console" && (member == "log" || member == "error")
}

// propertyAccess allows .length on arrays and tuples, the array methods of
// arrayMethods (as callees, see arrayCall), size and the methods of maps and
// sets (see collectionMember), the string methods of
// stringMethods (as callees, see stringMember and stringCall), toString
// and toFixed on numbers and toString on booleans (see primitiveMember),
// the members of Math and Number of numbers.go (see mathMember and
// numberStaticMember), message and name of an error (see errorMember), and
// console.log and console.error (as callees). Any other member is
// reported, by name; .length and the other members of strings that depend
// on the encoding are reported as not available (see stringMember).
func (v *validator) propertyAccess(n *ast.Node) bool {
	v.optionalChainValue(n)
	recv, name := n.Expression(), n.Name()
	if cls, ok := v.programClass(ast.SkipParentheses(recv)); ok {
		// A static member, C.x.
		r, err := v.m.Of(v.c.DeclaredTypeOfSymbol(cls))
		if err != nil {
			v.deferred++ // the class is reported at its declaration
			return false
		}
		return v.classMember(n, r.Class(), true)
	}
	if c, ok := v.classOf(v.receiverType(n)); ok {
		return v.classMember(n, c, false)
	}
	if !ast.IsIdentifier(name) {
		return v.reject(n, "Private names are not supported yet.")
	}
	member := name.Text()

	if g, ok := v.global(ast.SkipParentheses(recv)); ok {
		switch {
		case g == "console" && (member == "log" || member == "error") && isCallee(n):
			v.walk(recv)
		case g == "console" && (member == "log" || member == "error"):
			v.report(diag.UnsupportedLibrary, n, "'console.%s' is supported only when called directly, as in 'console.%s(…)'.", member, member)
		case g == "console":
			v.report(diag.UnsupportedLibrary, n, "'console.%s' is not supported yet: only 'console.log' and 'console.error' are.", member)
		case g == "Math":
			v.mathMember(n, member)
		case g == "Number":
			v.numberStaticMember(n, member)
		case g == "Array" && member == "from":
			v.report(diag.UnsupportedLibrary, n, "'Array.from' is supported only when called directly, as in 'Array.from(…)'.")
		case g == "Object":
			v.objectMember(n, member)
		default:
			v.report(diag.UnsupportedLibrary, n, "'%s.%s' is not supported yet.", g, member)
		}
		return false
	}

	t := v.receiverType(n)
	if i, ok := v.ifaceOf(t); ok {
		return v.ifaceMember(n, i)
	}
	if u, ok := v.unionOf(t); ok {
		return v.unionMember(n, u)
	}
	switch {
	case v.isDict(t):
		return v.dictMember(n, member)
	case v.isShape(t):
		return v.shapeMember(n)
	case v.isString(t):
		return v.stringMember(n, member)
	case v.isNumber(t):
		return v.primitiveMember(n, member, "number")
	case v.isBoolean(t):
		return v.primitiveMember(n, member, "boolean")
	case v.isArray(t) && member == "length":
		if isWriteTarget(n) {
			v.report(diag.UnsupportedLibrary, n, "Assigning to 'length' is not supported yet.")
			return false
		}
	case v.isArray(t) && arrayMethods[member]:
		if !isCallee(n) {
			v.report(diag.UnsupportedLibrary, n, "'%s' is supported only when called directly, as in 'xs.%s(…)'.", member, member)
			return false
		}
	case v.isArray(t) && iteratorMethods[member]:
		// Not a call, which iteratorCall checks.
		v.report(diag.UnsupportedLibrary, n, "'%s' is supported only when called directly, as in 'xs.%s(…)'.", member, member)
		return false
	case v.isArray(t):
		v.report(diag.UnsupportedLibrary, n, "The array property '%s' is not supported yet: the supported ones are length and the methods %s, and entries, keys and values where their values are consumed at once.", member, arrayMethodList)
		return false
	case v.isTuple(t):
		if !v.tupleMember(n, t, member) {
			return false
		}
	case v.isCollection(t):
		if !v.collectionMember(n, t, member) {
			return false
		}
	case v.isError(t):
		return v.errorMember(n, member)
	case !v.mappable(t):
		// The receiver's type has no Go representation; that is reported
		// where the receiver comes from (its declaration, or the
		// library global or literal it is built from).
		v.deferred++
	default:
		v.report(diag.UnsupportedLibrary, n, "The property '%s' of type '%s' is not supported yet.", member, v.str(v.c.BaseTypeOfLiteralType(t)))
		return false
	}
	v.walk(recv)
	return false
}

// elementAccess allows indexing arrays with a number, tuples with a
// number literal (see tupleIndex) and dictionaries with a string or a number
// (see dictIndex). Indexing a string is
// reported as not available (msgStringIndex).
func (v *validator) elementAccess(n *ast.Node) bool {
	v.optionalChainValue(n)
	e := n.AsElementAccessExpression()
	t := v.receiverType(n)
	if v.isSymbolIterator(n) {
		v.report(diag.UnsupportedType, n, "An iterator as a value is not supported: 'Symbol.iterator' has no representation in weasel-ts. Iterate the value itself with 'for…of', or make an array of its values with 'Array.from(%s)'.", iteratorText(n.Expression()))
		return false
	}
	if v.isString(t) {
		v.report(diag.UnsupportedLibrary, n, msgStringIndex)
		return false
	}
	if v.isDict(t) {
		return v.dictIndex(n)
	}
	if !v.isArray(t) {
		if !v.mappable(t) {
			v.deferred++ // as in propertyAccess
			return true
		}
		if v.isTuple(t) {
			return v.tupleIndex(n, t)
		}
		return v.reject(n, "Indexing a value of type '%s' is not supported yet: only arrays, tuples and dictionaries (Record<string, V>) can be indexed.", v.str(t))
	}
	if it := v.typeOf(e.ArgumentExpression); !v.isNumber(it) && !v.anyIn(it) {
		return v.reject(e.ArgumentExpression, "An index of type '%s' is not supported yet: arrays are indexed by numbers.", v.str(it))
	}
	return true
}

// spread allows a spread element ...xs of an iterable (see isIterable): in an array literal, as
// an argument of console.log or console.error, and as an argument that the
// checker matches to a rest parameter (tsc rejects most other spread
// arguments, but not all: f(...xs) for a function whose parameters are all
// optional is accepted).
func (v *validator) spread(n *ast.Node) bool {
	e := n.Expression()
	m := v.mark()
	v.walk(e)
	if v.since(m) {
		return false
	}
	if t := v.typeOf(e); v.isTuple(t) {
		return v.reject(n, "Spreading a tuple of type '%s' is not supported yet: write its elements one by one, as in 't[0], t[1]'.", v.str(t))
	} else if isIteratorType(t) && !v.isIterable(e) {
		v.deferred++
		return false
	} else if !v.isIterable(e) && !v.anyIn(t) {
		return v.reject(n, "Spreading a value of type '%s' is not supported yet: only arrays, strings, maps, sets and their iterators can be spread.", v.str(v.c.BaseTypeOfLiteralType(t)))
	}
	p, _ := parentSkippingParens(n)
	switch {
	case p == nil:
	case p.Kind == ast.KindArrayLiteralExpression:
		return false
	case p.Kind == ast.KindCallExpression && v.isConsoleCall(p.Expression()):
		return false
	case p.Kind == ast.KindCallExpression:
		sig := v.c.ResolvedSignature(p)
		i := slices.Index(p.Arguments(), n)
		if params := sig.Parameters(); sig.HasRestParameter() && i >= len(params)-1 {
			return false
		}
		return v.reject(n, "A spread argument is supported only where it fills a rest parameter (...xs: T[]): weasel-ts passes each other parameter one value.")
	}
	return v.reject(n, "A spread element is supported only in an array literal or in the arguments of a call.")
}

// arrayLiteral checks that an array literal's type has a Go representation,
// unless its type is decided by its context: a declaration (whose type is
// checked) or a contextual type (as of a parameter, checked where declared).
func (v *validator) arrayLiteral(n *ast.Node) bool {
	if p := n.Parent; p != nil && p.Kind == ast.KindVariableDeclaration && p.Initializer() == n {
		return true
	}
	if ctx := v.c.ContextualType(n); !ctx.IsZero() && (v.mappable(ctx) || !isPatternDefault(n)) && v.tupleContextFits(n, ctx) {
		return true
	}
	t := v.typeOf(n)
	if _, err := v.m.ValueOf(t); err != nil {
		v.checkType(n, nil, "the array literal", t, false, false)
	}
	return true
}

// isPatternDefault reports whether n is the default value of an element of
// a destructuring pattern, whose contextual type comes from the pattern and
// may be a tuple ([a, b] = [0, 0]).
func isPatternDefault(n *ast.Node) bool {
	p, c := parentSkippingParens(n)
	switch {
	case p == nil:
		return false
	case p.Kind == ast.KindBindingElement:
		return p.Initializer() == c
	case p.Kind == ast.KindShorthandPropertyAssignment:
		return p.AsShorthandPropertyAssignment().ObjectAssignmentInitializer == c
	case p.Kind == ast.KindBinaryExpression:
		b := p.AsBinaryExpression()
		return b.Right == c && b.OperatorToken.Kind == ast.KindEqualsToken && ast.IsAssignmentTarget(p)
	}
	return false
}

// --- Types ---

// typeReference allows Array<T>, Error, TypeError, RangeError, Map<K, V>,
// Set<T>, ReadonlyMap<K, V>, ReadonlySet<T> and Record<string, V> of the
// standard library, and the interfaces and type aliases the program
// declares. A reference to a declared type that has no representation is
// not reported: the declaration is (see interfaceDeclaration and
// typeAliasDeclaration); one to a type that has one is checked where it
// is used, as any type.
func (v *validator) typeReference(n *ast.Node) bool {
	r := n.AsTypeReferenceNode()
	if ast.IsIdentifier(r.TypeName) {
		s := v.c.SymbolAtLocation(r.TypeName)
		if !s.IsZero() && !isLibrary(s) {
			if len(n.TypeArguments()) > 0 || !v.declaredTypeMaps(v.c.DeclaredTypeOfSymbol(s)) {
				v.deferred++
			}
			return false
		}
		if _, ok := typemap.ErrorName(s); ok && len(n.TypeArguments()) == 0 {
			return false
		}
		if r.TypeName.Text() == "Array" && len(n.TypeArguments()) == 1 {
			v.walkAll(n.TypeArguments())
			return false
		}
		if _, ok := typemap.CollectionName(s); ok {
			return v.collectionType(n)
		}
		if r.TypeName.Text() == "Record" && s.IsStandardLibrary() && len(n.TypeArguments()) == 2 {
			return v.recordType(n)
		}
		if iteratorTypes[r.TypeName.Text()] && s.IsStandardLibrary() {
			v.report(diag.UnsupportedType, n, "Type '%s' is not supported: an iterator is not a value in weasel-ts. Use an array instead, made with 'Array.from(…)', or the type Map or Set of the collection itself.", scanner.GetTextOfNode(n))
			return false
		}
	}
	v.report(diag.UnsupportedType, n, "Type '%s' is not supported yet.", scanner.GetTextOfNode(n))
	return false
}

// typeOperator allows readonly T[] and readonly [A, B].
func (v *validator) typeOperator(n *ast.Node) bool {
	o := n.AsTypeOperatorNode()
	if o.Operator == ast.KindReadonlyKeyword && (o.Type.Kind == ast.KindArrayType || o.Type.Kind == ast.KindTupleType) {
		return true
	}
	v.report(diag.UnsupportedType, n, "Type '%s' is not supported yet.", scanner.GetTextOfNode(n))
	return false
}

// literalType allows number, string and boolean literal types, -1
// included, and the type null.
func (v *validator) literalType(n *ast.Node) bool {
	lit := n.AsLiteralTypeNode().Literal
	switch lit.Kind {
	case ast.KindNumericLiteral, ast.KindStringLiteral, ast.KindNoSubstitutionTemplateLiteral, ast.KindTrueKeyword, ast.KindFalseKeyword:
		return true
	case ast.KindNullKeyword:
		return false
	case ast.KindPrefixUnaryExpression:
		if u := lit.AsPrefixUnaryExpression(); u.Operator == ast.KindMinusToken && u.Operand.Kind == ast.KindNumericLiteral {
			return false
		}
	}
	v.report(diag.UnsupportedType, n, "Type '%s' is not supported yet.", scanner.GetTextOfNode(n))
	return false
}

// functionType allows non-generic function types; their parameters are
// checked as parameters.
func (v *validator) functionType(n *ast.Node) bool {
	if len(n.TypeParameters()) > 0 {
		v.report(diag.UnsupportedType, n, "Generic function types are not supported yet.")
		return false
	}
	return true
}
