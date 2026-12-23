package lower

import (
	"fmt"
	"go/ast"
	"go/token"
	"maps"
	"strings"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Tuples (WSL-A-0003, WSL-T-0045): a tuple [A, B] is a pointer to a Go
// struct with a field per element, V0, V1, … (see typemap's tuple.go). An
// array literal of a tuple type is &S{V0: …, V1: …} (tupleLiteral); t[0],
// read or written, is the field t.V0, lowered as a property of a data shape
// is (fieldRead, propertyTarget); destructuring reads the fields
// (destructureTuple); === compares the pointers. Printing goes through the
// methods of a data shape, whose table says that the object is a tuple, which
// the runtime then prints as an array (see print.go).

// structOf returns the struct of a Struct or Tuple representation.
func structOf(r typemap.Rep) *typemap.Shape {
	if t := r.Tuple(); t != nil {
		return t
	}
	return r.Shape()
}

// isTupleType reports whether t is (the type of a value that is) a tuple,
// possibly with null or undefined.
func isTupleType(c *tsc.Checker, t tsc.Type) bool {
	if members := t.UnionMembers(); members != nil {
		found := false
		for _, m := range members {
			if k := m.Kind(); k == tsc.KindUndefined || k == tsc.KindNull {
				continue
			}
			if !c.IsTupleType(m) {
				return false
			}
			found = true
		}
		return found
	}
	return c.IsTupleType(t)
}

// isTupleAccess reports whether n is an element access on a tuple (t[0]).
func (l *lowerer) isTupleAccess(n *tsast.Node) bool {
	return n.Kind == tsast.KindElementAccessExpression && isTupleType(l.c, l.typeAt(n.Expression()))
}

// tupleField returns the field of the element that the element access n
// (t[0]) refers to, on a tuple of representation recv.
func (l *lowerer) tupleField(n *tsast.Node, recv typemap.Rep) (typemap.Field, bool) {
	i, ok := tsc.TupleIndex(n)
	if s := recv.Tuple(); ok && s != nil && i < len(s.Fields()) {
		return s.Fields()[i], true
	}
	l.internal(n, "an element of a tuple of representation %s", recv.Describe())
	return typemap.Field{}, false
}

// tupleLen returns the length of the tuple v, a constant: rt.TupleLen(v, 2),
// which evaluates v (and uses it, as Go requires of a variable).
func tupleLen(v value) value {
	return value{x: rtCall("TupleLen", v.x, intLit(int64(len(v.rep.Tuple().Fields())))), rep: typemap.Float64}
}

// arrayLiteralRep returns the representation of the value that the array
// literal n builds, an array or a tuple: that of the slot it is the default
// value of, if expectLiteral has set one; else that of its contextual type,
// if it is an array or tuple type that the literal fits (see
// tupleContextFits); else that of its own type.
func (l *lowerer) arrayLiteralRep(n *tsast.Node) typemap.Rep {
	if r, ok := l.expected[n]; ok {
		return r
	}
	if ctx := l.c.ContextualType(n); !ctx.IsZero() {
		if r, err := l.m.Of(ctx); err == nil && l.tupleContextFits(n, r, ctx) {
			if k := present(r).Kind(); k == typemap.KindArray || k == typemap.KindTuple {
				return present(r)
			}
		}
	}
	if _, err := l.m.ValueOf(l.typeAt(n)); err != nil {
		if r, ok := l.returnedRep(n); ok {
			return r
		}
	}
	return l.repOf(l.typeAt(n), n)
}

// returnedRep returns the representation that the array literal n, of the
// type never[], has as (a part of) the result of its function: () => [] in
// the callback of an Array.from that makes a number[][] (see fromCallback).
func (l *lowerer) returnedRep(n *tsast.Node) (typemap.Rep, bool) {
	r := typemap.Rep{}
	switch p := n.Parent; {
	case p.Kind == tsast.KindReturnStatement, p.Kind == tsast.KindArrowFunction && p.Body() == n:
		r = l.fn.result
	case p.Kind == tsast.KindParenthesizedExpression, p.Kind == tsast.KindConditionalExpression && p.AsConditionalExpression().Condition != n:
		return l.returnedRep(p)
	case p.Kind == tsast.KindArrayLiteralExpression:
		if outer, ok := l.returnedRep(p); ok {
			r = outer.Elem()
		}
	}
	return present(r), present(r).Kind() == typemap.KindArray
}

// tupleContextFits reports whether the value of n can be built in the
// representation r of its contextual type ctx: unless that is a tuple type
// that n's own type is not assignable to. The type of a destructuring
// pattern is a contextual type too, and its defaults say what its elements
// may be, not what they are: const [a = 1] = c ? ["x"] : ["y"].
func (l *lowerer) tupleContextFits(n *tsast.Node, r typemap.Rep, ctx tsc.Type) bool {
	return present(r).Kind() != typemap.KindTuple || l.c.IsTypeAssignableTo(l.typeAt(n), ctx)
}

// expectLiteral makes arrayLiteral build def, if it is an array literal, in
// the representation rep of the slot that it is the default value of
// (const [[a, b] = [0, 0]] = xss), if its elements fit, and the array
// literals inside it likewise: its contextual type, that of the pattern, is
// a tuple type even where the slot holds an array, and says nothing about
// elements without defaults of their own. A call of Array.from makes a new
// array too, and is treated the same. The returned function ends that.
func (l *lowerer) expectLiteral(def *tsast.Node, rep typemap.Rep) func() {
	reps := map[*tsast.Node]typemap.Rep{}
	if lit := skipParens(def); lit.Kind != tsast.KindArrayLiteralExpression && !l.isArrayFromCall(lit) || !l.fitsLiteral(lit, rep, reps) {
		return func() {}
	}
	if l.expected == nil {
		l.expected = map[*tsast.Node]typemap.Rep{}
	}
	maps.Copy(l.expected, reps)
	return func() {
		for lit := range reps {
			delete(l.expected, lit)
		}
	}
}

// fitsLiteral reports whether the value of the expression e can be built in,
// or converted to, the representation rep, and adds to reps the
// representation of each array literal and Array.from that is built for it.
func (l *lowerer) fitsLiteral(e *tsast.Node, rep typemap.Rep, reps map[*tsast.Node]typemap.Rep) bool {
	lit := skipParens(e)
	if l.isArrayFromCall(lit) && present(rep).Kind() == typemap.KindArray {
		elem := present(rep).Elem()
		fits := false
		if args := lit.Arguments(); len(args) == 2 {
			// The callback's result, if it is an expression, is built for
			// the element (see expectResult).
			if f := skipParens(args[1]); f.Kind == tsast.KindArrowFunction && f.Body().Kind != tsast.KindBlock {
				fits = l.fitsLiteral(f.Body(), elem, map[*tsast.Node]typemap.Rep{})
			}
		}
		if own, err := l.m.ValueOf(l.typeAt(lit)); !fits && err == nil {
			_, fits = typemap.Convert(own.Elem(), elem)
		}
		if fits {
			reps[lit] = present(rep).Present()
		}
		return fits
	}
	if lit.Kind != tsast.KindArrayLiteralExpression || hasSpread(lit) {
		r, err := l.m.ValueOf(l.typeAt(e))
		if err != nil {
			return false
		}
		_, ok := typemap.Convert(r, rep)
		return ok
	}
	rep = present(rep)
	elems := lit.Elements()
	s := rep.Tuple()
	if s != nil && len(s.Fields()) != len(elems) || s == nil && rep.Kind() != typemap.KindArray {
		return false
	}
	for i, x := range elems {
		want := rep.Elem()
		if s != nil {
			want = s.Fields()[i].Rep
		}
		if !l.fitsLiteral(x, want, reps) {
			return false
		}
	}
	reps[lit] = rep
	return true
}

// tupleLiteral lowers the array literal n, of the tuple representation rep,
// to &S{V0: …, V1: …}, its elements evaluated in the order written (see
// operands).
func (l *lowerer) tupleLiteral(n *tsast.Node, rep typemap.Rep) value {
	fields := rep.Tuple().Fields()
	elems := n.Elements()
	if len(elems) != len(fields) || hasSpread(n) {
		l.internal(n, "a tuple literal of %d elements for %s", len(elems), rep)
		return bad(rep)
	}
	vals := l.operands(elems, func(i int, e *tsast.Node) value {
		return l.slot(e, fields[i].Rep)
	})
	args := make([]ast.Expr, len(vals))
	for i, v := range vals {
		args[i] = l.typed(v, fields[i].Rep, elems[i])
	}
	return value{x: newTuple(rep, args), rep: rep}
}

// newTuple returns &S{V0: elems[0], V1: elems[1], …}, a new tuple of the
// representation rep.
func newTuple(rep typemap.Rep, elems []ast.Expr) ast.Expr {
	s := rep.Tuple()
	lit := &ast.CompositeLit{Type: s.TypeName()}
	for i, f := range s.Fields() {
		lit.Elts = append(lit.Elts, &ast.KeyValueExpr{Key: ident(f.GoName), Value: elems[i]})
	}
	return &ast.UnaryExpr{Op: token.AND, X: lit}
}

// destructureTuple destructures the tuple src with the array pattern p,
// reading each field where the pattern reaches it. A tuple's length never
// changes, so no iterator is needed (see destructureArray).
func (l *lowerer) destructureTuple(p *pattern, src value) []ast.Stmt {
	fields := src.rep.Tuple().Fields()
	reads := make([]value, len(fields))
	for i, f := range fields {
		reads[i] = value{x: &ast.SelectorExpr{X: operand(src.x, precPrimary), Sel: ident(f.GoName)}, rep: f.Rep, pure: true}
	}
	for i, e := range p.elems {
		if i < len(reads) && !e.hole && !e.rest {
			reads[i].stale = l.staleElem(e.node)
		}
	}
	return l.destructureFields(p, reads)
}

// destructureFields binds the elements of the array pattern p to the values
// elems, the elements of a tuple, each evaluated when its element is bound:
// a rest element is a new tuple (or, where its target is one, an array) of
// the remaining ones. The values need not be in a tuple: a loop over pairs
// can destructure them without building any.
func (l *lowerer) destructureFields(p *pattern, elems []value) []ast.Stmt {
	var out []ast.Stmt
	for i, e := range p.elems {
		switch {
		case e.hole:
		case e.rest:
			rest, ok := l.restOf(e, elems[min(i, len(elems)):])
			if ok {
				out = append(out, l.bind(e, func() value { return rest })...)
			}
		case i >= len(elems):
			l.internal(e.node, "element %d of a tuple of %d", i, len(elems))
		default:
			out = append(out, l.bind(e, func() value { return elems[i] })...)
		}
	}
	return out
}

// restOf returns the value of the rest element e of an array pattern: the
// values elems in a new tuple or array, as e's variable or target has it.
func (l *lowerer) restOf(e patElem, elems []value) (value, bool) {
	r := present(l.patternRep(e))
	args := make([]ast.Expr, len(elems))
	switch s := r.Tuple(); {
	case s != nil && len(s.Fields()) == len(elems):
		for i, f := range s.Fields() {
			args[i] = l.typed(l.convert(elems[i], f.Rep, e.node), f.Rep, e.node)
		}
		return value{x: newTuple(r, args), rep: r}, true
	case r.Kind() == typemap.KindArray:
		for i, v := range elems {
			args[i] = l.typed(l.convert(v, r.Elem(), e.node), r.Elem(), e.node)
		}
		return value{x: newArray(l.goType(r.Elem(), e.node), args, false), rep: r}, true
	}
	l.internal(e.node, "a rest element of representation %s for %d elements", r.Describe(), len(elems))
	return value{}, false
}

// stringifiedElem returns the representation of the elements that the call
// n of the callee converts to strings, if it is a call of join, or of sort
// without a comparator, on an array: a tuple among them converts as an array
// does, through the methods that print it (see print.go).
func (l *lowerer) stringifiedElem(n, callee *tsast.Node) (typemap.Rep, bool) {
	if callee.Kind != tsast.KindPropertyAccessExpression {
		return typemap.Rep{}, false
	}
	name := callee.Name().Text()
	if name != "join" && !(name == "sort" && len(n.Arguments()) == 0) {
		return typemap.Rep{}, false
	}
	t := l.c.NonNullableType(l.typeAt(callee.Expression()))
	if !l.c.IsArrayType(t) {
		return typemap.Rep{}, false
	}
	r, err := l.m.ValueOf(t)
	return r.Elem(), err == nil
}

// involvesTuple reports whether r is or contains a Tuple.
func involvesTuple(r typemap.Rep) bool {
	switch r.Kind() {
	case typemap.KindTuple:
		return true
	case typemap.KindArray, typemap.KindOpt, typemap.KindNullish:
		return involvesTuple(r.Elem())
	case typemap.KindFunc:
		for _, p := range r.Params() {
			if involvesTuple(p) {
				return true
			}
		}
		return involvesTuple(r.Result())
	}
	return false
}

// tupleRule5 reports the value node, of type src and representation from
// (name being its source text, if it is short), flowing into a slot of type
// dst and representation to, one of which is or contains a tuple, where the
// two differ (see rule5).
func (l *lowerer) tupleRule5(node *tsast.Node, src, dst, name string, from, to typemap.Rep) {
	if name == "" {
		name = "t"
	}
	// The kinds where the two types part, inside the arrays both are.
	f, t := from, to
	depth := 0
	for {
		f, t = unwrapped(f), unwrapped(t)
		if f.Kind() != typemap.KindArray || t.Kind() != typemap.KindArray {
			break
		}
		f, t = f.Elem(), t.Elem()
		depth++
	}
	switch {
	case node.Kind == tsast.KindBindingElement:
		// The checker gives the element the type of its variable, a union
		// of the value's type and the default's.
		l.unsupported(node, "Destructuring this element is not supported: the value it takes, or its default, has another representation than its variable, of type '%s': weasel-ts represents a tuple by a Go struct of its own, which cannot also be an array or another tuple (WSL-A-0003 rule 5). Give the element a default of the value's own type, such as a variable declared with that type, or test for undefined after destructuring.", src)
	case f.Kind() == typemap.KindTuple && t.Kind() == typemap.KindArray:
		l.unsupported(node, "A value of type '%s' where type '%s' is expected is not supported: weasel-ts represents a tuple by a Go struct of its own, which cannot also be an array, and it does not copy the tuple silently, as the two would no longer be the same value (WSL-A-0003). Build an array of its elements instead, as in '%s', or give the value an array type from the start.", src, dst, elementsOf(name, f.Tuple(), depth))
	case f.Kind() == typemap.KindTuple && t.Kind() == typemap.KindTuple:
		why := "the types of their elements have different representations"
		if a, b, i, ok := tupleLiteralDifference(f.Tuple(), t.Tuple()); ok {
			why = fmt.Sprintf("element %d has the type '%s' in one and '%s' in the other, and a tuple seen through the wider type could be given a value that the narrower one leaves out", i, a, b)
		} else if i, ok := aliasDifference(f.Tuple(), t.Tuple()); ok {
			why = fmt.Sprintf("element %s holds an array or a function whose type differs in the two, in the elements or in 'readonly', so that one put in the tuple through one type could be one that the other rules out", i)
		} else if f.Tuple().Recursive() || t.Tuple().Recursive() {
			why = "a tuple type that refers to itself has a struct of its own"
		}
		l.unsupported(node, "A value of type '%s' where type '%s' is expected is not supported: weasel-ts represents each tuple structure by a Go struct of its own, and these two differ: %s (WSL-A-0003 rule 5). Give the value the expected type from the start, or build a new tuple, as in '%s'.", src, dst, why, elementsOf(name, f.Tuple(), depth))
	default:
		l.unsupported(node, "A value of type '%s' where type '%s' is expected is not supported: weasel-ts represents a tuple by a Go struct of its own, and does not convert one to another type, also inside an array, an object or a function (WSL-A-0003 rule 5). Give the value the type it is used with from the start.", src, dst)
	}
}

// unwrapped returns the value of an rt.Opt or rt.Nullish representation, or
// r itself.
func unwrapped(r typemap.Rep) typemap.Rep {
	for r.Kind() == typemap.KindOpt || r.Kind() == typemap.KindNullish {
		r = r.Elem()
	}
	return r
}

// elementsOf returns an array literal of the elements of the tuple name, of
// the struct s, for a suggestion: '[t[0], t[1]]', or if it is in depth
// arrays, a map of them.
func elementsOf(name string, s *typemap.Shape, depth int) string {
	of := name
	if depth > 0 {
		of = "e"
	}
	var parts []string
	for i := range s.Fields() {
		if i == 3 {
			parts = append(parts, "…")
			break
		}
		parts = append(parts, fmt.Sprintf("%s[%d]", of, i))
	}
	lit := "[" + strings.Join(parts, ", ") + "]"
	for range depth {
		if lit[0] == '[' {
			lit = fmt.Sprintf("%s.map((e) => %s)", name, lit)
		}
	}
	return lit
}

// tupleLiteralDifference returns the first element whose types in the
// tuples a and b have one representation but differ in their literal types
// or in the members of a mixed union, with the two types and its index.
func tupleLiteralDifference(a, b *typemap.Shape) (string, string, int, bool) {
	fa, fb := a.Fields(), b.Fields()
	if len(fa) != len(fb) {
		return "", "", 0, false
	}
	at := -1
	for i := range fa {
		if !fa[i].Rep.Like(fb[i].Rep) {
			return "", "", 0, false
		}
		if at < 0 && (fa[i].Literal != fb[i].Literal || isMixed(fa[i].Rep) && fa[i].Rep.Members() != fb[i].Rep.Members()) {
			at = i
		}
	}
	if at < 0 {
		return "", "", 0, false
	}
	return elementType(fa[at]), elementType(fb[at]), at, true
}

// elementType returns the type of the tuple element f for a message.
func elementType(f typemap.Field) string {
	switch {
	case f.Literal != "":
		return f.Literal
	case isMixed(f.Rep):
		return mixedType(f)
	}
	switch unwrapped(f.Rep).Kind() {
	case typemap.KindFloat64:
		return "number"
	case typemap.KindBool:
		return "boolean"
	}
	return unwrapped(f.Rep).String()
}
