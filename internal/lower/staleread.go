package lower

import (
	"go/ast"
	"go/token"
	"strconv"

	"github.com/microsoft/TypeScript/tsc/internal/scanner"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Lowering stale reads (WSL-T-0026): reads of a reference whose narrowing a
// call or an aliased write may have undone, which stale.go finds. Where Rule 0
// of WSL-A-0003 would convert the reference to its narrowed type, a stale read
// is lowered by what uses it:
//
//   - An operator, a condition, a comparison, typeof, a template or a print
//     takes the value in its declared representation (open) and gives what
//     JavaScript gives: k + 1 is rt.AnyToNumber(rt.OptAny(k)) + 1, NaN where
//     k is undefined.
//   - A receiver, a callee, an iterated or a destructured value that is
//     absent throws JavaScript's TypeError, with V8's message (position):
//     rt.Need(cur, "Cannot read properties of undefined (reading 'n')").n.
//   - Anything else is a slot of a type (slot, fit). If the slot holds every
//     value that the reference may have, the value converts to it from its
//     declared representation. Otherwise a variable is rejected (WSL2010),
//     and a property or an element, or a variable that may not have been
//     assigned yet (see tdz.go), is checked where the program runs:
//     x.Value(), rt.Held(x), rt.HeldAs(x, …) and the like trap unless the
//     value has the slot's type.
//
// expr gives a stale read the second or the third treatment, so code that
// does not ask for more is safe; open is for code that handles the declared
// representation. A result that Go could not represent makes its operand a
// slot of the narrowed type: k ?? "x" where the checker takes k for a number,
// v + 1 where it takes v for a string but v may be a number, the falsy value
// of k && b, and a member that only the narrowed type has (s.radius).
// A program cannot assign or destructure a property through a union, even one
// that every member has, so those too go through the narrowed type.

// staleValue describes the values that a stale read may give although its
// type excludes them.
type staleValue struct {
	node *tsast.Node
	// undef and null report the absent values, and reps the representations
	// of the others.
	undef, null bool
	reps        []typemap.Rep
}

func (s *staleValue) absent() bool { return s.undef || s.null }

// without returns s without null and undefined, or nil if nothing is left.
func (s *staleValue) without() *staleValue {
	if s == nil || len(s.reps) == 0 {
		return nil
	}
	return &staleValue{node: s.node, reps: s.reps}
}

// defined returns s without undefined, or nil if nothing is left.
func (s *staleValue) defined() *staleValue {
	if s == nil || !s.null && len(s.reps) == 0 {
		return nil
	}
	return &staleValue{node: s.node, null: s.null, reps: s.reps}
}

// staleRef returns the reference that e is, in parentheses or not, if it is a
// stale read that is not being lowered with another type already.
func (l *lowerer) staleRef(e *tsast.Node) *tsast.Node {
	n := skipParens(e)
	if l.st == nil || l.st.stale[n] == 0 || l.unnarrowed[n] {
		return nil
	}
	if _, bound := l.bound[n]; bound {
		return nil
	}
	return n
}

// staleValues returns what the stale read n may give (see staleValue).
func (l *lowerer) staleValues(n *tsast.Node) *staleValue {
	m, k := l.st.stale[n], l.st.keys[l.st.nodes[n].key]
	s := &staleValue{node: n, undef: m&memberUndefined != 0, null: m&memberNull != 0}
	for i, r := range k.reps {
		if m&memberAt(i) != 0 {
			s.reps = append(s.reps, r)
		}
	}
	return s
}

// open lowers e for a use that takes a value of any type: a stale read in the
// representation of its declared type, marked as stale, and anything else as
// expr does.
func (l *lowerer) open(e *tsast.Node) value {
	n := l.staleRef(e)
	if n == nil {
		if c := skipParens(e); c.Kind == tsast.KindBinaryExpression && c.AsBinaryExpression().OperatorToken.Kind == tsast.KindEqualsToken {
			if _, bound := l.bound[c]; !bound {
				return l.assignValue(c)
			}
		}
		return l.expr(e)
	}
	return l.staleLoad(n, func() value {
		if isShorthandName(n) {
			return l.reference(n)
		}
		return l.expr(n)
	})
}

// staleLoad returns load's value, a read of the reference n: in the
// representation of its declared type, marked as stale, if n is a stale read.
func (l *lowerer) staleLoad(n *tsast.Node, load func() value) value {
	if l.staleRef(n) == nil {
		return load()
	}
	l.unnarrowed[n] = true
	defer delete(l.unnarrowed, n)
	v := load()
	v.stale = l.staleValues(n)
	return v
}

// raw is open for a use that treats every value of the representation as
// JavaScript does.
func (l *lowerer) raw(e *tsast.Node) value {
	v := l.open(e)
	v.stale = nil
	return v
}

// shorthand is open for the variable that the shorthand property p reads.
func (l *lowerer) shorthand(p *tsast.Node) value {
	e := p.Name()
	return l.staleLoad(e, func() value { return l.referenceTo(l.c.ShorthandAssignmentValueSymbol(p), e) })
}

// maybeAbsent is raw for a use that takes null and undefined, but otherwise
// only a value of the narrowed type.
func (l *lowerer) maybeAbsent(e *tsast.Node) value {
	v := l.open(e)
	if v.stale.without() == nil {
		v.stale = nil
		return v
	}
	to := l.valueRepOf(l.c.NonNullableType(l.typeAt(v.stale.node)), e)
	if v.rep.Kind() == typemap.KindNullish {
		return l.convert(v, typemap.NullishOf(to), e)
	}
	return l.convert(v, to.OrAbsent(v.rep.Absent()), e)
}

// declaredRead returns the representation of the outermost link n of an
// optional chain, a stale read, in its declared type.
func (l *lowerer) declaredRead(n *tsast.Node) typemap.Rep {
	recv := l.c.NonNullableType(l.c.TypeAtLocation(n.Expression()))
	if isDictAccess(l.c, n) {
		full, _ := fullRead(nil, l.repOf(l.c.IndexSignatures(recv)[0].Value, n))
		return full
	}
	if t := declaredTypeOf(l.c, n); !t.IsZero() {
		return l.valueRepOf(t, n).WithUndefined()
	}
	full, _ := fullRead(nil, l.repOf(l.c.ElementTypeOfArrayType(recv), n))
	return full
}

// slot lowers e, converted to the representation to of the slot that its value
// flows into.
func (l *lowerer) slot(e *tsast.Node, to typemap.Rep) value {
	if n := l.staleRef(e); n != nil && l.position(n) != nil {
		return l.convert(l.expr(e), to, e) // the receiver of a method
	}
	return l.convert(l.open(e), to, e)
}

// narrowedRep returns the representation of the checker's type of the
// reference n.
func (l *lowerer) narrowedRep(n *tsast.Node) typemap.Rep {
	return l.valueRepOf(l.typeAt(n), n)
}

// staleExpr lowers the stale read n where its use asks for its narrowed type.
func (l *lowerer) staleExpr(n *tsast.Node) value {
	never := l.typeAt(n).Kind() == tsc.KindNever
	if pos := l.position(n); pos != nil && !never {
		v := l.open(n)
		to := l.valueRepOf(l.c.NonNullableType(l.typeAt(n)), n)
		if pos.at && v.stale.absent() {
			// The key is part of the message: see checkedAt.
			at := v
			v = l.fitPresent(v, to, n)
			v.at = &at
			return v
		}
		v = l.need(v, pos)
		return l.convert(v, to, n)
	}
	if never {
		if l.rejects(l.staleValues(n)) {
			l.rejectStale(n)
			return bad(typemap.Float64)
		}
		return l.neverValue()
	}
	v := l.open(n)
	to := l.narrowedRep(n)
	if isAbsentRep(to) {
		return v
	}
	return l.convert(v, to, n)
}

// fitPresent converts v, which the caller tests for null and undefined
// itself, to the representation to but for those: a value that is still
// absent where v is.
func (l *lowerer) fitPresent(v value, to typemap.Rep, n *tsast.Node) value {
	if v.stale.without() == nil && v.rep.IsReference() {
		return value{x: v.x, rep: to, pure: v.pure}
	}
	if v.rep.Kind() == typemap.KindNullish && v.stale.without() == nil {
		return value{x: v.x, rep: to, pure: v.pure}
	}
	return l.convert(v, to, n)
}

// isVariable reports whether the reference n is a variable, not a path.
func (l *lowerer) isVariable(n *tsast.Node) bool { return n.Kind == tsast.KindIdentifier }

// rejects reports whether a program that uses a stale read where the values s
// cannot go is rejected: one of a variable, unless the value can only be the
// undefined of a variable that has not been assigned yet (see tdz.go), which is
// checked where the program runs.
func (l *lowerer) rejects(s *staleValue) bool {
	return l.isVariable(s.node) && !(s.undef && !s.null && len(s.reps) == 0 && l.mayBeUnset(refSymbol(l.c, s.node)))
}

// rejectStale reports the stale read of the variable n where its narrowed
// type is needed.
func (l *lowerer) rejectStale(n *tsast.Node) {
	if l.st.rejected[n] {
		return
	}
	l.st.rejected[n] = true
	p := tsc.PositionOf(n)
	name := n.Text()
	want, declared := l.c.TypeToString(l.st.typeOf(n)), l.c.TypeToString(l.c.TypeOfSymbol(refSymbol(l.c, n)))
	l.diags = append(l.diags, diag.StaleNarrowing.At(p.File, p.Line, p.Col,
		"'%s' is used here as '%s', but a call since it was tested or assigned may have changed it, which TypeScript does not see: it may be any '%s'. Copy it to a const right after the test, before the call, as in 'const %s = %s;', and use the copy, or test '%s' again after the call.",
		name, want, declared, copyName(name), name, name))
}

// copyName suggests a name for a copy of the variable name.
func copyName(name string) string { return name + "Now" }

// fit converts the stale value v to the representation to of the slot that it
// flows into (see the top of this file).
func (l *lowerer) fit(v value, to typemap.Rep, node *tsast.Node) value {
	s := v.stale
	v.stale = nil
	if to.Kind() == typemap.KindNever || to.Kind() == typemap.KindVoid {
		if l.rejects(s) {
			l.rejectStale(s.node)
			return bad(to)
		}
		return l.convert(l.neverValue(), to, node)
	}
	lost := staleValue{node: s.node, undef: s.undef && !acceptsAbsent(to, false), null: s.null && !acceptsAbsent(to, true)}
	for _, r := range s.reps {
		if !accepts(to, r) {
			lost.reps = append(lost.reps, r)
		}
	}
	if !lost.absent() && len(lost.reps) == 0 {
		return l.convert(v, to, node)
	}
	if l.rejects(&lost) {
		l.rejectStale(s.node)
		return bad(to)
	}
	if lost.absent() {
		v = l.held(v, to, lost)
	}
	if len(lost.reps) == 0 {
		return l.convert(v, to, node)
	}
	switch {
	case isMixed(v.rep) && isMixed(to):
		args := []ast.Expr{v.x}
		for _, m := range []struct {
			m    typemap.MixedMembers
			name string
		}{
			{typemap.MixedNumber, "number"}, {typemap.MixedString, "string"}, {typemap.MixedBoolean, "boolean"},
			{typemap.MixedUndefined, "undefined"}, {typemap.MixedNull, "null"},
		} {
			if to.Members()&m.m != 0 {
				args = append(args, quote(m.name))
			}
		}
		return value{x: rtCall("HeldAny", args...), rep: to}
	case present(to).Kind() != typemap.KindClass:
		// The conversions to other representations trap by themselves.
		return l.convert(v, to, node)
	}
	// The conversion to a class gives nil for an object of another one.
	cls := present(to).Present()
	if v.rep.Kind() == typemap.KindNullish {
		if to.Kind() == typemap.KindNullish {
			f := l.heldAs(v.rep.Elem(), cls, node)
			return value{x: rtCall("MapNullish", v.x, f), rep: to}
		}
		v = l.convert(v, v.rep.Elem().OrAbsent(absentOr(to, typemap.Undefined)), node)
	}
	from := v.rep
	x := rtCall("HeldAs", v.x, l.converter(from.Present(), cls, node))
	return l.convert(value{x: x, rep: cls.OrAbsent(from.Absent())}, to, node)
}

// absentOr returns the absent value of r, or def if it has none.
func absentOr(r, def typemap.Rep) typemap.Rep {
	if a := r.Absent(); !a.IsZero() {
		return a
	}
	return def
}

// heldAs returns func(v From) To { return rt.HeldAs(v, …) }.
func (l *lowerer) heldAs(from, to typemap.Rep, node *tsast.Node) ast.Expr {
	defer l.enter()()
	v := l.scope.Fresh("v")
	return funcOf([]*ast.Field{{Names: []*ast.Ident{ident(v)}, Type: l.goType(from, node)}}, []ast.Expr{l.goType(to, node)},
		[]ast.Expr{rtCall("HeldAs", ident(v), l.converter(from, to, node))})
}

// held returns v checked for the absent values that it may have (lost) and the
// slot to does not: it traps if it has one.
func (l *lowerer) held(v value, to typemap.Rep, lost staleValue) value {
	switch {
	case v.rep.Kind() == typemap.KindOpt:
		return value{x: methodCall(v.x, "Value"), rep: v.rep.Elem()}
	case v.rep.Kind() == typemap.KindNullish && !acceptsAbsent(to, false) && !acceptsAbsent(to, true):
		return value{x: methodCall(v.x, "Value"), rep: v.rep.Elem()}
	case v.rep.Kind() == typemap.KindNullish:
		return value{x: rtCall("HeldNullish", v.x, ident(boolName(lost.null))), rep: v.rep}
	case isMixed(v.rep):
		args := []ast.Expr{v.x, quote("number"), quote("string"), quote("boolean")}
		if !lost.undef {
			args = append(args, quote("undefined"))
		}
		if !lost.null {
			args = append(args, quote("null"))
		}
		return value{x: rtCall("HeldAny", args...), rep: v.rep}
	}
	return value{x: rtCall("Held", v.x), rep: v.rep.Present()}
}

// --- Positions that need a present value ---

// position is a use of a value that throws a TypeError if the value is null
// or undefined.
type position struct {
	// message returns the message for the absent value, "undefined" or
	// "null".
	message func(absent string) string
	// at reports that the message names a key known only when the program
	// runs (see checkedAt).
	at bool
	// method is the name of a method that is called on the value, or "".
	method string
}

// position returns how the parent of the reference n uses it, or nil if it
// does not need it to be present.
func (l *lowerer) position(n *tsast.Node) *position {
	c, p := n, n.Parent
	for p != nil && (p.Kind == tsast.KindParenthesizedExpression || p.Kind == tsast.KindAsExpression) {
		c, p = p, p.Parent
	}
	if p == nil {
		return nil
	}
	fixed := func(msg func(absent string) string) *position { return &position{message: msg} }
	switch p.Kind {
	case tsast.KindPropertyAccessExpression, tsast.KindElementAccessExpression:
		if p.Expression() != c {
			return nil
		}
		outer := p.Parent
		for outer != nil && outer.Kind == tsast.KindParenthesizedExpression {
			outer = outer.Parent
		}
		if outer != nil && outer.Kind == tsast.KindDeleteExpression {
			return fixed(func(string) string { return "Cannot convert undefined or null to object" })
		}
		key := ""
		if p.Kind == tsast.KindPropertyAccessExpression {
			key = p.Name().Text()
		} else if i, ok := tsc.TupleIndex(p); ok {
			key = strconv.Itoa(i)
		} else {
			i := skipParens(p.AsElementAccessExpression().ArgumentExpression)
			if !tsast.IsNumericLiteral(i) && !tsast.IsStringLiteral(i) {
				return &position{at: true}
			}
			key = i.Text()
		}
		if _, plain := writeKind(p); plain {
			if hasDefault(p) {
				return nil // JavaScript evaluates the default before it throws
			}
			return fixed(func(a string) string { return "Cannot set properties of " + a + " (setting '" + key + "')" })
		}
		pos := fixed(func(a string) string { return "Cannot read properties of " + a + " (reading '" + key + "')" })
		if p.Kind == tsast.KindPropertyAccessExpression && outer != nil && outer.Kind == tsast.KindCallExpression && skipParens(outer.Expression()) == p {
			pos.method = key
		}
		return pos
	case tsast.KindSpreadElement:
		text := sourceText(n)
		short := func(a string) string { return text + " is not iterable" }
		g := p.Parent
		if g.Kind == tsast.KindArrayLiteralExpression {
			return fixed(short)
		}
		spreads, args := 0, g.Arguments()
		for _, a := range args {
			if a.Kind == tsast.KindSpreadElement {
				spreads++
			}
		}
		if spreads == 1 && args[len(args)-1] == p {
			return fixed(func(a string) string { return short(a) + " (cannot read property " + a + ")" })
		}
		return fixed(notIterable)
	case tsast.KindForOfStatement:
		if p.AsForInOrOfStatement().Expression != c {
			return nil
		}
		text := sourceText(n)
		return fixed(func(string) string { return text + " is not iterable" })
	case tsast.KindVariableDeclaration:
		if p.Initializer() != c || !tsast.IsBindingPattern(p.Name()) {
			return nil
		}
		return fixed(patternMessage(bindingPattern(p.Name()), n, true))
	case tsast.KindBinaryExpression:
		b := p.AsBinaryExpression()
		switch b.OperatorToken.Kind {
		case tsast.KindEqualsToken:
			if lhs := skipParens(b.Left); b.Right == c && (lhs.Kind == tsast.KindObjectLiteralExpression || lhs.Kind == tsast.KindArrayLiteralExpression) {
				return fixed(patternMessage(assignmentPattern(lhs), n, false))
			}
		case tsast.KindInKeyword:
			if b.Right != c {
				return nil
			}
			k := skipParens(b.Left)
			if !tsast.IsStringLiteral(k) && !tsast.IsNumericLiteral(k) {
				return &position{at: true} // see staleIn
			}
			return fixed(func(a string) string { return "Cannot use 'in' operator to search for '" + k.Text() + "' in " + a })
		}
	}
	return nil
}

// hasDefault reports whether the target n of a destructuring assignment has a
// default value.
func hasDefault(n *tsast.Node) bool {
	p := n.Parent
	for p.Kind == tsast.KindParenthesizedExpression {
		n, p = p, p.Parent
	}
	if p.Kind != tsast.KindBinaryExpression || p.AsBinaryExpression().Left != n {
		return false
	}
	g := p.Parent
	return g.Kind == tsast.KindPropertyAssignment || g.Kind == tsast.KindArrayLiteralExpression && tsast.IsAssignmentTarget(g)
}

// notIterable is V8's message for iterating an absent value that it does not
// name.
func notIterable(absent string) string {
	if absent == "null" {
		absent = "object null"
	}
	return absent + " is not iterable (cannot read property Symbol(Symbol.iterator))"
}

// patternMessage returns V8's message for destructuring the absent value of n
// with p, in a declaration (decl) or an assignment.
func patternMessage(p *pattern, n *tsast.Node, decl bool) func(string) string {
	text := sourceText(n)
	if p.array {
		if decl && tsast.IsIdentifier(n) {
			return func(string) string { return text + " is not iterable" }
		}
		return notIterable
	}
	if len(p.elems) == 0 || p.elems[0].rest {
		return func(a string) string { return "Cannot destructure '" + text + "' as it is " + a + "." }
	}
	e := p.elems[0]
	if e.def != nil || e.target != nil && !tsast.IsIdentifier(e.target) {
		return func(a string) string { return "Cannot read properties of " + a + " (reading '" + e.key + "')" }
	}
	return func(a string) string {
		return "Cannot destructure property '" + e.key + "' of '" + text + "' as it is " + a + "."
	}
}

// sourceText returns the reference n as V8 writes it in a message.
func sourceText(n *tsast.Node) string {
	n = skipParens(n)
	switch n.Kind {
	case tsast.KindPropertyAccessExpression:
		dot := "."
		if n.QuestionDotToken() != nil {
			dot = "?."
		}
		return sourceText(n.Expression()) + dot + n.Name().Text()
	case tsast.KindElementAccessExpression:
		i := skipParens(n.AsElementAccessExpression().ArgumentExpression)
		if tsast.IsStringLiteral(i) {
			return sourceText(n.Expression()) + "." + i.Text()
		}
		return sourceText(n.Expression()) + "[" + sourceText(i) + "]"
	case tsast.KindIdentifier, tsast.KindNumericLiteral:
		return n.Text()
	}
	return scanner.GetTextOfNode(n)
}

// harmless reports whether evaluating e has no effect that the program can
// see, so that it may be left out where JavaScript evaluates it and then
// throws.
func (l *lowerer) harmless(e *tsast.Node) bool {
	ok := true
	walkExpr(e, func(n *tsast.Node) bool {
		switch n.Kind {
		case tsast.KindArrowFunction:
			return false
		case tsast.KindCallExpression, tsast.KindNewExpression, tsast.KindDeleteExpression, tsast.KindSpreadElement:
			ok = false
		case tsast.KindPropertyAccessExpression:
			ok = ok && !l.st.runsAccessor(n)
		}
		if write, _ := writeKind(n); write || l.staleRef(n) != nil || l.isChecked(n) {
			ok = false
		}
		return ok
	})
	return ok
}

// need returns the present value of v, a stale read in its declared
// representation used in the position pos, and throws where it is absent.
func (l *lowerer) need(v value, pos *position) value {
	s := v.stale
	u, n := quote(pos.message("undefined")), quote(pos.message("null"))
	// A string or number with a method that no other primitive has.
	if isMixed(v.rep) && len(s.reps) > 0 {
		narrowed := l.narrowedRep(s.node)
		other := pos.method != "" && pos.method != "toString"
		if other && (narrowed.Kind() == typemap.KindString || narrowed.Kind() == typemap.KindFloat64) {
			not := quote(sourceText(s.node) + "." + pos.method + " is not a function")
			return value{x: rtGenericCall("NeedAny", l.goType(narrowed, s.node), v.x, u, n, not), rep: narrowed}
		}
	}
	if !s.absent() {
		return v
	}
	rest := s.without()
	switch {
	case v.rep.Kind() == typemap.KindOpt:
		msg := u
		if v.rep.Absent().Kind() == typemap.KindNull {
			msg = n
		}
		return value{x: rtCall("NeedOpt", v.x, msg), rep: v.rep.Elem(), stale: rest}
	case v.rep.Kind() == typemap.KindNullish:
		return value{x: rtCall("NeedNullish", v.x, u, n), rep: v.rep.Elem(), stale: rest}
	case isMixed(v.rep):
		return value{x: rtGenericCall("NeedAny", ident("any"), v.x, u, n, quote("")), rep: v.rep, stale: rest}
	case v.rep.Absent().Kind() == typemap.KindNull:
		return value{x: rtCall("Need", v.x, n), rep: v.rep.Present(), stale: rest}
	}
	return value{x: rtCall("Need", v.x, u), rep: v.rep.Present(), stale: rest}
}

// checkedAt returns the object recv of an element access with the key key (an
// expression that can be evaluated more than once), which throws where it is
// absent, if recv is a stale read (see staleExpr). set reports that the
// element is assigned.
func checkedAt(recv value, key ast.Expr, set bool) ast.Expr {
	if recv.at == nil {
		return recv.x
	}
	r := recv.at.rep
	switch {
	case r.Kind() == typemap.KindNullish:
		return rtCall("NeedNullishAt", recv.x, key, ident(boolName(set)))
	case r.Absent().Kind() == typemap.KindNull:
		return rtCall("NeedAt", recv.x, key, quote("null"), ident(boolName(set)))
	}
	return rtCall("NeedAt", recv.x, key, quote("undefined"), ident(boolName(set)))
}

// getAt returns recv.Get(key), for a recv that may be a stale read (see
// checkedAt) of an element whose Go type is an rt.Opt of elem.
func (l *lowerer) getAt(recv, key value, node *tsast.Node) ast.Expr {
	if recv.at == nil {
		return methodCall(recv.x, "Get", key.x)
	}
	k := l.typed(key, key.rep, node)
	if key.k != nil || isLiteralExpr(key.x) || isIdent(key.x) && recv.pure {
		return methodCall(checkedAt(recv, k, false), "Get", key.x)
	}
	defer l.enter()()
	o, i := l.scope.Fresh("o"), l.scope.Fresh("i")
	tmp := recv
	tmp.x = ident(o)
	return iife(l.goType(typemap.OptOf(recv.rep.Elem()), node),
		assignStmt(ident(o), token.DEFINE, recv.x),
		assignStmt(ident(i), token.DEFINE, k),
		&ast.ReturnStmt{Results: []ast.Expr{methodCall(checkedAt(tmp, ident(i), false), "Get", ident(i))}})
}

// staleAssign lowers the plain assignment n of a property or element of a
// stale reference that may be absent: JavaScript evaluates the object, the
// key and the value before it throws. They go into temporaries, and the
// assignment is lowered with those.
func (l *lowerer) staleAssign(n, lhs, rhs *tsast.Node, asValue bool) ([]ast.Stmt, value, bool) {
	if lhs.Kind != tsast.KindPropertyAccessExpression && lhs.Kind != tsast.KindElementAccessExpression {
		return nil, value{}, false
	}
	recv := l.staleRef(lhs.Expression())
	if recv == nil || !l.staleValues(recv).absent() {
		return nil, value{}, false
	}
	if !asValue {
		defer l.enter()()
	}
	var pre []ast.Stmt
	hold := func(e *tsast.Node, v value, base string) value { return l.hold(&pre, e, v, base) }
	bind := func(e *tsast.Node, v value) {
		e = skipParens(e)
		l.bound[e] = v
	}
	obj := hold(recv, l.open(recv), "o")
	pos := l.position(recv)
	var key value
	if pos.at {
		k := lhs.AsElementAccessExpression().ArgumentExpression
		if isDictAccess(l.c, lhs) {
			key = hold(k, l.dictKey(k), "k")
		} else {
			key = hold(k, l.slot(k, typemap.Float64), "i")
		}
		bind(k, key)
		defer delete(l.bound, skipParens(k))
	}
	bind(rhs, hold(rhs, l.open(rhs), "v"))
	defer delete(l.bound, skipParens(rhs))
	to := l.valueRepOf(l.c.NonNullableType(l.typeAt(recv)), recv)
	if pos.at {
		v := l.fitPresent(obj, to, recv)
		v.at = &obj
		v.x = checkedAt(v, l.typed(key, key.rep, recv), true)
		v.at, v.pure = nil, false
		l.bound[recv] = v
	} else {
		l.bound[recv] = l.convert(l.need(obj, pos), to, recv)
	}
	defer delete(l.bound, recv)
	stmts, v := l.assign(n, asValue)
	stmts = append(pre, stmts...)
	if !asValue {
		stmts = []ast.Stmt{at(l, &ast.BlockStmt{List: stmts}, n)}
	}
	return stmts, v, true
}

// hold evaluates v, the value of e, into a temporary, whose declaration it
// appends to pre, unless it is a constant.
func (l *lowerer) hold(pre *[]ast.Stmt, e *tsast.Node, v value, base string) value {
	if v.x == nil || v.never || v.k != nil || isLiteralExpr(v.x) || isNil(v.x) {
		return v
	}
	tmp := l.scope.Fresh(base)
	*pre = append(*pre, at(l, assignStmt(ident(tmp), token.DEFINE, l.typed(v, v.rep, e)), e))
	v.x, v.pure = ident(tmp), true
	return v
}

// staleMethod lowers the call n of a method of a string or number that is a
// stale read of a mixed union, where the arguments have effects: JavaScript
// evaluates them before it finds that another primitive has no such method.
func (l *lowerer) staleMethod(n, callee *tsast.Node, args []*tsast.Node) (value, bool) {
	if callee.Kind != tsast.KindPropertyAccessExpression {
		return value{}, false
	}
	recv := l.staleRef(callee.Expression())
	if recv == nil || len(l.staleValues(recv).reps) == 0 {
		return value{}, false
	}
	pos := l.position(recv)
	narrowed := l.narrowedRep(recv)
	if pos == nil || pos.method == "" || pos.method == "toString" || narrowed.Kind() != typemap.KindString && narrowed.Kind() != typemap.KindFloat64 {
		return value{}, false
	}
	harmless := true
	for _, a := range args {
		harmless = harmless && l.harmless(a)
	}
	if harmless {
		return value{}, false // see need
	}
	defer l.enter()()
	var pre []ast.Stmt
	v := l.open(recv)
	stale := v.stale
	v.stale = nil
	if stale.absent() {
		v = l.need(value{x: v.x, rep: v.rep, stale: &staleValue{node: recv, undef: stale.undef, null: stale.null}}, pos)
	}
	v = l.hold(&pre, recv, v, "v")
	for _, a := range args {
		l.bound[skipParens(a)] = l.hold(&pre, a, l.open(a), "a")
		defer delete(l.bound, skipParens(a))
	}
	l.bound[recv] = l.need(value{x: v.x, rep: v.rep, stale: stale}, pos)
	defer delete(l.bound, recv)
	res := l.call(n)
	return value{x: iife(l.goType(res.rep, n), append(pre, at(l, &ast.ReturnStmt{Results: []ast.Expr{res.x}}, n))...), rep: res.rep}, true
}

// staleCall lowers the call n of the stale callee: JavaScript evaluates the
// arguments before it finds that the callee is not a function.
func (l *lowerer) staleCall(n, callee *tsast.Node, args []*tsast.Node) (value, bool) {
	ref := l.staleRef(callee)
	if ref == nil || !l.staleValues(ref).absent() {
		return value{}, false
	}
	defer l.enter()()
	raw := l.open(ref)
	fn := raw.rep.Present()
	if raw.rep.Kind() == typemap.KindNullish {
		fn = raw.rep.Elem()
	}
	v := l.callFuncValue(n, callee, args, func(*tsast.Node) value { return value{x: raw.x, rep: fn} })
	call, ok := v.x.(*ast.CallExpr)
	if !ok {
		return v, true
	}
	pos := &position{message: func(string) string { return sourceText(ref) + " is not a function" }}
	check := func(f value) ast.Expr {
		if raw.rep.Kind() == typemap.KindNullish {
			return l.need(value{x: f.x, rep: raw.rep, stale: raw.stale}, pos).x
		}
		return rtCall("NeedFunc", f.x, quote(pos.message("")))
	}
	harmless := true
	for _, a := range args {
		harmless = harmless && l.harmless(a)
	}
	if harmless {
		call.Fun = check(value{x: call.Fun})
		return v, true
	}
	f := l.scope.Fresh("f")
	stmts := []ast.Stmt{at(l, assignStmt(ident(f), token.DEFINE, call.Fun), n)}
	for i, a := range call.Args {
		if !l.readsOutsideCall(a) && !isCall(a) || isNil(a) || isLiteralExpr(a) {
			continue // a constant or a function literal
		}
		tmp := l.scope.Fresh("a")
		stmts = append(stmts, at(l, assignStmt(ident(tmp), token.DEFINE, a), n))
		call.Args[i] = ident(tmp)
	}
	call.Fun = check(value{x: ident(f)})
	if !v.rep.HasGoType() {
		stmts = append(stmts, at(l, &ast.ExprStmt{X: call}, n))
		return value{x: iife(nil, stmts...), rep: v.rep}, true
	}
	stmts = append(stmts, at(l, &ast.ReturnStmt{Results: []ast.Expr{call}}, n))
	return value{x: iife(l.goType(v.rep, n), stmts...), rep: v.rep}, true
}

// bindStaleUnion makes the property access n of a stale union value read the
// property through the whole declared union, where every member has it with
// the representation that the narrowed one gives it: s.kind of an s that may
// be another member. It returns a function that ends the effect, or nil.
func (l *lowerer) bindStaleUnion(n *tsast.Node) func() {
	recv := l.staleRef(n.Expression())
	if recv == nil || n.QuestionDotToken() != nil || !tsast.IsIdentifier(n.Name()) {
		return nil
	}
	s := l.staleValues(recv)
	if len(s.reps) == 0 {
		return nil
	}
	declared := l.c.NonNullableType(declaredTypeOf(l.c, recv))
	if isDictAccess(l.c, recv) || declaredTypeOf(l.c, recv).IsZero() {
		return nil
	}
	r, err := l.m.ValueOf(declared)
	if err != nil || r.Kind() != typemap.KindUnion {
		return nil
	}
	_, rep, why := l.m.UnionMember(r.Union(), n.Name().Text(), declared)
	want, err := l.m.ValueOf(l.typeAt(n))
	if why != "" || rep.Kind() == typemap.KindFunc || err != nil || !rep.Equal(want) || !rep.Absent().IsZero() {
		return nil
	}
	pos := l.position(recv)
	if pos == nil {
		return nil
	}
	v := l.need(l.open(recv), pos)
	v.stale = nil
	l.bound[recv], l.unnarrowed[recv] = l.convert(v, r, recv), true
	return func() {
		delete(l.bound, recv)
		delete(l.unnarrowed, recv)
	}
}

// --- Operators ---

// boxed returns v, a primitive that may be absent, as a value of a mixed
// union.
func (l *lowerer) boxedValue(v value, e *tsast.Node) value {
	v.stale = nil
	return l.convert(v, typemap.MixedOf(0), e)
}

// number lowers e, an operand of an operator on numbers: a stale read converts
// as JavaScript's ToNumber does.
func (l *lowerer) number(e *tsast.Node) value {
	if l.staleRef(e) == nil {
		return l.slot(e, typemap.Float64)
	}
	return l.numberFrom(l.open(e), e)
}

// numberFrom converts the stale value v to a number as ToNumber does.
func (l *lowerer) numberFrom(v value, e *tsast.Node) value {
	return value{x: rtCall("AnyToNumber", l.boxedValue(v, e).x), rep: typemap.Float64}
}

// addend is number for an operand of +, which concatenates strings: a stale
// read that may be one is a slot.
func (l *lowerer) addend(e *tsast.Node) value {
	n := l.staleRef(e)
	if n != nil && l.staleValues(n).maybe(typemap.KindString) {
		return l.slot(e, typemap.Float64)
	}
	return l.number(e)
}

// maybe reports whether s may be a present value of the kind k.
func (s *staleValue) maybe(k typemap.Kind) bool {
	for _, r := range s.reps {
		if r.Kind() == k {
			return true
		}
	}
	return false
}

// isString reports whether the value of e, whose type is a string, is one: it
// is not a stale read.
func (l *lowerer) isString(e *tsast.Node) bool {
	return l.staleRef(e) == nil && l.baseKind(e) == tsc.KindString
}

// staleCompare lowers a comparison (<, <=, >, >=) with a stale operand, or
// reports false if neither is one.
func (l *lowerer) staleCompare(op tsast.Kind, x, y *tsast.Node) (value, bool) {
	if l.staleRef(x) == nil && l.staleRef(y) == nil {
		return value{}, false
	}
	vs := l.operands([]*tsast.Node{x, y}, func(_ int, e *tsast.Node) value { return l.boxedValue(l.open(e), e) })
	fn := map[tsast.Kind]string{
		tsast.KindLessThanToken: "LessAny", tsast.KindLessThanEqualsToken: "LessEqualAny",
		tsast.KindGreaterThanToken: "GreaterAny", tsast.KindGreaterThanEqualsToken: "GreaterEqualAny",
	}[op]
	return value{x: rtCall(fn, vs[0].x, vs[1].x), rep: typemap.Bool}, true
}

// stringFrom converts the stale value v to a string as ToString does.
func (l *lowerer) stringFrom(v value, e *tsast.Node) value {
	r := present(v.rep).Present()
	if r.Kind() != typemap.KindError && !isErrorClass(r) {
		return value{x: rtCall("AnyToString", l.boxedValue(v, e).x), rep: typemap.String}
	}
	// An error: its String method, or the name of the absent value.
	defer l.enter()()
	o := l.scope.Fresh("o")
	name := func(null bool) ast.Stmt {
		s := "undefined"
		if null {
			s = "null"
		}
		return &ast.ReturnStmt{Results: []ast.Expr{quote(s)}}
	}
	stmts := []ast.Stmt{assignStmt(ident(o), token.DEFINE, v.x)}
	obj := value{x: ident(o), rep: r, pure: true}
	switch {
	case v.rep.Kind() == typemap.KindNullish:
		stmts = append(stmts,
			&ast.IfStmt{Cond: methodCall(ident(o), "IsUndefined"), Body: &ast.BlockStmt{List: []ast.Stmt{name(false)}}},
			&ast.IfStmt{Cond: methodCall(ident(o), "IsNull"), Body: &ast.BlockStmt{List: []ast.Stmt{name(true)}}})
		obj.x = methodCall(ident(o), "Value")
	default:
		stmts = append(stmts, &ast.IfStmt{Cond: binary(ident(o), token.EQL, ident("nil")),
			Body: &ast.BlockStmt{List: []ast.Stmt{name(v.rep.Absent().Kind() == typemap.KindNull)}}})
	}
	s := methodCall(obj.x, "String")
	if isErrorClass(r) {
		s = methodCall(errorPart(obj), "String")
	}
	stmts = append(stmts, &ast.ReturnStmt{Results: []ast.Expr{s}})
	return value{x: iife(ident("string"), stmts...), rep: typemap.String}
}

// index lowers e, the index of an array read: a stale read that is not a
// number names no element.
func (l *lowerer) index(e *tsast.Node) value {
	n := l.staleRef(e)
	if n == nil || l.staleValues(n).maybe(typemap.KindString) {
		return l.slot(e, typemap.Float64)
	}
	return value{x: rtCall("IndexAny", l.boxedValue(l.open(e), e).x), rep: typemap.Float64}
}

// staleCombine is combine for a stale current value cur of the target node.
func (l *lowerer) staleCombine(op tsast.Kind, cur value, rhs *tsast.Node) value {
	s := cur.stale
	node := s.node
	if l.baseKind(node) == tsc.KindString {
		if op == tsast.KindPlusEqualsToken && l.isString(rhs) {
			cur = l.stringFrom(cur, node)
		} else {
			cur = l.convert(cur, typemap.String, node)
		}
		return l.concatValues(&cur, l.concatParts(rhs, nil))
	}
	if op == tsast.KindPlusEqualsToken && s.maybe(typemap.KindString) {
		cur = l.convert(cur, typemap.Float64, node)
	} else {
		cur = l.numberFrom(cur, node)
	}
	return l.arith(op, cur, l.operandOf(op, rhs))
}

// operandOf lowers the right operand rhs of the compound assignment op on a
// number.
func (l *lowerer) operandOf(op tsast.Kind, rhs *tsast.Node) value {
	if op == tsast.KindPlusEqualsToken {
		return l.addend(rhs)
	}
	return l.number(rhs)
}

// numeric converts v, the value that ++ or -- reads, to a number.
func (l *lowerer) numeric(v value, e *tsast.Node) value {
	if v.stale != nil {
		return l.numberFrom(v, e)
	}
	return l.convert(v, typemap.Float64, e)
}

// errorMessage lowers the message of an error: a stale read as a string,
// which is empty for undefined.
func (l *lowerer) errorMessage(e *tsast.Node) value {
	if l.staleRef(e) == nil {
		return l.expr(e)
	}
	return value{x: rtCall("MessageAny", l.boxedValue(l.open(e), e).x), rep: typemap.String}
}

// staleAbsent returns the value left, a stale reference to an object that is
// null or undefined, as a value of representation to: the falsy left operand
// of '&&'.
func (l *lowerer) staleAbsent(left value, to typemap.Rep, e *tsast.Node) value {
	s := left.stale
	if s == nil {
		s = &staleValue{node: skipParens(e)}
	}
	absent := func(null bool) value {
		if null {
			return value{rep: typemap.Null, pure: true}
		}
		return value{rep: typemap.Undefined, pure: true}
	}
	undef, null := s.undef && !acceptsAbsent(to, false), s.null && !acceptsAbsent(to, true)
	if (undef || null) && l.rejects(&staleValue{node: s.node, undef: undef, null: null}) {
		l.rejectStale(s.node)
		return bad(to)
	}
	if left.rep.Kind() != typemap.KindNullish {
		if undef || null {
			return value{x: rtGenericCall("Lost", l.goType(to, e), left.x), rep: to}
		}
		return absent(left.rep.Absent().Kind() == typemap.KindNull)
	}
	switch okUndef, okNull := acceptsAbsent(to, false), acceptsAbsent(to, true); {
	case okUndef && okNull:
		if to.Kind() == typemap.KindNullish {
			return value{x: rtGenericCall("AbsentAs", l.goType(to.Elem(), e), left.x), rep: to, pure: true}
		}
	case okUndef || okNull:
		// The one that to holds: the other one traps.
		elem := to.Present()
		if to.Kind() == typemap.KindOpt {
			elem = to.Elem()
		}
		if to.Kind() != typemap.KindMixed {
			x := rtGenericCall("AbsentAs", l.goType(elem, e), rtCall("HeldNullish", left.x, ident(boolName(!okNull))))
			return l.convert(value{x: x, rep: typemap.NullishOf(elem)}, to, e)
		}
	}
	return value{x: rtGenericCall("Lost", l.goType(to, e), left.x), rep: to}
}

// holds reports whether the representation to holds every value of the type
// of e, the right operand of a '??' whose left operand is a stale read.
func (l *lowerer) holds(to typemap.Rep, e *tsast.Node) bool {
	e = skipParens(e)
	switch e.Kind {
	case tsast.KindArrayLiteralExpression:
		return present(to).Kind() == typemap.KindArray || present(to).Kind() == typemap.KindTuple
	case tsast.KindArrowFunction:
		return present(to).Kind() == typemap.KindFunc
	}
	t := l.typeAt(e)
	ts := t.UnionMembers()
	if ts == nil {
		ts = []tsc.Type{t}
	}
	for _, m := range ts {
		switch m.Kind() {
		case tsc.KindNever:
			continue
		case tsc.KindUndefined, tsc.KindVoid:
			if !acceptsAbsent(to, false) {
				return false
			}
			continue
		case tsc.KindNull:
			if !acceptsAbsent(to, true) {
				return false
			}
			continue
		}
		if r, err := l.m.ValueOf(m); err != nil || !accepts(to, r) {
			return false
		}
	}
	return true
}

// assignedStale returns what the assignment n used as a value may give
// although its type, that of its right side, excludes it, or nil.
func (l *lowerer) assignedStale(n *tsast.Node) *staleValue {
	b := n.AsBinaryExpression()
	if b.OperatorToken.Kind != tsast.KindEqualsToken || !l.st.carries(b.Right) {
		return nil
	}
	var out *staleValue
	var visit func(e *tsast.Node)
	visit = func(e *tsast.Node) {
		e = skipParens(e)
		if r := l.staleRef(e); r != nil {
			s := l.staleValues(r)
			if out == nil {
				out = &staleValue{node: r}
			}
			if l.isVariable(r) {
				out.node = r
			}
			out.undef, out.null = out.undef || s.undef, out.null || s.null
			out.reps = append(out.reps, s.reps...)
			return
		}
		switch e.Kind {
		case tsast.KindConditionalExpression:
			visit(e.AsConditionalExpression().WhenTrue)
			visit(e.AsConditionalExpression().WhenFalse)
		case tsast.KindBinaryExpression:
			visit(e.AsBinaryExpression().Left)
			visit(e.AsBinaryExpression().Right)
		}
	}
	if r := skipParens(b.Right); l.staleRef(r) != nil || r.Kind == tsast.KindBinaryExpression && r.AsBinaryExpression().OperatorToken.Kind == tsast.KindEqualsToken {
		visit(r)
	} // any other expression has converted its value to its own type
	return out
}

// checkTarget checks the array or dictionary of the target t of the element
// access n where it is a stale read that may be absent, once the key is
// evaluated: arr and key are their values. It returns the statement.
func (l *lowerer) checkTarget(t *target, arr, key value, n *tsast.Node) []ast.Stmt {
	if arr.at == nil {
		return nil
	}
	_, plain := writeKind(n)
	tmp := l.scope.Fresh("a")
	recv := value{x: t.array, rep: arr.rep, at: arr.at}
	k := l.typed(value{x: t.index, rep: key.rep, k: key.k}, key.rep, n)
	t.array = ident(tmp)
	return []ast.Stmt{at(l, assignStmt(ident(tmp), token.DEFINE, checkedAt(recv, k, plain)), n)}
}

// staleIn lowers k in d for a stale d that may be absent.
func (l *lowerer) staleIn(k, d value) value {
	r := d.at.rep
	if r.Kind() == typemap.KindNullish {
		return value{x: rtCall("InNullish", k.x, d.x), rep: typemap.Bool}
	}
	absent := "undefined"
	if r.Absent().Kind() == typemap.KindNull {
		absent = "null"
	}
	return value{x: rtCall("InMaybe", k.x, d.x, quote(absent)), rep: typemap.Bool}
}

// staleDelete lowers delete d[k] for a stale d that may be absent and a key
// with effects, which JavaScript evaluates before it throws.
func (l *lowerer) staleDelete(n *tsast.Node) (value, bool) {
	e := skipParens(n.Expression())
	ref := l.staleRef(e.Expression())
	if ref == nil || e.Kind != tsast.KindElementAccessExpression || !l.staleValues(ref).absent() {
		return value{}, false
	}
	arg := e.AsElementAccessExpression().ArgumentExpression
	if l.harmless(arg) {
		return value{}, false
	}
	defer l.enter()()
	o, k := l.scope.Fresh("o"), l.scope.Fresh("k")
	d := l.open(ref)
	key := l.dictKey(arg)
	pos := l.position(ref)
	recv := l.convert(l.need(value{x: ident(o), rep: d.rep, stale: d.stale}, pos), l.valueRepOf(l.c.NonNullableType(l.typeAt(ref)), ref), ref)
	return value{x: iife(ident("bool"),
		at(l, assignStmt(ident(o), token.DEFINE, d.x), n),
		at(l, assignStmt(ident(k), token.DEFINE, key.x), n),
		at(l, &ast.ReturnStmt{Results: []ast.Expr{methodCall(recv.x, "Delete", ident(k))}}, n)), rep: typemap.Bool}, true
}

// staleObject lowers e, the right operand of "p" in e: a stale read of a
// union of data shapes in its declared type, whose other members the test
// is right for too.
func (l *lowerer) staleObject(e *tsast.Node) value {
	n := l.staleRef(e)
	if n == nil {
		return l.expr(e)
	}
	v := l.open(n)
	if pos := l.position(n); pos != nil {
		v = l.need(v, pos)
	}
	if u := v.rep.Union(); v.rep.Kind() == typemap.KindUnion && len(u.Classes()) == 0 {
		v.stale = nil
		return v
	}
	return l.convert(v, l.valueRepOf(l.c.NonNullableType(l.typeAt(n)), n), n)
}

// requireSources decides which stale sources of an object literal must be
// present: where they may be absent, JavaScript copies nothing, which leaves
// a required property of the shape out unless another part writes it.
func (l *lowerer) requireSources(shape *typemap.Shape, parts []objectPart) {
	written := map[string]bool{}
	for _, p := range parts {
		for _, name := range l.partWrites(p) {
			written[name] = true
		}
	}
	for _, f := range shape.Fields() {
		if !f.Optional && !written[f.Name] {
			for _, p := range parts {
				if p.spread != nil && p.spread.expr != nil && l.staleRef(p.spread.expr) != nil {
					p.spread.required = true
				}
			}
			return
		}
	}
}

// staleElem returns what the element e of a pattern may read although the
// checker excludes it, or nil.
func (l *lowerer) staleElem(e *tsast.Node) *staleValue {
	if l.st.stale[e] == 0 {
		return nil
	}
	s := l.staleValues(e)
	if len(l.st.keys[l.st.nodes[e].key].reps) == 1 {
		s.reps = nil // the only type it can have, if it is not absent
		if !s.absent() {
			return nil
		}
	}
	return s
}

// staleSub returns v, the value that the nested pattern e destructures,
// checked where it is a stale read.
func (l *lowerer) staleSub(e patElem, v value) value {
	if v.stale == nil {
		return v
	}
	node := v.stale.node
	if v.stale.absent() {
		v = l.need(v, &position{message: subMessage(e)})
	}
	if v.stale == nil {
		return v
	}
	return l.convert(v, l.valueRepOf(l.c.NonNullableType(l.c.TypeAtLocation(e.sub.node)), node), node)
}

// subMessage returns V8's message for destructuring an absent value with the
// nested pattern of e.
func subMessage(e patElem) func(string) string {
	outer := ""
	if e.key != "" {
		// The object pattern is that of a declaration or assignment.
		src := e.node.Parent.Parent
		for src != nil && src.Kind == tsast.KindParenthesizedExpression {
			src = src.Parent
		}
		switch {
		case src == nil:
		case src.Kind == tsast.KindVariableDeclaration && src.Initializer() != nil:
			outer = sourceText(src.Initializer())
		case src.Kind == tsast.KindBinaryExpression:
			outer = sourceText(src.AsBinaryExpression().Right)
		}
	}
	p := e.sub
	if p.array {
		if outer == "" {
			return notIterable
		}
		return func(a string) string {
			return "Cannot destructure property 'Symbol(Symbol.iterator)' of '" + outer + "' as it is " + a + "."
		}
	}
	if len(p.elems) == 0 && outer != "" {
		return func(a string) string {
			return "Cannot destructure property '" + e.key + "' of '" + outer + "' as it is " + a + "."
		}
	}
	key := ""
	if len(p.elems) > 0 && !p.elems[0].rest {
		key = " (reading '" + p.elems[0].key + "')"
	}
	return func(a string) string { return "Cannot read properties of " + a + key }
}

// doubtful reports whether some value of the program may not have the type
// that the checker gives it: a stale read may give one, and a literal type is
// not checked where the value flows on, into any function.
func (s *staleness) doubtful() bool { return len(s.carried) > 0 }
