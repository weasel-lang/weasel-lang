package lower

import (
	"fmt"
	"go/ast"
	"go/token"
	"slices"
	"strings"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/names"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Unions of object types (WSL-A-0003 rule 4, WSL-T-0038): a discriminated
// union of data shapes (type Shape = Circle | Rect), a union of data shapes
// told apart with 'in', a union of classes told apart with instanceof, or
// a mix of these, is a sealed Go interface (typemap.Union), whose values
// hold the object: the *S of a data shape, or the most-derived object of a
// class (x.self.(U) for a class of a hierarchy), as a behavioural
// interface's values do.
//
//	type Shape interface {
//		isShape()
//		Shape_kind() string
//	}
//
//	func (*Circle) isShape() {}
//	func (o *Circle) Shape_kind() string { return o.kind }
//
// The marker method isShape seals the interface: only the members' structs
// declare it. A struct may belong to several unions (one struct per
// structure, WSL-I-0005 decision A), so each union has a marker of its
// own. The getters through which the program reads a property that every
// member has (the discriminant, s.kind, among them) are declared on demand,
// one per union and property, on each member; a method that every member
// class has is called through a forwarding method in the same way, which
// dispatches as a call on the member does (through self where a subclass
// overrides it). For a member class, the methods are declared on the class
// and reach its subclasses by Go's promotion; their Go names are checked
// free in every member's struct and in every subclass of a member class.
//
// Narrowing is Rule 0: the checker narrows a union value by its
// discriminant (s.kind === "circle", switch (s.kind)), with 'in' or with
// instanceof, and each reference converts from its declared representation
// to the narrowed one with a type assertion (typemap's FromUnion: s.(*Circle),
// asC(s) for a class of a hierarchy, s.(U2) for a union of some of the
// members). An object flows into a union as U(x) (ToUnion), and a union
// into a union that includes its members as U1(x): the interface of a
// union embeds the interface of every union that includes its members
// (unionDecls), so that Go converts it.
//
// 'p' in x tests whether the object has the property p: a constant for a
// data shape that has it as a required property (or lacks it), the
// optional field's presence for one that has it as an optional property,
// and a type switch over the members for a union.

// unionInfo is what lowering knows about a union of object types: the Go
// names of its marker and of the methods through which it reaches its
// members' properties and methods.
type unionInfo struct {
	u      *typemap.Union
	marker string
	// members are the properties and methods read or called through the
	// union, in the order of their first use.
	members []unionMember
}

// unionMember is a property or method of every member of a union, reached
// through the union's interface.
type unionMember struct {
	name   string
	goName string
	// method reports a method of the member classes, called through a
	// forwarding method of the same Func (rep); otherwise the member is a
	// property, read through a getter that returns rep.
	method bool
	rep    typemap.Rep
}

// presentUnion returns the union of r, a value of a union of object types
// or an rt.Nullish of one, or nil.
func presentUnion(r typemap.Rep) *typemap.Union {
	if r.Kind() == typemap.KindNullish {
		r = r.Elem()
	}
	return r.Union()
}

// asUnion returns r, a value that may be absent, as a value of the union u:
// the same absent values.
func asUnion(r typemap.Rep, u *typemap.Union) typemap.Rep {
	if r.Kind() == typemap.KindNullish {
		return typemap.NullishOf(typemap.UnionRep(u))
	}
	return typemap.UnionRep(u).OrAbsent(r.Absent())
}

// unionInfoOf returns the unionInfo of u, made on first use.
func (l *lowerer) unionInfoOf(u *typemap.Union) *unionInfo {
	if info := l.unions[u]; info != nil {
		return info
	}
	if l.unions == nil {
		l.unions = map[*typemap.Union]*unionInfo{}
		l.unionNames = names.NewScope(nil)
	}
	info := &unionInfo{u: u}
	l.unions[u] = info
	l.unionOrder = append(l.unionOrder, info)
	info.marker = l.unionMethodName(u, "is"+u.GoName())
	return info
}

// unionMethodName returns a Go name for a method that the members of u get:
// one that no union's method has (unionNames), and that is free in every
// member's struct and, for a member class, in it and in its subclasses,
// where it is reserved.
func (l *lowerer) unionMethodName(u *typemap.Union, hint string) string {
	for {
		name := l.unionNames.Fresh(hint)
		if !l.takenInMembers(u, name) {
			for _, c := range l.memberClasses(u) {
				c.ReserveName(name)
			}
			return name
		}
	}
}

// takenInMembers reports whether a member of u, or a subclass of a member
// class, has a field or method of the Go name name.
func (l *lowerer) takenInMembers(u *typemap.Union, name string) bool {
	switch name {
	case typemap.ObjectMethod, typemap.PropMethod, typemap.OrderMethod, typemap.OrderField, typemap.SelfField, typemap.SelfMethod, typemap.ErrorField:
		return true
	}
	for _, m := range u.Members() {
		if s := m.Shape(); s != nil {
			for _, f := range s.Fields() {
				if f.GoName == name {
					return true
				}
			}
		}
	}
	for _, c := range l.memberClasses(u) {
		if c.NameTaken(name) {
			return true
		}
	}
	return false
}

// memberClasses returns the member classes of u and all their subclasses.
func (l *lowerer) memberClasses(u *typemap.Union) []*typemap.Class {
	var out []*typemap.Class
	for _, c := range u.Classes() {
		if !slices.Contains(out, c) {
			out = append(out, c)
		}
		if info := l.classInfos[c]; info != nil {
			for _, d := range info.below() {
				if !slices.Contains(out, d.cls) {
					out = append(out, d.cls)
				}
			}
		}
	}
	return out
}

// unionAccess returns the union of the object of the property access n, if
// it is a value of a union of object types (which may be absent, as the
// receiver of '?.').
func (l *lowerer) unionAccess(n *tsast.Node) (*typemap.Union, bool) {
	if n.Kind != tsast.KindPropertyAccessExpression || !tsast.IsIdentifier(n.Name()) {
		return nil, false
	}
	r, err := l.m.ValueOf(l.typeAt(n.Expression()))
	if err != nil {
		return nil, false
	}
	u := presentUnion(r)
	return u, u != nil
}

// unionMemberOf returns the member of the union u named by the property
// access n (whose object is a value of u): the getter or forwarding method
// through which the union reaches it, declared on first use.
func (l *lowerer) unionMemberOf(n *tsast.Node, u *typemap.Union) (unionMember, bool) {
	info := l.unionInfoOf(u)
	name := n.Name().Text()
	for _, m := range info.members {
		if m.name == name {
			return m, true
		}
	}
	method, rep, why := l.m.UnionMember(u, name, l.c.NonNullableType(l.typeAt(n.Expression())))
	if why != "" {
		l.unsupported(n, "Reading '%s' of a value of type '%s' is not supported yet: %s. Narrow the value to one member first, as with a test of its discriminant.", name, l.c.TypeToString(l.c.NonNullableType(l.typeAt(n.Expression()))), why)
		return unionMember{}, false
	}
	m := unionMember{name: name, method: method, rep: rep, goName: l.unionMethodName(u, u.GoName()+"_"+names.Base(name, false))}
	info.members = append(info.members, m)
	return m, true
}

// unionRecv lowers the object of the property access n on a value of the
// union u.
func (l *lowerer) unionRecv(n *tsast.Node, u *typemap.Union) value {
	v := l.expr(n)
	if v.rep.Kind() == typemap.KindNullish {
		return l.convert(v, typemap.UnionRep(u).OrAbsent(typemap.Undefined), n)
	}
	return v
}

// unionProperty lowers the property access n if it reads a property of a
// value of a union of object types: o.U_p(), converted to the type the
// checker gives the read (Rule 0).
func (l *lowerer) unionProperty(n *tsast.Node) (value, bool) {
	u, ok := l.unionAccess(n)
	if !ok {
		return value{}, false
	}
	m, ok := l.unionMemberOf(n, u)
	if !ok {
		return bad(typemap.Float64), true
	}
	if m.method {
		l.internal(n, "reading the method '%s' without calling it", m.name)
		return bad(m.rep), true
	}
	recv := l.unionRecv(n.Expression(), u)
	get := &ast.CallExpr{Fun: &ast.SelectorExpr{X: operand(recv.x, precPrimary), Sel: ident(m.goName)}}
	return l.narrowRead(n, get, m.rep, false), true
}

// unionCall lowers the call n if its callee is a method of a value of a
// union of classes (o.m(…)): a call of the union's forwarding method, with
// the arguments as for a function call. A property holding a function is a
// function value (see unionProperty).
func (l *lowerer) unionCall(n, callee *tsast.Node, args []*tsast.Node) (value, bool) {
	u, ok := l.unionAccess(callee)
	if !ok {
		return value{}, false
	}
	m, ok := l.unionMemberOf(callee, u)
	if !ok {
		return bad(typemap.Void), true
	}
	if !m.method {
		return l.callFunc(n, callee, args), true
	}
	return l.callFuncValue(n, callee, args, func(e *tsast.Node) value {
		recv := l.unionRecv(skipParens(e).Expression(), u)
		return value{x: &ast.SelectorExpr{X: operand(recv.x, precPrimary), Sel: ident(m.goName)}, rep: m.rep, pure: recv.pure}
	}), true
}

// --- in ---

// inExpr lowers "p" in x, where x is an object of a data shape or a value
// of a union of data shapes (see the top of this file).
func (l *lowerer) inExpr(n *tsast.Node) value {
	b := n.AsBinaryExpression()
	if isDictType(l.c, l.typeAt(b.Right)) {
		return l.inDict(n)
	}
	name := skipParens(b.Left).Text()
	v := l.expr(b.Right)
	has := func(o ast.Expr, s *typemap.Shape) (ast.Expr, bool) {
		f, ok := s.Field(name)
		switch {
		case !ok:
			return ident("false"), true
		case !f.Optional:
			return ident("true"), true
		}
		x := &ast.SelectorExpr{X: operand(o, precPrimary), Sel: ident(f.GoName)}
		switch {
		case f.Rep.Kind() == typemap.KindOpt:
			return methodCall(x, "IsSome"), false
		case f.Rep.Kind() == typemap.KindNullish:
			return unary(token.NOT, methodCall(x, "IsUndefined")), false
		}
		return binary(x, token.NEQ, ident("nil")), false
	}
	switch {
	case v.rep.Kind() == typemap.KindStruct:
		x, constant := has(v.x, v.rep.Shape())
		if !constant {
			return value{x: x, rep: typemap.Bool, pure: v.pure}
		}
		if v.pure {
			return value{x: x, rep: typemap.Bool, pure: true}
		}
		return value{x: iife(ident("bool"), at(l, blank(v.x), b.Right), at(l, &ast.ReturnStmt{Results: []ast.Expr{x}}, n)), rep: typemap.Bool}
	case v.rep.Kind() == typemap.KindUnion:
		// func() bool { switch o := x.(type) { case *A: return true; case
		// *B: return o.p.IsSome() }; return false }()
		o := "o"
		sw := &ast.TypeSwitchStmt{Assign: assignStmt(ident(o), token.DEFINE, &ast.TypeAssertExpr{X: operand(v.x, precPrimary)}), Body: &ast.BlockStmt{}}
		var always []ast.Expr
		used := false
		for _, m := range v.rep.Union().Members() {
			s := m.Shape()
			if s == nil {
				l.internal(n, "'in' on a union with the class %s", m)
				return bad(typemap.Bool)
			}
			x, constant := has(ident(o), s)
			switch {
			case constant && isTrue(x):
				always = append(always, m.GoType())
			case !constant:
				used = true
				sw.Body.List = append(sw.Body.List, &ast.CaseClause{List: []ast.Expr{m.GoType()}, Body: []ast.Stmt{&ast.ReturnStmt{Results: []ast.Expr{x}}}})
			}
		}
		if len(always) > 0 {
			sw.Body.List = append([]ast.Stmt{&ast.CaseClause{List: always, Body: []ast.Stmt{&ast.ReturnStmt{Results: []ast.Expr{ident("true")}}}}}, sw.Body.List...)
		}
		if !used {
			sw.Assign = &ast.ExprStmt{X: &ast.TypeAssertExpr{X: operand(v.x, precPrimary)}}
		}
		return value{x: iife(ident("bool"), at(l, sw, n), at(l, &ast.ReturnStmt{Results: []ast.Expr{ident("false")}}, n)), rep: typemap.Bool}
	}
	l.internal(n, "'in' on a value of representation %s", v.rep.Describe())
	return bad(typemap.Bool)
}

func isTrue(x ast.Expr) bool {
	id, ok := x.(*ast.Ident)
	return ok && id.Name == "true"
}

// --- Conversions ---

// convertUnion converts v to the representation to where a union of object
// types and an rt.Nullish are involved, which typemap.Convert does not
// handle: through the present representation on one side, or for two
// rt.Nullish values element by element with rt.MapNullish. It reports false
// for any other pair.
func (l *lowerer) convertUnion(v value, to typemap.Rep, node *tsast.Node) (value, bool) {
	if presentUnion(v.rep) == nil && presentUnion(to) == nil {
		return value{}, false
	}
	switch {
	case v.rep.Kind() == typemap.KindNullish && to.Kind() == typemap.KindNullish:
		if _, ok := typemap.Convert(v.rep.Elem(), to.Elem()); !ok {
			return value{}, false
		}
		f := l.converter(v.rep.Elem(), to.Elem(), node)
		return value{x: rtCall("MapNullish", v.x, f), rep: to, pure: v.pure}, true
	case v.rep.Kind() == typemap.KindNullish:
		mid := v.rep.Elem().OrAbsent(typemap.Undefined)
		if a := to.Absent(); !a.IsZero() {
			mid = v.rep.Elem().OrAbsent(a)
		}
		if _, ok := typemap.Convert(v.rep, mid); !ok {
			return value{}, false
		}
		if _, ok := typemap.Convert(mid, to); !ok {
			return value{}, false
		}
		return l.convert(l.convert(v, mid, node), to, node), true
	case to.Kind() == typemap.KindNullish:
		mid := to.Elem().OrAbsent(v.rep.Absent())
		if _, ok := typemap.Convert(v.rep, mid); !ok {
			return value{}, false
		}
		return l.convert(l.convert(v, mid, node), to, node), true
	}
	return value{}, false
}

// equalUnions converts x and y, the operands of === or !== (n), where one
// of them is a value of a union of object types, so that Go's == compares
// them: an object as a value of the union (its most-derived object), a
// union value as one of a union that includes its members, or as an object
// of a class that every member inherits. Where it compares them itself, as
// Go any (two unions neither of which includes the other, or a union and
// an object of a base class of some of its members, by its most-derived
// object), it returns the comparison as the third result.
func (l *lowerer) equalUnions(n *tsast.Node, x, y value, tok token.Token) (value, value, *value) {
	b := n.AsBinaryExpression()
	xu, yu := presentUnion(x.rep), presentUnion(y.rep)
	switch {
	case xu == nil && yu == nil:
		return x, y, nil
	case xu == nil:
		w, v, cmp := l.equalUnion(y, x, yu, presentUnion(x.rep), tok, b.Right, b.Left, true)
		return v, w, cmp
	}
	return l.equalUnion(x, y, xu, yu, tok, b.Left, b.Right, false)
}

// equalUnion is equalUnions with x, of the union xu, on one side and y on
// the other (swapped: y is the left operand); xn and yn are their nodes.
func (l *lowerer) equalUnion(x, y value, xu, yu *typemap.Union, tok token.Token, xn, yn *tsast.Node, swapped bool) (value, value, *value) {
	nullish := x.rep.Kind() == typemap.KindNullish || y.rep.Kind() == typemap.KindNullish
	anyOf := func(e ast.Expr) ast.Expr { return &ast.CallExpr{Fun: ident("any"), Args: []ast.Expr{e}} }
	compare := func(a, c ast.Expr) *value {
		if swapped {
			a, c = c, a
		}
		return &value{x: binary(anyOf(a), tok, anyOf(c)), rep: typemap.Bool, pure: x.pure && y.pure}
	}
	switch {
	case yu != nil && xu == yu:
	case yu != nil && xu.Includes(yu):
		y = l.convert(y, asUnion(y.rep, xu), yn)
	case yu != nil && yu.Includes(xu):
		x = l.convert(x, asUnion(x.rep, yu), xn)
	case yu != nil && !nullish && !differentAbsent(x.rep, y.rep):
		return x, y, compare(x.x, y.x)
	case yu == nil:
		p := y.rep
		if p.Kind() == typemap.KindNullish {
			p = p.Elem()
		}
		if p.Kind() != typemap.KindStruct && p.Kind() != typemap.KindClass {
			break
		}
		if xu.Covers(p.Present()) {
			y = l.convert(y, asUnion(y.rep, xu), yn)
			break
		}
		c := p.Class()
		if c == nil {
			break
		}
		all := true
		for _, m := range xu.Members() {
			all = all && m.Class() != nil && m.Class().Inherits(c)
		}
		if all {
			x = l.convert(x, asClass(x.rep, c), xn)
			break
		}
		// An object of a base class of some members: compare the
		// most-derived objects, x's and y's (y.self), as Go any.
		if info := l.classInfos[c]; info != nil && info.hier && !nullish && !differentAbsent(x.rep, y.rep) {
			yself := ast.Expr(&ast.SelectorExpr{X: operand(y.x, precPrimary), Sel: ident(typemap.SelfField)})
			if !y.rep.Absent().IsZero() {
				yself = iife(ident("any"),
					&ast.IfStmt{Init: assignStmt(ident("o"), token.DEFINE, y.x), Cond: binary(ident("o"), token.NEQ, ident("nil")),
						Body: &ast.BlockStmt{List: []ast.Stmt{&ast.ReturnStmt{Results: []ast.Expr{&ast.SelectorExpr{X: ident("o"), Sel: ident(typemap.SelfField)}}}}}},
					&ast.ReturnStmt{Results: []ast.Expr{ident("nil")}})
			}
			return x, y, compare(x.x, yself)
		}
	}
	return x, y, nil
}

// --- Declarations ---

// unionDecls returns the declarations of the interfaces of the unions that
// the generated code uses, and the methods of their members: the marker
// and the members' getters and forwarding methods (see the top of this
// file). The interface of a union embeds those of the declared unions that
// include its members.
func (l *lowerer) unionDecls() []ast.Decl {
	var methods []ast.Decl
	done := map[*typemap.Union]bool{}
	for changed := true; changed; {
		changed = false
		for _, u := range l.m.Unions() {
			if done[u] || !u.Used() {
				continue
			}
			done[u] = true
			changed = true
			methods = append(methods, l.unionMethods(l.unionInfoOf(u))...)
		}
	}
	var out []ast.Decl
	for _, u := range l.m.Unions() {
		if !done[u] {
			continue
		}
		info := l.unionInfoOf(u)
		it := &ast.InterfaceType{Methods: &ast.FieldList{}}
		for _, w := range l.m.Unions() {
			if w != u && done[w] && w.Includes(u) {
				it.Methods.List = append(it.Methods.List, &ast.Field{Type: w.TypeName()})
			}
		}
		it.Methods.List = append(it.Methods.List, &ast.Field{Names: []*ast.Ident{ident(info.marker)}, Type: &ast.FuncType{Params: &ast.FieldList{}}})
		for _, m := range info.members {
			sig := m.rep
			if !m.method {
				sig = typemap.FuncOf(nil, m.rep)
			}
			it.Methods.List = append(it.Methods.List, &ast.Field{Names: []*ast.Ident{ident(m.goName)}, Type: sig.GoType()})
		}
		d := &ast.GenDecl{Tok: token.TYPE, Specs: []ast.Spec{&ast.TypeSpec{Name: ident(u.GoName()), Type: it}}}
		if n, ok := u.Decl.(*tsast.Node); ok {
			d = at(l, d, n)
		}
		out = append(out, d)
	}
	return append(out, methods...)
}

// unionMethods returns the methods that the members of the union of info
// get: its marker, and a getter or forwarding method per member of
// info.members.
func (l *lowerer) unionMethods(info *unionInfo) []ast.Decl {
	var out []ast.Decl
	pos := l.file.AsNode()
	if n, ok := info.u.Decl.(*tsast.Node); ok {
		pos = n
	}
	for _, m := range info.u.Members() {
		recvType := m.GoType()
		var cinfo *classInfo
		if c := m.Class(); c != nil {
			cinfo = l.classInfos[c]
		}
		recv := func(name string) *ast.FieldList {
			return &ast.FieldList{List: []*ast.Field{{Names: []*ast.Ident{ident(name)}, Type: recvType}}}
		}
		out = append(out, at(l, &ast.FuncDecl{Recv: &ast.FieldList{List: []*ast.Field{{Type: m.GoType()}}}, Name: ident(info.marker),
			Type: &ast.FuncType{Params: &ast.FieldList{}}, Body: &ast.BlockStmt{}}, pos))
		for _, um := range info.members {
			o := ident("o")
			if um.method {
				mem, _ := m.Class().Member(um.name, false)
				ft := l.goType(um.rep, pos).(*ast.FuncType)
				var args []ast.Expr
				for i, p := range ft.Params.List {
					name := fmt.Sprintf("p%d", i)
					p.Names = []*ast.Ident{ident(name)}
					args = append(args, ident(name))
				}
				call := &ast.CallExpr{Fun: l.virtualSel(o, pos, cinfo, mem, mem.GoName), Args: args}
				var body []ast.Stmt
				if um.rep.Result().HasGoType() {
					body = []ast.Stmt{&ast.ReturnStmt{Results: []ast.Expr{call}}}
				} else {
					body = []ast.Stmt{&ast.ExprStmt{X: call}}
				}
				out = append(out, at(l, &ast.FuncDecl{Recv: recv("o"), Name: ident(um.goName), Type: ft, Body: &ast.BlockStmt{List: body}}, pos))
				continue
			}
			var x ast.Expr
			from := typemap.MemberValueRep(m, um.name)
			if s := m.Shape(); s != nil {
				f, _ := s.Field(um.name)
				x = &ast.SelectorExpr{X: o, Sel: ident(f.GoName)}
			} else {
				mem, _ := m.Class().Member(um.name, false)
				if mem.Kind == tsc.MemberField {
					x = &ast.SelectorExpr{X: o, Sel: ident(m.Class().Fields()[mem.Field].GoName)}
				} else {
					x = &ast.CallExpr{Fun: l.virtualSel(o, pos, cinfo, mem, mem.GoName)}
				}
			}
			conv, ok := typemap.Convert(from, um.rep)
			if !ok {
				l.internal(pos, "no conversion from %s to %s for '%s' of %s", from, um.rep, um.name, info.u.GoName())
				continue
			}
			out = append(out, at(l, &ast.FuncDecl{Recv: recv("o"), Name: ident(um.goName),
				Type: &ast.FuncType{Params: &ast.FieldList{}, Results: &ast.FieldList{List: []*ast.Field{{Type: l.goType(um.rep, pos)}}}},
				Body: &ast.BlockStmt{List: []ast.Stmt{&ast.ReturnStmt{Results: []ast.Expr{conv.Apply(x, um.rep)}}}}}, pos))
		}
	}
	return out
}

// unionRule5 reports the value node, of type src and representation from,
// flowing into a slot of type dst and representation to, one of which is
// or contains a union of object types, where weasel-ts has no conversion.
func (l *lowerer) unionRule5(node *tsast.Node, src, dst string, from, to typemap.Rep) bool {
	if innerUnion(from) == nil && innerUnion(to) == nil {
		return false
	}
	switch {
	case presentUnion(from) != nil && presentIface(to) != nil:
		l.unsupported(node, "A value of type '%s' where type '%s' is expected is not supported yet: weasel-ts represents a union of object types by a Go interface of its own, which does not convert to a behavioural interface. Narrow the value to one member first, with 'instanceof' or a test of its discriminant.", src, dst)
	case presentUnion(from) != nil && to.Kind() != typemap.KindArray && to.Kind() != typemap.KindFunc:
		l.unsupported(node, "A value of type '%s' where type '%s' is expected is not supported: weasel-ts represents a union of object types by a Go interface of its own, which converts only to a union that includes its members, to one of its members where the checker has narrowed it, and to a class that every member extends (WSL-A-0003 rules 4 and 5).", src, dst)
	case from.Kind() == typemap.KindArray || to.Kind() == typemap.KindArray || from.Kind() == typemap.KindFunc || to.Kind() == typemap.KindFunc:
		l.unsupported(node, "A value of type '%s' where type '%s' is expected is not supported: an object can be used as a value of a union (weasel-ts converts it to a Go interface value), and a value of a union as one of another, but not inside an array, a function or another value, which JavaScript shares as it is: its Go value holds the values in their own representation. Give the array (or value) the type it is used with from the start, such as '%s'.", src, dst, dst)
	default:
		var ms []string
		if u := innerUnion(to); u != nil {
			for _, m := range u.Members() {
				ms = append(ms, m.String())
			}
		}
		l.unsupported(node, "A value of type '%s' where type '%s' is expected is not supported: weasel-ts represents a union of object types by a Go interface that holds only objects of its members' Go structs (%s), which a value of another data shape, a behavioural interface or another union cannot be (WSL-A-0003 rules 4 and 5). Build an object of one of the members instead.", src, dst, strings.Join(ms, ", "))
	}
	return true
}

// innerUnion returns the union of r, or of its elements or present value,
// or nil.
func innerUnion(r typemap.Rep) *typemap.Union {
	for r.Kind() == typemap.KindArray || r.Kind() == typemap.KindOpt || r.Kind() == typemap.KindNullish {
		r = r.Elem()
	}
	return r.Union()
}

// --- Object literals ---

// literalMember returns the member of the union of object types ctx (the
// contextual type of the object literal n, which may include null and
// undefined) whose struct the literal builds: the data shape among the
// union's members that the literal's own type is assignable to (for a
// discriminated union, the one its discriminant names). Where several are,
// the struct of the literal's own type if it is one of them, else the
// first. It reports false if none is.
func (l *lowerer) literalMember(n *tsast.Node, ctx tsc.Type) (typemap.Rep, bool) {
	own := l.typeAt(n)
	ownRep, _ := l.m.Of(own)
	var found []typemap.Rep
	members := ctx.UnionMembers()
	if members == nil {
		members = []tsc.Type{ctx}
	}
	for _, mt := range members {
		if k := mt.Kind(); k == tsc.KindUndefined || k == tsc.KindNull {
			continue
		}
		r, err := l.m.Of(mt)
		if err != nil || r.Kind() != typemap.KindStruct || !l.c.IsTypeAssignableTo(own, mt) {
			continue
		}
		if r.Equal(ownRep) {
			return r, true
		}
		if !slices.ContainsFunc(found, r.Equal) {
			found = append(found, r)
		}
	}
	if len(found) == 0 {
		return typemap.Rep{}, false
	}
	return found[0], true
}

// --- never ---

// neverValue returns the value of a reference whose type the checker has
// narrowed to never (or of a variable or parameter declared never): code
// that a program never reaches, as the checker proves. It is lowered as a
// call that does not return (see value.never), rt.Unreachable(), which
// traps if it is reached after all.
func (l *lowerer) neverValue() value {
	return value{x: rtCall("Unreachable"), rep: typemap.Void, never: true}
}

// isNeverVar reports whether s is a variable declared with the type never,
// which has no Go variable: its initializer and every reference to it are
// code that never runs.
func isNeverVar(c *tsc.Checker, s tsc.Symbol) bool {
	return c.TypeOfSymbol(s).Kind() == tsc.KindNever
}

// literalDifference reports whether the shapes a and b have the same
// properties, with the same optionality and representations, and differ
// only in the literal type of one (see typemap.Field.Literal): the name of
// the first such property and its types in a and b.
func literalDifference(a, b *typemap.Shape) (string, string, string, bool) {
	if a == nil || b == nil || a == b || len(a.Fields()) != len(b.Fields()) {
		return "", "", "", false
	}
	name, la, lb := "", "", ""
	for _, fa := range a.Fields() {
		fb, ok := b.Field(fa.Name)
		if !ok || fa.Optional != fb.Optional || !fa.Rep.Equal(fb.Rep) {
			return "", "", "", false
		}
		if fa.Literal != fb.Literal && name == "" {
			name, la, lb = fa.Name, fa.Literal, fb.Literal
		}
	}
	lit := func(l string, r typemap.Rep) string {
		switch {
		case l != "":
			return l
		case r.Kind() == typemap.KindFloat64:
			return "number"
		case r.Kind() == typemap.KindBool:
			return "boolean"
		case r.Kind() == typemap.KindString:
			return "string"
		}
		return r.String()
	}
	if name == "" {
		return "", "", "", false
	}
	fa, _ := a.Field(name)
	return name, lit(la, fa.Rep), lit(lb, fa.Rep), true
}
