package lower

import (
	"go/ast"
	"go/token"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Destructuring (WSL-T-0033): object and array patterns in variable
// declarations, parameters, for…of loops and assignments.
//
// A pattern lowers to temporaries and reads, one Go statement per element,
// in the pattern's order, which is JavaScript's:
//
//	const { a, b: x, c = f(), ...rest } = g();
//
//	o := g()
//	a := o.a
//	x := o.b
//	c, ok := o.c.Get()           (c?: number: an rt.Opt)
//	if !ok { c = f() }
//	rest := &Obj_d_e{d: o.d, e: o.e}   (see spread.go)
//
// The source is evaluated once: into a temporary, unless it is a variable
// that nothing in the pattern (a default, an assignment target) may assign.
// A default is evaluated only where the value is undefined (not null), after
// the elements before it. In a destructuring assignment, each target that is
// a property or element access has its object (and index) evaluated before
// its value is read, as JavaScript does:
//
//	({ a: o.x, b: arr[i] = d() } = src)
//
// evaluates src, then o, reads src.a and stores it, then arr and i, reads
// src.b, calls d() if it is undefined, and stores.
//
// An array pattern reads the elements with Array.Get, which gives undefined
// past the end, and a rest element (...rest) copies the remaining elements
// into a new array (Array.Rest). Where a default or a target assigns
// anything or calls a function (see writes and changesArray), so that it may
// change the array, the pattern reads through an rt.ArrayIter instead, which
// follows JavaScript's iterator protocol: it reads the length at each step,
// and once it has reached the end it stays there. An
// array literal destructured directly ([x, y] = [y, x]) evaluates its
// elements into temporaries first, as JavaScript builds the array first, and
// then assigns them. A tuple is destructured by reading its fields, each
// where the pattern reaches it, without allocating (see destructureTuple).

// pattern is a destructuring pattern: an object or array binding pattern
// (of a declaration, a parameter or a for…of variable), or an object or array
// literal that is the target of a destructuring assignment.
type pattern struct {
	node  *tsast.Node
	array bool
	elems []patElem
}

// patElem is an element of a pattern. Exactly one of decl, target and sub is
// set, unless it is a hole.
type patElem struct {
	node *tsast.Node
	// key is the property name an element of an object pattern reads.
	key string
	// hole is a hole in an array pattern ([, b]).
	hole bool
	// rest is a rest element (...rest).
	rest bool
	// def is the default value, or nil.
	def *tsast.Node
	// decl is a binding element with an identifier name, which declares a
	// variable.
	decl *tsast.Node
	// target is the target of a destructuring assignment: an identifier, a
	// property access or an element access.
	target *tsast.Node
	// sub is a nested pattern.
	sub *pattern
}

// bindingPattern returns the pattern of an object or array binding pattern.
func bindingPattern(n *tsast.Node) *pattern {
	p := &pattern{node: n, array: n.Kind == tsast.KindArrayBindingPattern}
	for _, e := range n.AsBindingPattern().Elements.Nodes {
		if e.Kind == tsast.KindOmittedExpression || e.Name() == nil {
			// A hole: tsc parses one as a binding element without a name.
			p.elems = append(p.elems, patElem{node: e, hole: true})
			continue
		}
		be := e.AsBindingElement()
		el := patElem{node: e, rest: be.DotDotDotToken != nil, def: be.Initializer}
		name := e.Name()
		if !p.array {
			key := name
			if be.PropertyName != nil {
				key = be.PropertyName
			}
			el.key = key.Text()
		}
		if tsast.IsBindingPattern(name) {
			el.sub = bindingPattern(name)
		} else {
			el.decl = e
		}
		p.elems = append(p.elems, el)
	}
	return p
}

// assignmentPattern returns the pattern of an object or array literal that
// is the target of a destructuring assignment.
func assignmentPattern(n *tsast.Node) *pattern {
	n = skipParens(n)
	p := &pattern{node: n, array: n.Kind == tsast.KindArrayLiteralExpression}
	var nodes []*tsast.Node
	if p.array {
		nodes = n.Elements()
	} else {
		nodes = n.AsObjectLiteralExpression().Properties.Nodes
	}
	for _, e := range nodes {
		el := patElem{node: e}
		var target *tsast.Node
		switch e.Kind {
		case tsast.KindOmittedExpression:
			el.hole = true
			p.elems = append(p.elems, el)
			continue
		case tsast.KindShorthandPropertyAssignment:
			el.key = e.Name().Text()
			el.def = e.AsShorthandPropertyAssignment().ObjectAssignmentInitializer
			el.target = e.Name()
			p.elems = append(p.elems, el)
			continue
		case tsast.KindPropertyAssignment:
			el.key = e.Name().Text()
			target = e.Initializer()
		case tsast.KindSpreadAssignment, tsast.KindSpreadElement:
			el.rest = true
			target = e.Expression()
		default:
			target = e
		}
		if t := skipParens(target); t.Kind == tsast.KindBinaryExpression && t.AsBinaryExpression().OperatorToken.Kind == tsast.KindEqualsToken {
			el.def = t.AsBinaryExpression().Right
			target = t.AsBinaryExpression().Left
		}
		if t := skipParens(target); t.Kind == tsast.KindObjectLiteralExpression || t.Kind == tsast.KindArrayLiteralExpression {
			el.sub = assignmentPattern(t)
		} else {
			el.target = t
		}
		p.elems = append(p.elems, el)
	}
	return p
}

// boundNames returns the declarations of the variables that the variable
// declaration or parameter d declares: d itself if its name is an
// identifier, else the binding elements of its pattern that declare a name,
// in source order.
func boundNames(d *tsast.Node) []*tsast.Node {
	name := d.Name()
	if name == nil || !tsast.IsBindingPattern(name) {
		return []*tsast.Node{d}
	}
	var out []*tsast.Node
	for _, e := range name.AsBindingPattern().Elements.Nodes {
		if e.Kind == tsast.KindBindingElement && e.Name() != nil {
			out = append(out, boundNames(e)...) // not those of a function in a default
		}
	}
	return out
}

// writes returns the variables that evaluating the pattern's defaults and
// assignment targets may assign (see analysis.mayWrite), the targets
// themselves included.
func (l *lowerer) writes(p *pattern) map[tsc.Symbol]bool {
	out := map[tsc.Symbol]bool{}
	for _, e := range p.elems {
		if e.def != nil {
			out = union(out, l.a.mayWrite(e.def))
		}
		if e.target != nil {
			out = union(out, l.a.mayWrite(e.target))
			if tsast.IsIdentifier(e.target) {
				if s := refSymbol(l.c, e.target); !s.IsZero() {
					out = union(out, map[tsc.Symbol]bool{s: true})
				}
			}
		}
		if e.sub != nil {
			out = union(out, l.writes(e.sub))
		}
	}
	return out
}

// changesArray reports whether evaluating the pattern's defaults and
// assignment targets may change the length of an array in a way that writes
// does not report: whether it calls a function other than console.log and
// console.error, or assigns an element of an array. A library function that
// runs no program code (xs.push(1)) and the store of an element (xs[i] = 1,
// xs[i]++, or xs[i] as a target) write no variable or property, but either
// may make the array that the pattern reads longer, maybe under another name.
func (l *lowerer) changesArray(p *pattern) bool {
	found := false
	visit := func(n *tsast.Node) bool {
		switch n.Kind {
		case tsast.KindArrowFunction:
			return false
		case tsast.KindCallExpression:
			found = found || !l.a.isConsoleCallee(skipParens(n.Expression()))
		case tsast.KindElementAccessExpression:
			// A tuple's length is fixed, and a dictionary is no array.
			write, _ := writeKind(n)
			found = found || write && !l.isTupleAccess(n) && !isDictAccess(l.c, n)
		}
		return !found && !isLiteralMethod(n)
	}
	for _, e := range p.elems {
		if e.def != nil {
			walkExpr(e.def, visit)
		}
		if e.target != nil {
			walkExpr(e.target, visit)
		}
		found = found || e.sub != nil && l.changesArray(e.sub)
	}
	return found
}

// source evaluates the source of a pattern into a value that can be used
// more than once: src itself if it is a variable that the pattern does not
// assign (and needs no check of its initialization), else a temporary, which
// the returned statement declares.
func (l *lowerer) source(p *pattern, src value, node *tsast.Node) ([]ast.Stmt, value) {
	if !p.reads() {
		// An empty pattern (const {} = o, [,] = xs): the source is only
		// evaluated.
		return l.discard(src, node), src
	}
	if src.pure && isIdent(src.x) {
		e := skipParens(node)
		if tsast.IsIdentifier(e) && !l.writes(p)[l.c.SymbolAtLocation(e)] {
			return nil, src
		}
	}
	if src.pure && isSelectorChain(src.x) && !tsast.IsIdentifier(skipParens(node)) && len(l.writes(p)) == 0 {
		// A property read that nothing in the pattern can change.
		return nil, src
	}
	tmp := l.scope.Fresh("src")
	if p.array {
		tmp = l.scope.Fresh("arr")
	}
	return []ast.Stmt{at(l, assignStmt(ident(tmp), token.DEFINE, l.typed(src, src.rep, node)), node)}, value{x: ident(tmp), rep: src.rep, pure: true}
}

// reads reports whether destructuring with p reads its source: whether p
// has an element other than a hole.
func (p *pattern) reads() bool {
	for _, e := range p.elems {
		if !e.hole {
			return true
		}
	}
	return false
}

// destructureExpr evaluates the expression init and destructures its value
// with p.
func (l *lowerer) destructureExpr(p *pattern, init *tsast.Node) ([]ast.Stmt, value) {
	if !p.array {
		pre, src := l.source(p, l.expr(init), init)
		return append(pre, l.destructure(p, src)...), src
	}
	if lit := skipParens(init); lit.Kind == tsast.KindArrayLiteralExpression && !hasSpread(lit) {
		return l.destructureLiteral(p, lit), value{}
	}
	pre, src := l.source(p, l.expr(init), init)
	return append(pre, l.destructure(p, src)...), src
}

// hasSpread reports whether the array literal n has a spread element.
func hasSpread(n *tsast.Node) bool {
	for _, e := range n.Elements() {
		if e.Kind == tsast.KindSpreadElement {
			return true
		}
	}
	return false
}

// destructure returns the statements that destructure src, a value that may
// be evaluated more than once, with p.
func (l *lowerer) destructure(p *pattern, src value) []ast.Stmt {
	if p.array && src.rep.Kind() == typemap.KindTuple {
		return l.destructureTuple(p, src)
	}
	if p.array {
		return l.destructureArray(p, src)
	}
	r := src.rep
	if r.Kind() != typemap.KindStruct {
		l.internal(p.node, "destructuring a value of representation %s with an object pattern", r.Describe())
		return nil
	}
	shape := r.Shape()
	var out []ast.Stmt
	var taken []string
	for _, e := range p.elems {
		if e.rest {
			out = append(out, l.bindRest(e, src, taken)...)
			continue
		}
		taken = append(taken, e.key)
		f, ok := shape.Field(e.key)
		if !ok {
			l.internal(e.node, "%s has no field for the property '%s'", r, e.key)
			continue
		}
		read := value{x: &ast.SelectorExpr{X: operand(src.x, precPrimary), Sel: ident(f.GoName)}, rep: f.Rep, pure: true, stale: l.staleElem(e.node)}
		out = append(out, l.bind(e, func() value { return read })...)
	}
	return out
}

// destructureArray destructures src, an array, with the array pattern p.
func (l *lowerer) destructureArray(p *pattern, src value) []ast.Stmt {
	if src.rep.Kind() != typemap.KindArray {
		l.internal(p.node, "destructuring a value of representation %s with an array pattern", src.rep.Describe())
		return nil
	}
	elem := src.rep.Elem()
	var out []ast.Stmt
	// it is the iterator, if the pattern needs one (see the top of this
	// file).
	it := ""
	if len(l.writes(p)) > 0 || l.changesArray(p) {
		it = l.scope.Fresh("it")
		out = append(out, at(l, assignStmt(ident(it), token.DEFINE, methodCall(src.x, "Iter")), p.node))
	}
	for i, e := range p.elems {
		switch {
		case e.hole:
			if it != "" {
				out = append(out, at(l, &ast.ExprStmt{X: methodCall(ident(it), "Next")}, e.node))
			}
			continue
		case e.rest:
			var x ast.Expr
			if it != "" {
				x = methodCall(ident(it), "Rest")
			} else {
				x = methodCall(src.x, "Rest", intLit(int64(i)))
			}
			rest := value{x: x, rep: typemap.ArrayOf(elem), fresh: 1}
			out = append(out, l.bind(e, func() value { return rest })...)
			continue
		}
		var raw ast.Expr
		if it != "" {
			raw = methodCall(ident(it), "Next")
		} else {
			raw = methodCall(src.x, "Get", intLit(int64(i)))
		}
		full, x := fullRead(raw, elem)
		read := value{x: x, rep: full, pure: it == "", stale: l.staleElem(e.node)}
		out = append(out, l.bind(e, func() value { return read })...)
	}
	return out
}

// destructureLiteral destructures the array literal lit with the array
// pattern p: it evaluates the elements in order, each into a temporary
// unless it is a constant, and then binds them (see the top of this file).
func (l *lowerer) destructureLiteral(p *pattern, lit *tsast.Node) []ast.Stmt {
	elems := lit.Elements()
	var out []ast.Stmt
	vals := make([]value, len(elems))
	for i, e := range elems {
		v := l.open(e)
		if v.x != nil && v.k == nil && !(v.pure && isLiteralExpr(v.x)) {
			tmp := l.scope.Fresh("v")
			out = append(out, at(l, assignStmt(ident(tmp), token.DEFINE, l.typed(v, v.rep, e)), e))
			v = value{x: ident(tmp), rep: v.rep, pure: true, stale: v.stale}
		}
		vals[i] = v
	}
	for i, e := range p.elems {
		switch {
		case e.hole:
			continue
		case e.rest:
			r := l.patternRep(e)
			if r.Kind() != typemap.KindArray {
				// const [a, ...rest] = [1, 2]: rest is a tuple.
				if rest, ok := l.restOf(e, vals[min(i, len(vals)):]); ok {
					out = append(out, l.bind(e, func() value { return rest })...)
				}
				continue
			}
			var args []ast.Expr
			for j := i; j < len(vals); j++ {
				args = append(args, l.typed(l.convert(vals[j], r.Elem(), elems[j]), r.Elem(), elems[j]))
			}
			rest := value{x: newArray(l.goType(r.Elem(), e.node), args, false), rep: r}
			out = append(out, l.bind(e, func() value { return rest })...)
			continue
		}
		v := value{rep: typemap.Undefined, pure: true}
		if i < len(vals) {
			v = vals[i]
		}
		out = append(out, l.bind(e, func() value { return v })...)
	}
	return out
}

// isLiteralExpr reports whether x is a Go literal.
func isLiteralExpr(x ast.Expr) bool {
	_, ok := x.(*ast.BasicLit)
	return ok
}

// patternRep returns the representation of the value that the element e
// stores: the declared type of its variable, or the type of its assignment
// target.
func (l *lowerer) patternRep(e patElem) typemap.Rep {
	switch {
	case e.decl != nil:
		return l.declaredRep(l.a.symbolOf(e.decl), e.decl)
	case e.target != nil && tsast.IsIdentifier(e.target):
		return l.declaredRep(refSymbol(l.c, e.target), e.target)
	case e.target != nil:
		return l.repOf(l.typeAt(e.target), e.target)
	}
	l.internal(e.node, "a pattern element without a target")
	return typemap.Float64
}

// bindRest binds the rest element e of an object pattern to a new object of
// the properties of src that the pattern does not take (see spread.go).
func (l *lowerer) bindRest(e patElem, src value, taken []string) []ast.Stmt {
	r := l.patternRep(e)
	if r.Kind() != typemap.KindStruct {
		l.internal(e.node, "an object rest element of representation %s", r.Describe())
		return nil
	}
	part := spreadPart{src: src, exclude: taken, node: e.node}
	obj := l.newObject(e.node, r, []objectPart{{spread: &part}})
	return l.bind(e, func() value { return obj })
}

// bind binds the element e to the value that read returns, called once:
// it evaluates an assignment target's object and index first, then reads
// the value, applies the default where the value is undefined, and stores
// it in the variable it declares, its target, or destructures it with its
// nested pattern.
func (l *lowerer) bind(e patElem, read func() value) []ast.Stmt {
	switch {
	case e.decl != nil:
		return l.bindDecl(e, read())
	case e.sub != nil:
		raw := read()
		var out []ast.Stmt
		v := raw
		if e.def != nil && canBeUndefined(raw.rep) {
			r := presentRep(raw.rep)
			tmp := l.scope.Fresh("v")
			out = append(out, at(l, varDecl(tmp, l.goType(r, e.node), nil), e.node))
			out = append(out, l.storeDefault(sink{kind: sinkStore, rep: r, name: tmp}, raw, e.def, e.node)...)
			v = value{x: ident(tmp), rep: r, pure: true, stale: raw.stale.defined()}
		}
		v = l.staleSub(e, v)
		pre, src := l.subSource(e.sub, v, e.node)
		out = append(out, pre...)
		return append(out, l.destructure(e.sub, src)...)
	case e.target != nil:
		return l.bindTarget(e, read)
	}
	l.internal(e.node, "a pattern element without a target")
	return nil
}

// subSource is source for the value v of a nested pattern, which the
// pattern reads more than once.
func (l *lowerer) subSource(p *pattern, v value, node *tsast.Node) ([]ast.Stmt, value) {
	if !p.reads() {
		return l.discard(v, node), v
	}
	if v.pure && (isIdent(v.x) || isSelectorChain(v.x) && len(l.writes(p)) == 0) {
		return nil, v
	}
	tmp := l.scope.Fresh("v")
	return []ast.Stmt{at(l, assignStmt(ident(tmp), token.DEFINE, l.typed(v, v.rep, node)), node)}, value{x: ident(tmp), rep: v.rep, pure: true}
}

// presentRep returns the representation of a value of representation r
// once it is known not to be undefined: an rt.Opt's value, or r itself.
func presentRep(r typemap.Rep) typemap.Rep {
	if r.Kind() == typemap.KindOpt && r.Absent().Kind() == typemap.KindUndefined {
		return r.Elem()
	}
	return r
}

// bindDecl stores raw, or the element's default where raw is undefined, in
// the variable that the binding element e.decl declares: a new Go variable
// (name := v), or one declared ahead (name = v). It also sets the
// variable's initialization flag, if it has one (see tdz.go).
func (l *lowerer) bindDecl(e patElem, raw value) []ast.Stmt {
	d := e.decl
	sym := l.a.symbolOf(d)
	if _, ok := l.names[sym]; !ok {
		l.declare(d, false)
	}
	name := l.nameOf(sym, d)
	rep := l.declaredRep(sym, d)
	ahead := l.a.ahead[sym] || l.a.crossClause[sym]
	var out []ast.Stmt
	switch {
	case e.def != nil && canBeUndefined(raw.rep):
		if !ahead {
			if lit, ok := l.literalDefault(raw, rep, e.def); ok {
				out = append(out, at(l, assignStmt(ident(name), token.DEFINE, lit), d))
				break
			}
			out = append(out, at(l, varDecl(name, l.goType(rep, d), nil), d))
		}
		out = append(out, l.storeDefault(sink{kind: sinkStore, rep: rep, name: name}, raw, e.def, d)...)
	case ahead:
		v := l.convert(raw, rep, d)
		out = append(out, at(l, assignStmt(ident(name), token.ASSIGN, l.typed(v, rep, d)), d))
	default:
		v := l.convert(raw, rep, d)
		if isNil(v.x) || v.x == nil {
			out = append(out, at(l, varDecl(name, l.goType(rep, d), nil), d))
		} else {
			out = append(out, at(l, assignStmt(ident(name), token.DEFINE, l.typed(v, rep, d)), d))
		}
	}
	if flag, ok := l.tdz[sym]; ok {
		out = append(out, at(l, assignStmt(ident(flag), token.ASSIGN, ident("true")), d))
	}
	if l.a.reads[sym] == 0 && !l.a.crossClause[sym] {
		out = append(out, at(l, blank(ident(name)), d))
	}
	return out
}

// canBeUndefined reports whether a value of representation r may be
// undefined, so that a default applies.
func canBeUndefined(r typemap.Rep) bool {
	switch {
	case r.Kind() == typemap.KindUndefined, r.Kind() == typemap.KindNullOrUndefined, r.Kind() == typemap.KindNullish,
		r.Kind() == typemap.KindMixed: // tested at run time, nil being undefined
		return true
	case r.Kind() == typemap.KindOpt, r.IsReference():
		return r.Absent().Kind() == typemap.KindUndefined
	}
	return false
}

// literalDefault returns raw.ValueOr(d) where raw is an rt.Opt for
// undefined of a value of representation want and the default d is a
// literal, which may be evaluated whether it is needed or not.
func (l *lowerer) literalDefault(raw value, want typemap.Rep, def *tsast.Node) (ast.Expr, bool) {
	if raw.x == nil || raw.stale.defined() != nil || raw.rep.Kind() != typemap.KindOpt || raw.rep.Absent().Kind() != typemap.KindUndefined || !raw.rep.Elem().Equal(want) || !isLiteral(def) {
		return nil, false
	}
	v := l.slot(def, want)
	return methodCall(raw.x, "ValueOr", v.x), true
}

// storeDefault returns the statements that deliver to s (a variable of
// representation s.rep) the value raw or, where raw is undefined, the
// default def, which is evaluated only then:
//
//	if v, ok := raw.Get(); ok { x = v } else { x = def }     (an rt.Opt)
//	if v := raw; v != nil { x = v } else { x = def }         (a reference, a mixed union)
//	if v := raw; !v.IsUndefined() { x = … } else { x = def } (an rt.Nullish)
func (l *lowerer) storeDefault(s sink, raw value, def *tsast.Node, node *tsast.Node) []ast.Stmt {
	defer l.expectLiteral(def, s.rep)()
	if raw.x == nil {
		// The value undefined (or null, which keeps no default).
		if raw.rep.Kind() == typemap.KindNull {
			return l.deliverValue(raw, s, node)
		}
		return l.deliver(def, s)
	}
	if !canBeUndefined(raw.rep) {
		return l.deliverValue(raw, s, node)
	}
	if lit, ok := l.literalDefault(raw, s.rep, def); ok {
		return []ast.Stmt{at(l, assignStmt(ident(s.name), token.ASSIGN, lit), node)}
	}
	defer l.enter()()
	stale := raw.stale.defined()
	v := l.scope.Fresh("v")
	stmt := &ast.IfStmt{}
	var present value
	switch {
	case raw.rep.Kind() == typemap.KindOpt:
		ok := l.scope.Fresh("ok")
		stmt.Init = &ast.AssignStmt{Lhs: []ast.Expr{ident(v), ident(ok)}, Tok: token.DEFINE, Rhs: []ast.Expr{methodCall(raw.x, "Get")}}
		stmt.Cond = ident(ok)
		present = value{x: ident(v), rep: raw.rep.Elem(), pure: true}
	case raw.rep.Kind() == typemap.KindNullish:
		stmt.Init = assignStmt(ident(v), token.DEFINE, raw.x)
		stmt.Cond = unary(token.NOT, methodCall(ident(v), "IsUndefined"))
		present = value{x: ident(v), rep: raw.rep, pure: true}
	default: // a reference, or a mixed union (whose undefined is nil too)
		stmt.Init = assignStmt(ident(v), token.DEFINE, raw.x)
		stmt.Cond = binary(ident(v), token.NEQ, ident("nil"))
		present = value{x: ident(v), rep: raw.rep, pure: true}
	}
	present.stale = stale
	if stale == nil && present.rep.Kind() == typemap.KindNullish && s.rep.Kind() != typemap.KindNullish {
		// Not undefined: null or the value, which s.rep holds.
		conv, ok := typemap.Convert(present.rep, s.rep)
		if !ok {
			l.internal(node, "no conversion from %s to %s", present.rep.Describe(), s.rep.Describe())
		} else {
			present = value{x: conv.Apply(present.x, s.rep), rep: s.rep, pure: true}
		}
	}
	stmt.Body = &ast.BlockStmt{List: l.deliverValue(present, s, node)}
	if els := l.deliver(def, s); len(els) > 0 {
		stmt.Else = &ast.BlockStmt{List: els}
	}
	return []ast.Stmt{at(l, stmt, node)}
}

// bindTarget binds the element e, whose target is an assignment target,
// to the value read returns: the target's object and index first, then the
// value and its default, then the store (see the top of this file).
func (l *lowerer) bindTarget(e patElem, read func() value) []ast.Stmt {
	n := e.target
	var (
		t   *target
		pre []ast.Stmt
		ok  bool
	)
	switch n.Kind {
	case tsast.KindIdentifier:
		t, ok = l.variableTarget(n)
	case tsast.KindPropertyAccessExpression:
		t, pre, ok = l.propertyTarget(n, e.def)
	case tsast.KindElementAccessExpression:
		t, pre, ok = l.elementTarget(n, e.def)
	default:
		l.internal(n, "the assignment target %s", describeKind(n))
	}
	if !ok {
		return nil
	}
	raw := read()
	out := pre
	var v value
	switch {
	case e.def != nil && canBeUndefined(raw.rep):
		if !t.sym.IsZero() && t.tdz == "" {
			// Deliver to the variable directly.
			return append(out, l.storeDefault(sink{kind: sinkStore, rep: t.rep, name: t.name}, raw, e.def, n)...)
		}
		tmp := l.scope.Fresh("v")
		out = append(out, at(l, varDecl(tmp, l.goType(t.rep, n), nil), n))
		out = append(out, l.storeDefault(sink{kind: sinkStore, rep: t.rep, name: tmp}, raw, e.def, n)...)
		v = value{x: ident(tmp), rep: t.rep, pure: true}
	default:
		v = l.convert(raw, t.rep, n)
	}
	x := l.typed(v, t.rep, n)
	if t.tdz != "" {
		x = tdzCheck(x, t.tdz, t.node)
	}
	out = append(out, at(l, t.store(x), n))
	if t.isProperty() {
		if fld, adds := l.addsProperty(n); adds {
			out = append(out, at(l, orderAdd(t.object, fld), n))
		}
	}
	return out
}

// --- Declarations, parameters, loops and assignments ---

// patternDecl lowers the variable declaration d, whose name is a pattern,
// with its initializer.
func (l *lowerer) patternDecl(d *tsast.Node) []ast.Stmt {
	stmts, _ := l.destructureExpr(bindingPattern(d.Name()), d.Initializer())
	return stmts
}

// destructuringAssign lowers the destructuring assignment n
// ([a, b] = xs, ({ a, b } = o)). Its value is the source.
func (l *lowerer) destructuringAssign(n *tsast.Node) ([]ast.Stmt, value) {
	b := n.AsBinaryExpression()
	return l.destructureExpr(assignmentPattern(b.Left), b.Right)
}
