package lower

import (
	"go/ast"
	"go/token"
	"strconv"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Object spread ({ ...a, x: 1 }, WSL-T-0033) and object rest elements
// ({ a, ...rest } = o) build a new object from parts: the properties written
// in the literal, and the properties of each spread source. JavaScript
// evaluates the parts in order: a spread source is evaluated and its
// properties copied at once, before the next part, a later property
// overwrites an earlier one in place (it keeps the earlier one's position in
// the property order), and an optional property that the source does not
// have is not copied. Spreading a value that is null or undefined copies
// nothing. The lowering does the same, step by step, in an immediately
// invoked function literal:
//
//	{ ...a, x: f() }     func() *P {
//	                         o := &P{}
//	                         o.y = a.y
//	                         if a.p.IsSome() { o.p = a.p }    (p?: number)
//	                         o.x = f()
//	                         return o
//	                     }()
//
// (a copy that a later part overwrites anyway, a.x here, is left out.) The
// struct is that of the literal's contextual type, if it is a data shape, or
// of its own type; a source property that the struct does not have is
// rejected (WSL-A-0003 rule 5), as a written one is (objectLiteral).
//
// If the struct is Ordered (see print.go), each step also adds the property
// to the new object's order: in the source's own order where the source is
// Ordered (Order.AddMapped), else in the source's fixed print order. Where it
// is not, the order analysis has proved that every object the parts build
// has its properties in the struct's fixed order.

// objectPart is a part of an object that newObject builds: a property of an
// object literal (a property assignment or a shorthand), or a spread
// source.
type objectPart struct {
	prop   *tsast.Node
	spread *spreadPart
}

// spreadPart is a spread source: the expression of a spread assignment
// (...a), or, for an object rest element, the object destructured (src, a
// value that can be used more than once) without the properties the pattern
// takes (exclude).
type spreadPart struct {
	node    *tsast.Node
	expr    *tsast.Node
	src     value
	exclude []string
	// required reports that the new object needs the source's properties,
	// so that a stale source may not be absent (see requireSources).
	required bool
}

// spreadLiteral lowers an object literal with spread assignments (see the
// top of this file).
func (l *lowerer) spreadLiteral(n *tsast.Node) value {
	rep := l.literalRep(n)
	if rep.Kind() != typemap.KindStruct {
		l.internal(n, "an object literal of representation %s", rep.Describe())
		return bad(rep)
	}
	var parts []objectPart
	for _, p := range n.AsObjectLiteralExpression().Properties.Nodes {
		if p.Kind == tsast.KindSpreadAssignment {
			parts = append(parts, objectPart{spread: &spreadPart{node: p, expr: p.Expression()}})
		} else {
			parts = append(parts, objectPart{prop: p})
		}
	}
	return l.newObject(n, rep, parts)
}

// hasSpreadAssignment reports whether the object literal n has a spread
// assignment (...a).
func hasSpreadAssignment(n *tsast.Node) bool {
	for _, p := range n.AsObjectLiteralExpression().Properties.Nodes {
		if p.Kind == tsast.KindSpreadAssignment {
			return true
		}
	}
	return false
}

// newObject builds an object of the struct rep from parts (see the top of
// this file).
func (l *lowerer) newObject(n *tsast.Node, rep typemap.Rep, parts []objectPart) value {
	shape := rep.Shape()
	ordered := shape.Ordered()
	l.requireSources(shape, parts)
	// overwritten[i] holds the fields that a part after part i writes
	// unconditionally.
	overwritten := make([]map[string]bool, len(parts))
	acc := map[string]bool{}
	for i := len(parts) - 1; i >= 0; i-- {
		overwritten[i] = acc
		next := map[string]bool{}
		for k := range acc {
			next[k] = true
		}
		for _, name := range l.partWrites(parts[i]) {
			next[name] = true
		}
		acc = next
	}
	for _, f := range shape.Fields() {
		if !f.Optional && !acc[f.Name] {
			l.internal(n, "the object has no property '%s' of %s", f.Name, rep)
			return bad(rep)
		}
	}

	defer l.enter()()
	o := l.scope.Fresh("o")
	obj := value{x: ident(o), rep: rep, pure: true}
	stmts := []ast.Stmt{at(l, assignStmt(ident(o), token.DEFINE, &ast.UnaryExpr{Op: token.AND, X: &ast.CompositeLit{Type: shape.TypeName()}}), n)}
	field := func(f typemap.Field) ast.Expr { return &ast.SelectorExpr{X: ident(o), Sel: ident(f.GoName)} }
	for i, part := range parts {
		if p := part.prop; p != nil {
			name := p.Name().Text()
			f, ok := shape.Field(name)
			if !ok {
				l.unsupported(p, "%s", rule5Message(l.c.TypeToString(l.typeAt(n)), l.c.TypeToString(l.c.ContextualType(n)), "", rep))
				return bad(rep)
			}
			var v value
			var e *tsast.Node
			if p.Kind == tsast.KindShorthandPropertyAssignment {
				e = p.Name()
				v = l.shorthand(p)
			} else {
				e = p.Initializer()
				v = l.open(e)
			}
			v = l.convert(v, f.Rep, e)
			stmts = append(stmts, at(l, assignStmt(field(f), token.ASSIGN, l.typed(v, f.Rep, e)), p))
			if ordered {
				stmts = append(stmts, at(l, orderAdd(obj.x, f), p))
			}
			continue
		}
		s, ok := l.copySpread(part.spread, obj, overwritten[i])
		if !ok {
			return bad(rep)
		}
		stmts = append(stmts, s...)
	}
	stmts = append(stmts, at(l, &ast.ReturnStmt{Results: []ast.Expr{ident(o)}}, n))
	return value{x: iife(l.goType(rep, n), stmts...), rep: rep}
}

// partWrites returns the names of the properties that the part writes
// unconditionally: a written property, or the required properties of a
// spread source that cannot be null or undefined.
func (l *lowerer) partWrites(part objectPart) []string {
	if part.prop != nil {
		return []string{part.prop.Name().Text()}
	}
	sp := part.spread
	r := sp.src.rep
	if sp.expr != nil {
		var err error
		if r, err = l.m.ValueOf(l.typeAt(sp.expr)); err != nil {
			return nil
		}
		if ref := l.staleRef(sp.expr); ref != nil && l.staleValues(ref).absent() && !sp.required {
			return nil
		}
	}
	if r.Kind() != typemap.KindStruct || !r.Absent().IsZero() {
		return nil
	}
	var out []string
	for _, f := range r.Shape().Fields() {
		if !f.Optional && !excluded(sp.exclude, f.Name) {
			out = append(out, f.Name)
		}
	}
	return out
}

func excluded(names []string, name string) bool {
	for _, n := range names {
		if n == name {
			return true
		}
	}
	return false
}

// copySpread returns the statements that evaluate the spread source sp and
// copy its properties into obj (see the top of this file). later holds the
// fields that a later part writes unconditionally, whose copies are left
// out where the order does not need them.
func (l *lowerer) copySpread(sp *spreadPart, obj value, later map[string]bool) ([]ast.Stmt, bool) {
	dst := obj.rep.Shape()
	var stmts []ast.Stmt
	src := sp.src
	if sp.expr != nil {
		if sp.required {
			src = l.slot(sp.expr, l.valueRepOf(l.typeAt(sp.expr), sp.expr))
		} else {
			src = l.maybeAbsent(sp.expr)
		}
		if !(src.pure && isSelectorChain(src.x)) {
			tmp := l.scope.Fresh("s")
			stmts = append(stmts, at(l, assignStmt(ident(tmp), token.DEFINE, l.typed(src, src.rep, sp.expr)), sp.expr))
			src = value{x: ident(tmp), rep: src.rep, pure: true}
		}
	}
	if src.x == nil {
		return stmts, true // the literal undefined or null: nothing to copy
	}
	// A source that may be null or undefined: copy only if it is present.
	var guard *ast.IfStmt
	switch {
	case src.rep.Kind() == typemap.KindNullish:
		v, ok := l.scope.Fresh("s"), l.scope.Fresh("ok")
		guard = &ast.IfStmt{
			Init: &ast.AssignStmt{Lhs: []ast.Expr{ident(v), ident(ok)}, Tok: token.DEFINE, Rhs: []ast.Expr{methodCall(src.x, "Get")}},
			Cond: ident(ok),
		}
		src = value{x: ident(v), rep: src.rep.Elem(), pure: true}
	case src.rep.Kind() == typemap.KindStruct && !src.rep.Absent().IsZero():
		guard = &ast.IfStmt{Cond: binary(src.x, token.NEQ, ident("nil"))}
	}
	if src.rep.Kind() != typemap.KindStruct {
		l.internal(sp.node, "spreading a value of representation %s", src.rep.Describe())
		return nil, false
	}
	from := src.rep.Shape()
	var mapping []rune // for AddMapped: the index in dst of each field of from
	var copies []ast.Stmt
	ordered := dst.Ordered()
	fields := from.Fields()
	if ordered && !from.Ordered() {
		// Copy (and add) in the source's fixed order.
		fields = l.fixedFields(from)
	}
	for range from.Fields() {
		mapping = append(mapping, skipIndex)
	}
	for _, fa := range fields {
		if excluded(sp.exclude, fa.Name) {
			continue
		}
		fd, ok := dst.Field(fa.Name)
		if !ok {
			l.rule5Spread(sp, fa.Name)
			return nil, false
		}
		mapping[fa.Index] = rune(fd.Index)
		if later[fa.Name] && !ordered {
			continue
		}
		read := value{x: &ast.SelectorExpr{X: operand(src.x, precPrimary), Sel: ident(fa.GoName)}, rep: fa.Rep, pure: true}
		var step []ast.Stmt
		if !later[fa.Name] {
			v := l.convert(read, fd.Rep, sp.node)
			step = append(step, at(l, assignStmt(&ast.SelectorExpr{X: obj.x, Sel: ident(fd.GoName)}, token.ASSIGN, v.x), sp.node))
		}
		if ordered && !from.Ordered() {
			step = append(step, at(l, orderAdd(obj.x, fd), sp.node))
		}
		if fa.Optional && len(step) > 0 {
			test := l.isAbsent(read, typemap.Undefined, false, token.NEQ, sp.node)
			step = []ast.Stmt{at(l, &ast.IfStmt{Cond: test.x, Body: &ast.BlockStmt{List: step}}, sp.node)}
		}
		copies = append(copies, step...)
	}
	if ordered && from.Ordered() {
		order := &ast.SelectorExpr{X: obj.x, Sel: ident(typemap.OrderField)}
		srcOrder := &ast.SelectorExpr{X: operand(src.x, precPrimary), Sel: ident(typemap.OrderField)}
		copies = append(copies, at(l, &ast.ExprStmt{X: methodCall(order, "AddMapped", srcOrder, &ast.BasicLit{Kind: token.STRING, Value: strconv.QuoteToASCII(string(mapping))})}, sp.node))
	}
	if guard != nil {
		if len(copies) == 0 {
			return stmts, true
		}
		guard.Body = &ast.BlockStmt{List: copies}
		return append(stmts, at(l, guard, sp.node)), true
	}
	return append(stmts, copies...), true
}

// skipIndex is the index that Order.AddMapped skips: a property of the
// source that the new object does not get (one an object rest element
// leaves out).
const skipIndex = 0xFFFF

// fixedFields returns the fields of the shape s, which is not Ordered, in
// the fixed order of its objects' properties (see print.go).
func (l *lowerer) fixedFields(s *typemap.Shape) []typemap.Field {
	fields := s.Fields()
	order, ok := l.objs.order[s]
	if !ok {
		l.internal(l.file.AsNode(), "the property order of %s, which the order analysis did not decide", s.GoName())
		return fields
	}
	if order == "" {
		return fields
	}
	out := make([]typemap.Field, 0, len(fields))
	for _, r := range order {
		out = append(out, fields[r])
	}
	return out
}

// rule5Spread reports spreading a value with the property name into an
// object whose type does not have it: WSL-A-0003 rule 5.
func (l *lowerer) rule5Spread(sp *spreadPart, name string) {
	if sp.expr != nil {
		lit := sp.node.Parent
		dst := l.c.TypeToString(l.c.ContextualType(lit))
		l.unsupported(sp.node, "Spreading a value of type '%s' into an object of type '%s' is not supported yet: it has the property '%s', which that type does not have, and weasel-ts represents each data shape, a set of properties, by a Go struct of its own (WSL-A-0003 rule 5). Spread into an object of the value's own type, or build the object from the properties it should have.", l.c.TypeToString(l.typeAt(sp.expr)), dst, name)
		return
	}
	var dst string
	switch n := sp.node; n.Kind {
	case tsast.KindBindingElement:
		dst = l.c.TypeToString(l.c.TypeOfSymbol(l.c.SymbolAtLocation(n.Name())))
	default:
		dst = l.c.TypeToString(l.c.TypeAtLocation(n.Expression()))
	}
	l.unsupported(sp.node, "A rest element of type '%s' is not supported here yet: it would get the property '%s', which that type does not have, and weasel-ts represents each data shape, a set of properties, by a Go struct of its own (WSL-A-0003 rule 5). Give the rest element the type of the remaining properties.", dst, name)
}
