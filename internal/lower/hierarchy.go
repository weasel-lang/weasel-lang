package lower

import (
	"go/ast"
	"go/token"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Inheritance (WSL-A-0003 Classes, WSL-T-0035).
//
// A class D that extends B is a struct that embeds B's, so that D's objects
// have B's fields and, through Go's promotion, B's methods; a value of type
// B is a *B, which for an object of D points at the B inside it (&d.B, the
// Upcast conversion of typemap). A class that is in a hierarchy (it extends
// a class, is extended, or is abstract) has, at the root of its hierarchy,
// a field self holding the object itself as its most-derived class, typed
// as the hierarchy's interface:
//
//	type Shape struct { self IShape; name string }
//	type IShape interface { area() float64 }      the members that dispatch
//	type Circle struct { Shape; r float64 }
//
// NewCircle sets this.self = this. A call of a method or accessor that a
// subclass of the receiver's class overrides (or that is abstract) goes
// through self: s.self.area(). A method that the root does not declare is
// reached through the interface of the class that introduces it:
// s.self.(ICircle).m(). Any other call is a direct call of the Go method,
// which Go's promotion resolves to the nearest class that declares it.
// super.m(…) calls the base's method directly: this.Shape.m(…). A class
// without a hierarchy keeps the plain *C of classes.go.
//
// Construction: a class that has subclasses gets an init function,
// initShape(this *Shape, params…), which runs what its constructor runs
// after the object is allocated; NewShape allocates, sets self and calls
// it, and a subclass's super(…) calls it on its own object's base part:
// initShape(&this.Shape, args…). The subclass's field initializers and
// parameter properties follow the call (see superStmt), as in JavaScript.
//
// instanceof and Rule 0 conversions to a subclass go through a function
// per class of a hierarchy, asCircle(o any) *Circle, a type switch over the
// class and its subclasses applied to the most-derived object (o.self),
// which gives nil for any other class.
//
// Printing reads the most-derived object too: each class of a printed
// hierarchy gets JSSelf (rt.SelfObject), which returns self, so that a *B
// that points into a D prints as a D, and its identity (for circular
// references) is the D's. Each class declares its own, nil-safe: one
// promoted from the base would dereference a nil pointer of the subclass.

// linkClasses records each class's base and subclasses, and which classes
// are in a hierarchy.
func (l *lowerer) linkClasses() {
	for _, info := range l.classOrder {
		if b := info.cls.Base(); b != nil {
			info.base = l.classInfos[b]
			if info.base == nil {
				l.internal(info.decl, "the base class %s of %s is not registered", b.GoName(), info.cls.GoName())
				continue
			}
			info.base.children = append(info.base.children, info)
		}
	}
	for _, info := range l.classOrder {
		// A subclass of Error is in a hierarchy even alone: a value of type
		// Error, or a caught exception, may be one of its objects, which
		// its cast function tells (see errorclasses.go).
		info.hier = info.base != nil || len(info.children) > 0 || info.cls.Abstract() || info.cls.IsError()
	}
}

// root returns the class at the top of info's hierarchy.
func (info *classInfo) root() *classInfo {
	r := info
	for r.base != nil {
		r = r.base
	}
	return r
}

// family returns the classes of info's hierarchy: its root and every class
// below it, in a depth-first order.
func (info *classInfo) family() []*classInfo {
	var out []*classInfo
	var visit func(c *classInfo)
	visit = func(c *classInfo) {
		out = append(out, c)
		for _, d := range c.children {
			visit(d)
		}
	}
	visit(info.root())
	return out
}

// below returns info's subclasses, directly or not, in a depth-first
// order.
func (info *classInfo) below() []*classInfo {
	var out []*classInfo
	for _, d := range info.children {
		out = append(out, d)
		out = append(out, d.below()...)
	}
	return out
}

// overridden reports whether a subclass of info, directly or not, declares
// an instance member named name (not a private name).
func (info *classInfo) overridden(name string) bool {
	for _, d := range info.below() {
		if m, ok := d.cls.OwnMember(name, false); ok && !m.Private {
			return true
		}
	}
	return false
}

// registerHierarchies names the Go declarations of the hierarchies (see the
// top of this file) in the package scope, once the classes have their
// names, and decides which members dispatch: each method or accessor that
// is abstract or that a subclass of the class introducing it overrides.
func (l *lowerer) registerHierarchies() {
	for _, info := range l.classOrder {
		if !info.hier {
			continue
		}
		name := info.cls.GoName()
		if len(info.children) > 0 {
			info.init = l.pkg.Fresh("init" + name)
		}
		info.cls.SetCastName(l.pkg.Fresh("as" + name))
		for _, mem := range info.cls.Members() {
			if mem.Static || mem.Private || mem.Overrides || mem.Kind == tsc.MemberField {
				continue
			}
			if mem.Abstract || info.overridden(mem.Name) {
				info.virtual = append(info.virtual, mem)
			}
		}
		if info.base == nil || len(info.virtual) > 0 {
			info.iface = l.pkg.Fresh("I" + name)
		}
	}
}

// structDecl returns the declaration of the class's struct: typemap's,
// with the field self first at the root of a hierarchy.
func (l *lowerer) structDecl(info *classInfo) *ast.GenDecl {
	d := info.cls.GoDecl()
	if info.hier && info.base == nil {
		st := d.Specs[0].(*ast.TypeSpec).Type.(*ast.StructType)
		self := &ast.Field{Names: []*ast.Ident{ident(typemap.SelfField)}, Type: ident(info.iface)}
		st.Fields.List = append([]*ast.Field{self}, st.Fields.List...)
	}
	return d
}

// interfaceDecls returns the declaration of the interface of the class
// (see registerHierarchies), if it has one: its virtual members as
// methods, and at the root of a hierarchy whose objects may be printed
// rt.Object, which every class of a printed hierarchy implements (see
// classPrintDecls).
func (l *lowerer) interfaceDecls(info *classInfo) []ast.Decl {
	if info.iface == "" {
		return nil
	}
	it := &ast.InterfaceType{Methods: &ast.FieldList{}}
	if info.base == nil && l.objs.printedClasses[info.cls] {
		it.Methods.List = append(it.Methods.List, &ast.Field{Type: rtSel("Object")})
	}
	method := func(name string, typ typemap.Rep, n *tsast.Node) {
		it.Methods.List = append(it.Methods.List, &ast.Field{Names: []*ast.Ident{ident(name)}, Type: l.goType(typ, n)})
	}
	for _, mem := range info.virtual {
		switch {
		case mem.Kind == tsc.MemberMethod:
			method(mem.GoName, mem.Rep, mem.Node)
		default:
			if mem.HasGet {
				method(mem.GoName, typemap.FuncOf(nil, mem.Rep), mem.Node)
			}
			if mem.HasSet {
				method(mem.SetGoName, typemap.FuncOf([]typemap.Rep{mem.Rep}, typemap.Void), mem.Node)
			}
		}
	}
	return []ast.Decl{at(l, &ast.GenDecl{Tok: token.TYPE, Specs: []ast.Spec{&ast.TypeSpec{Name: ident(info.iface), Type: it}}}, info.decl)}
}

// castDecls returns the function that converts the most-derived object of
// a hierarchy to the class of info (see the top of this file), if info is
// in a hierarchy and generated code calls it:
//
//	func asCircle(o any) *Circle {
//		switch o := o.(type) {
//		case *Circle:
//			return o
//		case *Unit:
//			return &o.Circle
//		}
//		return nil
//	}
func (l *lowerer) castDecls(info *classInfo) []ast.Decl {
	if !info.hier || !info.cls.CastUsed() {
		return nil
	}
	sw := &ast.TypeSwitchStmt{
		Assign: &ast.AssignStmt{Lhs: []ast.Expr{ident("o")}, Tok: token.DEFINE, Rhs: []ast.Expr{&ast.TypeAssertExpr{X: ident("o")}}},
		Body:   &ast.BlockStmt{},
	}
	for _, c := range append([]*classInfo{info}, info.below()...) {
		if c.cls.Abstract() {
			continue
		}
		var x ast.Expr = ident("o")
		if c != info {
			x = &ast.UnaryExpr{Op: token.AND, X: &ast.SelectorExpr{X: ident("o"), Sel: ident(info.cls.GoName())}}
		}
		sw.Body.List = append(sw.Body.List, &ast.CaseClause{
			List: []ast.Expr{&ast.StarExpr{X: c.cls.TypeName()}},
			Body: []ast.Stmt{&ast.ReturnStmt{Results: []ast.Expr{x}}},
		})
	}
	result := &ast.StarExpr{X: info.cls.TypeName()}
	typ := &ast.FuncType{
		Params:  &ast.FieldList{List: []*ast.Field{{Names: []*ast.Ident{ident("o")}, Type: ident("any")}}},
		Results: &ast.FieldList{List: []*ast.Field{{Type: result}}},
	}
	body := []ast.Stmt{&ast.ReturnStmt{Results: []ast.Expr{ident("nil")}}}
	if len(sw.Body.List) > 0 {
		body = append([]ast.Stmt{sw}, body...)
	}
	return []ast.Decl{at(l, &ast.FuncDecl{Name: ident(info.cls.CastName()), Type: typ, Body: &ast.BlockStmt{List: body}}, info.decl)}
}

// implicitParameters returns the signature and the Go parameters of the
// implicit constructor of the subclass of info, which has the parameters
// of its base's constructor.
func (l *lowerer) implicitParameters(info *classInfo) (typemap.Rep, *ast.FieldList) {
	sigs := l.c.ConstructSignatures(l.c.TypeOfSymbol(info.cls.Symbol()))
	if len(sigs) != 1 {
		l.internal(info.decl, "the class %s has %d construct signatures", info.cls.GoName(), len(sigs))
		return typemap.FuncOf(nil, typemap.Void), &ast.FieldList{}
	}
	sig, err := l.m.SignatureOf(sigs[0])
	if err != nil {
		l.internal(info.decl, "%v", err)
		return typemap.FuncOf(nil, typemap.Void), &ast.FieldList{}
	}
	params := &ast.FieldList{}
	syms := sigs[0].Parameters()
	for i, rep := range sig.Params() {
		name := "arg"
		if i < len(syms) {
			name = syms[i].Name()
		}
		params.List = append(params.List, &ast.Field{Names: []*ast.Ident{ident(l.scope.Fresh(name))}, Type: l.goType(rep, info.decl)})
	}
	return sig, params
}

// initCall returns initB(&this.B, args…): the initialization of the part
// of this that is the object of base, the base class of the class whose
// constructor is being lowered.
func (l *lowerer) initCall(base *classInfo, args []ast.Expr) *ast.CallExpr {
	part := &ast.UnaryExpr{Op: token.AND, X: &ast.SelectorExpr{X: ident(thisName), Sel: base.cls.TypeName().(*ast.Ident)}}
	return &ast.CallExpr{Fun: ident(base.init), Args: append([]ast.Expr{part}, args...)}
}

// isSuperStmt reports whether the statement n is a call super(…).
func isSuperStmt(n *tsast.Node) bool {
	if n.Kind != tsast.KindExpressionStatement {
		return false
	}
	e := skipParens(n.Expression())
	return e.Kind == tsast.KindCallExpression && skipParens(e.Expression()).Kind == tsast.KindSuperKeyword
}

// superStmt lowers the statement super(…) of the constructor of a
// subclass: the arguments, evaluated as for a call of the base's
// constructor, then the call of the base's init function on this's base
// part, then the class's own field initializers and parameter properties.
func (l *lowerer) superStmt(n *tsast.Node) []ast.Stmt {
	info := l.ctor
	if info == nil || info.base == nil && !info.cls.IsError() {
		l.internal(n, "super(…) outside the constructor of a subclass")
		return nil
	}
	call := skipParens(n.Expression())
	if info.base == nil || l.errorConstructor(info.base) {
		// The constructor of Error, directly or through implicit
		// constructors (see errorclasses.go).
		args, ok := l.errorArgs(call.Arguments(), call)
		if !ok {
			return nil
		}
		out := []ast.Stmt{at(l, &ast.ExprStmt{X: l.errorInit(info, args, false)}, n)}
		out = append(out, l.fieldInits(info)...)
		return append(out, l.parameterProperties(info)...)
	}
	sig, err := l.m.SignatureOf(l.c.ResolvedSignature(call))
	if err != nil {
		l.internal(n, "%v", err)
		return nil
	}
	v := l.callFuncValue(call, call.Expression(), call.Arguments(), func(*tsast.Node) value {
		return value{x: ident(info.base.init), rep: sig}
	})
	ce, ok := v.x.(*ast.CallExpr)
	if !ok {
		l.internal(n, "super(…) did not lower to a call")
		return nil
	}
	init := l.initCall(info.base, ce.Args)
	out := []ast.Stmt{at(l, &ast.ExprStmt{X: init}, n)}
	out = append(out, l.fieldInits(info)...)
	return append(out, l.parameterProperties(info)...)
}

// superValue lowers 'super' as the object of super.m(…) or super.x: this's
// part that is the base class's object, this.B, whose methods Go calls
// without dispatch.
func (l *lowerer) superValue(n *tsast.Node) value {
	info := l.classOfNode(n)
	if info == nil || info.base == nil || l.this == "" {
		l.internal(n, "'super' outside a subclass's constructor, method or accessor")
		return bad(typemap.Float64)
	}
	return value{x: &ast.SelectorExpr{X: ident(l.this), Sel: info.base.cls.TypeName().(*ast.Ident)}, rep: classRep(info.base), pure: true}
}

// classOfNode returns the class whose declaration contains n.
func (l *lowerer) classOfNode(n *tsast.Node) *classInfo {
	for p := n.Parent; p != nil; p = p.Parent {
		if p.Kind == tsast.KindClassDeclaration {
			return l.classes[l.c.SymbolAtLocation(p.Name())]
		}
	}
	return nil
}

// virtualSel returns the callee of a call of the Go method goName (of the
// member mem: a method, or an accessor's getter or setter) on recv, an
// object of the class info: recv.self.m or recv.self.(IC).m where a
// subclass of info overrides mem, or mem is abstract (see the top of this
// file), else recv.m. A receiver 'super' (recvNode) never dispatches.
func (l *lowerer) virtualSel(recv ast.Expr, recvNode *tsast.Node, info *classInfo, mem typemap.Member, goName string) ast.Expr {
	recv = operand(recv, precPrimary)
	if info == nil || !info.hier || mem.Static || mem.Private || skipParens(recvNode).Kind == tsast.KindSuperKeyword ||
		!mem.Abstract && !info.overridden(mem.Name) {
		return &ast.SelectorExpr{X: recv, Sel: ident(goName)}
	}
	intro := l.classInfos[mem.Owner]
	for intro != nil && intro.base != nil {
		if bm, ok := intro.base.cls.Member(mem.Name, false); ok && !bm.Private {
			intro = l.classInfos[bm.Owner]
			continue
		}
		break
	}
	if intro == nil || intro.iface == "" {
		l.internal(recvNode, "the member '%s' dispatches, but its class has no interface", mem.Name)
		return &ast.SelectorExpr{X: recv, Sel: ident(goName)}
	}
	var self ast.Expr = &ast.SelectorExpr{X: recv, Sel: ident(typemap.SelfField)}
	if intro.base != nil {
		self = &ast.TypeAssertExpr{X: self, Type: ident(intro.iface)}
	}
	return &ast.SelectorExpr{X: self, Sel: ident(goName)}
}

// classRecv lowers the receiver node of a member access on an object of the
// class info, converted to info's representation: the checker may type it
// more precisely than its Go value (a method returning this, called on a
// subclass, returns the base's *B).
func (l *lowerer) classRecv(node *tsast.Node, info *classInfo) value {
	v := l.expr(node)
	if skipParens(node).Kind == tsast.KindSuperKeyword || v.rep.Kind() != typemap.KindClass || v.rep.Class() == info.cls {
		return v
	}
	return l.convert(v, classRep(info), node)
}

// memberRecv lowers the receiver node of a property access: as classRecv
// does if the checker types it as an object of a class, else as it is.
func (l *lowerer) memberRecv(node *tsast.Node) value {
	if r, err := l.m.ValueOf(l.typeAt(node)); err == nil && r.Kind() == typemap.KindClass {
		if info := l.classInfos[r.Class()]; info != nil {
			return l.classRecv(node, info)
		}
	}
	return l.expr(node)
}

// instanceOfHierarchy lowers x instanceof C, where x is an object of a
// base class of C, which may be null or undefined: whether x's most-derived
// object is a C, asC(x.self) != nil.
func (l *lowerer) instanceOfHierarchy(v value, info *classInfo, node *tsast.Node) value {
	to := classRep(info)
	nilable := false
	switch {
	case v.rep.Kind() == typemap.KindNullish:
		// The present value, or nil.
		v = value{x: methodCall(v.x, "ValueOr", ident("nil")), rep: v.rep.Elem().OrAbsent(typemap.Undefined)}
		nilable = true
	case !v.rep.Absent().IsZero():
		nilable = true
	}
	conv := typemap.Downcast
	if nilable {
		conv = typemap.DowncastNullable
		to = to.OrAbsent(typemap.Undefined)
	}
	if v.rep.Kind() != typemap.KindClass || !info.cls.Inherits(v.rep.Class()) {
		l.internal(node, "'instanceof %s' on a value of representation %s", info.cls.Name(), v.rep.Describe())
		return bad(typemap.Bool)
	}
	return value{x: binary(conv.Apply(v.x, to), token.NEQ, ident("nil")), rep: typemap.Bool}
}

// presentClass returns the class of r, an object of a class or an
// rt.Nullish of one, or nil.
func presentClass(r typemap.Rep) *typemap.Class {
	if r.Kind() == typemap.KindNullish {
		r = r.Elem()
	}
	return r.Class()
}

// convertClass converts v to the representation to where an rt.Nullish is
// involved and the two are objects of different classes of one hierarchy
// (typemap.Convert handles objects of classes that may be null or
// undefined, but not as an rt.Nullish): through the class's representation
// on one side, or for two rt.Nullish values element by element with
// rt.MapNullish. It reports false for any other pair.
func (l *lowerer) convertClass(v value, to typemap.Rep, node *tsast.Node) (value, bool) {
	fc, tc := presentClass(v.rep), presentClass(to)
	if fc == nil || tc == nil || fc == tc || !fc.Inherits(tc) && !tc.Inherits(fc) {
		return value{}, false
	}
	switch {
	case v.rep.Kind() == typemap.KindNullish && to.Kind() == typemap.KindNullish:
		f := l.converter(v.rep.Elem(), to.Elem(), node)
		return value{x: rtCall("MapNullish", v.x, f), rep: to, pure: v.pure}, true
	case v.rep.Kind() == typemap.KindNullish:
		mid := typemap.ClassRep(fc).OrAbsent(to.Absent())
		return l.convert(l.convert(v, mid, node), to, node), true
	case to.Kind() == typemap.KindNullish:
		mid := typemap.ClassRep(tc).OrAbsent(v.rep.Absent())
		return l.convert(l.convert(v, mid, node), to, node), true
	}
	return value{}, false
}

// asClass returns r, an object of a class or an rt.Nullish of one, with the
// class c instead: the same absent values.
func asClass(r typemap.Rep, c *typemap.Class) typemap.Rep {
	if r.Kind() == typemap.KindNullish {
		return typemap.NullishOf(typemap.ClassRep(c))
	}
	return typemap.ClassRep(c).OrAbsent(r.Absent())
}
