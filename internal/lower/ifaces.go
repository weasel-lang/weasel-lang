package lower

import (
	"fmt"
	"go/ast"
	"go/token"
	"strconv"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/names"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Behavioural interfaces (WSL-A-0003 rule 1, WSL-T-0037).
//
// An interface (or type alias, or object type) that declares a method is a
// Go interface (typemap.Iface): a method per method signature, and a
// getter and (unless readonly) a setter per data property:
//
//	type Repo interface {
//		find(id float64) *User
//		get_size() float64
//		set_size(v float64)
//	}
//
// A value of the interface holds an object of a class or of an object
// literal:
//
//   - An object of a class C satisfies the interface structurally, as in
//     TypeScript, whether or not C says implements: its methods have the
//     interface's Go names and signatures (or the value is rejected, see
//     satisfies). A field that the interface reaches as a data property
//     gets a getter and a setter on the class that declares it
//     (synthAccessor); an accessor of the class is used as it is. The
//     interface value always holds the most-derived object: an object of
//     a class of a hierarchy goes in as x.self.(Repo) (an object of a base
//     class points into the subclass's struct), so that calls dispatch
//     through Go's own method lookup, and === (Go's == on interface
//     values: the same dynamic type and pointer) is identity.
//   - An object literal whose type is a behavioural interface (its
//     contextual type, or its own type if it has a method) lowers to a
//     struct of its own, synthesized per literal (litInfo): a field per
//     property, a method that calls the function a method property holds,
//     and getters and setters. Its methods are closures, which see the
//     variables around the literal; 'this' in them is rejected by the
//     validator.
//
// Through the interface, o.x calls o.get_x(), o.x = v and compound
// assignments call the getter and setter as for an accessor of a class
// (accessorAssign), o.m(…) calls the Go method, and o.f(…) for a property
// holding a function calls o.get_f()(…). x instanceof C tests the
// most-derived object (asC(x), or rt.InstanceOf), and Rule 0 converts it
// (typemap.IfaceToClass). console.log prints the object the value holds:
// its class or literal struct describes itself (rt.Object), and a method
// of a literal prints as [Function: m] (rt.Function).

// litInfo is the synthesized struct of an object literal whose type is a
// behavioural interface.
type litInfo struct {
	node  *tsast.Node
	iface *typemap.Iface
	// name is the struct's Go name, given before any code is lowered.
	name string
	// fields are the literal's properties, in the order written, then
	// the optional data properties of the interface that it leaves out.
	fields  []litField
	written int
	// ordered reports that the struct carries its objects' property order
	// (rt.Order): an optional property it leaves out may be assigned
	// later, and goes after the others.
	ordered bool
	// bad is the name of a property that the interface does not have, if
	// any: the literal is rejected.
	bad string
	// used reports that the literal was lowered.
	used bool
}

// litField is a field of a literal's struct: a property of the interface.
type litField struct {
	member typemap.IfaceMember
	goName string
	// prop is the literal's property, or nil for an optional property
	// that the literal leaves out.
	prop *tsast.Node
	// fnName and fnLength are the name and length of the function that a
	// method property holds, if fnKnown (see Checker.StaticFunctionName).
	fnName   string
	fnLength int
	fnKnown  bool
}

// holdsFunction reports whether the field holds a function: a method, or
// a property holding one (f: () => T).
func (f litField) holdsFunction() bool {
	return f.member.Method || f.member.Rep.Kind() == typemap.KindFunc
}

// printsFunction reports whether printing knows the function that the
// field f of the literal of info holds: a method's, or the initial one of
// a property that the program never assigns (see assignedThrough), whose
// name is known (Checker.StaticFunctionName), and for an optional property
// left out, none.
func (l *lowerer) printsFunction(info *litInfo, f litField) bool {
	if f.member.Method {
		return f.fnKnown
	}
	return !l.assignedThrough(f.member.Name, info.iface.Type()) && (f.prop == nil || f.fnKnown)
}

// synthAccessor is a getter or setter that the lowering adds to a class,
// through which a behavioural interface reaches a field.
type synthAccessor struct {
	goName string
	field  typemap.Field
	// rep is the interface's representation of the property.
	rep    typemap.Rep
	setter bool
	// absent reports the getter or setter of a property that the class
	// does not have (see absentMember).
	absent bool
}

// satKey is a class and an interface whose satisfaction is decided.
type satKey struct {
	cls   *typemap.Class
	iface *typemap.Iface
}

// presentIface returns the interface of r, a value of a behavioural
// interface or an rt.Nullish of one, or nil.
func presentIface(r typemap.Rep) *typemap.Iface {
	if r.Kind() == typemap.KindNullish {
		r = r.Elem()
	}
	return r.Iface()
}

// asIface returns r, a value that may be absent, with the interface i
// instead: the same absent values.
func asIface(r typemap.Rep, i *typemap.Iface) typemap.Rep {
	if r.Kind() == typemap.KindNullish {
		return typemap.NullishOf(typemap.IfaceRep(i))
	}
	return typemap.IfaceRep(i).OrAbsent(r.Absent())
}

// isIfaceType reports whether t is a behavioural interface, possibly with
// null or undefined.
func isIfaceType(c *tsc.Checker, t tsc.Type) bool {
	return typemap.IsBehavioural(c, c.NonNullableType(t))
}

// --- Object literals ---

// registerLit records the object literal n if its type is a behavioural
// interface (see literalRep), and names its struct. It runs before any
// code is lowered, so that no name declared later can hide the struct's.
func (l *lowerer) registerLit(n *tsast.Node) {
	r := l.literalRepOf(n)
	if r.Kind() != typemap.KindIface {
		return
	}
	i := r.Iface()
	info := &litInfo{node: n, iface: i, name: l.pkg.Fresh(i.GoName() + "Lit")}
	scope := names.NewScope(nil)
	for _, name := range []string{typemap.ObjectMethod, typemap.PropMethod, typemap.OrderMethod, typemap.OrderField} {
		scope.Reserve(name)
	}
	for _, m := range i.Members() {
		scope.Reserve(m.GoName)
		if m.SetGoName != "" {
			scope.Reserve(m.SetGoName)
		}
	}
	written := map[string]bool{}
	for _, p := range n.AsObjectLiteralExpression().Properties.Nodes {
		if p.Name() == nil || !tsast.IsIdentifier(p.Name()) {
			info.bad = "…"
			continue
		}
		name := p.Name().Text()
		m, ok := i.Member(name)
		if !ok || written[name] {
			info.bad = name
			continue
		}
		f := litField{member: m, goName: scope.Fresh(name), prop: p}
		if f.holdsFunction() {
			f.fnName, f.fnLength, f.fnKnown = l.c.StaticFunctionName(p)
		}
		info.fields = append(info.fields, f)
		written[name] = true
	}
	info.written = len(info.fields)
	for _, m := range i.Members() {
		if written[m.Name] || !m.Optional {
			continue
		}
		info.fields = append(info.fields, litField{member: m, goName: scope.Fresh(m.Name)})
		if m.SetGoName != "" {
			info.ordered = true
		}
	}
	if l.lits == nil {
		l.lits = map[*tsast.Node]*litInfo{}
	}
	l.lits[n] = info
	l.litOrder = append(l.litOrder, info)
}

// literalRepOf returns the representation of the object literal n as
// literalRep does, or the zero Rep, without reporting anything.
func (l *lowerer) literalRepOf(n *tsast.Node) typemap.Rep {
	if ctx := l.c.ContextualType(n); !ctx.IsZero() {
		if r, err := l.m.Of(ctx); err == nil {
			if p := present(r); p.Kind() == typemap.KindStruct || p.Kind() == typemap.KindIface || p.Kind() == typemap.KindDict {
				return p
			}
			if presentUnion(r) != nil {
				if m, ok := l.literalMember(n, ctx); ok {
					return m
				}
			}
		}
	}
	if r, err := l.m.Of(l.typeAt(n)); err == nil {
		return r
	}
	return typemap.Rep{}
}

// ifaceLiteral lowers the object literal of info: Repo(&RepoLit{…}), with
// the property values evaluated in the order written, as objectLiteral does
// for a data shape.
func (l *lowerer) ifaceLiteral(n *tsast.Node, info *litInfo) value {
	rep := typemap.IfaceRep(info.iface)
	if info.bad != "" {
		l.unsupported(n, "An object literal with the property '%s' where type '%s' is expected is not supported: the property is not a member of '%s', and weasel-ts builds the object as a Go struct that implements the expected interface's members only.", info.bad, l.c.TypeToString(info.iface.Type()), l.c.TypeToString(info.iface.Type()))
		return bad(rep)
	}
	info.used = true
	props := n.AsObjectLiteralExpression().Properties.Nodes
	nodes := make([]*tsast.Node, len(props))
	for i, p := range props {
		nodes[i] = propertyValueNode(p)
	}
	vals := l.operands(nodes, func(i int, e *tsast.Node) value {
		return l.propertyValue(props[i], e, info.fields[i].member.Rep)
	})
	lit := &ast.CompositeLit{Type: ident(info.name)}
	order := make([]typemap.Field, len(props))
	for i := range props {
		f := info.fields[i]
		lit.Elts = append(lit.Elts, &ast.KeyValueExpr{Key: ident(f.goName), Value: l.typed(vals[i], f.member.Rep, nodes[i])})
		order[i] = typemap.Field{Index: i}
	}
	if info.ordered {
		lit.Elts = append(lit.Elts, &ast.KeyValueExpr{Key: ident(typemap.OrderField), Value: literalOrder(order)})
	}
	x := &ast.CallExpr{Fun: info.iface.TypeName(), Args: []ast.Expr{&ast.UnaryExpr{Op: token.AND, X: lit}}}
	return value{x: x, rep: rep}
}

// propertyValueNode returns the node of the value of the object literal
// property p: the initializer of x: e, the name of a shorthand property
// (the variable it reads), and a method itself.
func propertyValueNode(p *tsast.Node) *tsast.Node {
	switch p.Kind {
	case tsast.KindShorthandPropertyAssignment:
		return p.Name()
	case tsast.KindMethodDeclaration:
		return p
	}
	return p.Initializer()
}

// propertyValue lowers the value e of the object literal property p (see
// propertyValueNode), converted to want, the representation of its field.
func (l *lowerer) propertyValue(p, e *tsast.Node, want typemap.Rep) value {
	var v value
	switch p.Kind {
	case tsast.KindShorthandPropertyAssignment:
		v = l.shorthand(p)
	case tsast.KindMethodDeclaration:
		v = l.methodValue(p, want)
	default:
		v = l.open(e)
	}
	return l.convert(v, want, e)
}

// methodValue lowers the method p of an object literal to a function
// literal: with want's signature where it fits (as an arrow function
// written for a function type, see arrowFunction), else its own. 'this'
// is not supported in it (the validator rejects it).
func (l *lowerer) methodValue(p *tsast.Node, want typemap.Rep) value {
	sig := l.signature(p)
	if want.Kind() == typemap.KindFunc && fitsAs(sig, want) {
		sig = want
	}
	outerThis := l.this
	l.this = ""
	defer func() { l.this = outerThis }()
	typ, body := l.functionAs(p, sig)
	return value{x: &ast.FuncLit{Type: typ, Body: body}, rep: sig}
}

// litDecls returns the declarations of the structs of the object literals
// that were lowered (see the top of this file), with their methods and,
// for those the program may print, the description that printing reads.
//
//	type RepoLit struct { items *rt.Array[float64]; find func(float64) float64 }
//	func (o *RepoLit) find(p0 float64) float64 { return o.find_2(p0) }
//	func (o *RepoLit) get_items() *rt.Array[float64] { return o.items }
//	func (o *RepoLit) set_items(v *rt.Array[float64]) { o.items = v }
func (l *lowerer) litDecls() []ast.Decl {
	var out []ast.Decl
	recv := func(info *litInfo) *ast.FieldList {
		return &ast.FieldList{List: []*ast.Field{{Names: []*ast.Ident{ident("o")}, Type: &ast.StarExpr{X: ident(info.name)}}}}
	}
	self := func(name string) ast.Expr { return &ast.SelectorExpr{X: ident("o"), Sel: ident(name)} }
	for _, info := range l.litOrder {
		if !info.used {
			continue
		}
		st := &ast.StructType{Fields: &ast.FieldList{}}
		for _, f := range info.fields {
			st.Fields.List = append(st.Fields.List, &ast.Field{Names: []*ast.Ident{ident(f.goName)}, Type: l.goType(f.member.Rep, info.node)})
		}
		if info.ordered {
			st.Fields.List = append(st.Fields.List, &ast.Field{Names: []*ast.Ident{ident(typemap.OrderField)}, Type: rtSel("Order")})
		}
		out = append(out, at(l, &ast.GenDecl{Tok: token.TYPE, Specs: []ast.Spec{&ast.TypeSpec{Name: ident(info.name), Type: st}}}, info.node))
		for idx, f := range info.fields {
			m := f.member
			if m.Method {
				// func (o *S) m(p0 T0, …) R { return o.m_2(p0, …) }
				typ := l.goType(m.Rep, info.node).(*ast.FuncType)
				call := &ast.CallExpr{Fun: self(f.goName)}
				for i, field := range typ.Params.List {
					p := "p" + strconv.Itoa(i)
					field.Names = []*ast.Ident{ident(p)}
					call.Args = append(call.Args, ident(p))
				}
				var body ast.Stmt = &ast.ExprStmt{X: call}
				if m.Rep.Result().HasGoType() {
					body = &ast.ReturnStmt{Results: []ast.Expr{call}}
				}
				out = append(out, &ast.FuncDecl{Recv: recv(info), Name: ident(m.GoName), Type: typ, Body: &ast.BlockStmt{List: []ast.Stmt{body}}})
				continue
			}
			get := &ast.FuncType{Params: &ast.FieldList{}, Results: &ast.FieldList{List: []*ast.Field{{Type: l.goType(m.Rep, info.node)}}}}
			out = append(out, &ast.FuncDecl{Recv: recv(info), Name: ident(m.GoName), Type: get,
				Body: &ast.BlockStmt{List: []ast.Stmt{&ast.ReturnStmt{Results: []ast.Expr{self(f.goName)}}}}})
			if m.SetGoName == "" {
				continue
			}
			set := &ast.FuncType{Params: &ast.FieldList{List: []*ast.Field{{Names: []*ast.Ident{ident("v")}, Type: l.goType(m.Rep, info.node)}}}}
			body := []ast.Stmt{assignStmt(self(f.goName), token.ASSIGN, ident("v"))}
			if info.ordered && m.Optional {
				body = append(body, orderAdd(ident("o"), typemap.Field{Index: idx}))
			}
			out = append(out, &ast.FuncDecl{Recv: recv(info), Name: ident(m.SetGoName), Type: set, Body: &ast.BlockStmt{List: body}})
		}
		if l.objs.printedLits[info] {
			out = append(out, l.litPrintDecls(info)...)
		}
	}
	return out
}

// litPrintDecls returns the description of the objects of the literal of
// info for printing (see objectDecls): its properties, in the order
// written (and the left-out optional ones after them), with a method, or a
// property holding a function, as the function value it holds
// (rt.Function), whose name and length are known (see printsFunction; the
// validator rejects printing one whose are not), and a left-out optional
// property holding a function, which nothing assigns, as missing.
func (l *lowerer) litPrintDecls(info *litInfo) []ast.Decl {
	fields := make([]typemap.Field, len(info.fields))
	values := map[int]ast.Expr{}
	for i, f := range info.fields {
		fields[i] = typemap.Field{Name: f.member.Name, GoName: f.goName, Rep: f.member.Rep, Optional: f.member.Optional, Index: i}
		if f.holdsFunction() {
			if !l.printsFunction(info, f) {
				l.internal(info.node, "printing the function of '%s', whose name is not known", f.member.Name)
			}
			if f.prop == nil {
				values[i] = ident("nil")
				continue
			}
			values[i] = &ast.CompositeLit{Type: rtSel("Function"), Elts: []ast.Expr{
				&ast.KeyValueExpr{Key: ident("Name"), Value: quote(f.fnName)},
				&ast.KeyValueExpr{Key: ident("Length"), Value: intLit(int64(f.fnLength))},
			}}
		}
	}
	var extra []ast.Expr
	if info.ordered {
		extra = append(extra, &ast.KeyValueExpr{Key: ident("Ordered"), Value: ident("true")})
	}
	return l.objectDeclsWith(info.name, "", fields, extra, info.ordered, values)
}

// implementers returns the classes and object literals whose objects a
// value of the interface i may hold: every class whose objects TypeScript
// lets be assigned to i, and every object literal whose type it lets be.
// That is more than flows into i, but never less, since every value that
// does has such a type (a value of a class's subclass has a type assignable
// to the class's).
func (l *lowerer) implementers(i *typemap.Iface) ([]*classInfo, []*litInfo) {
	var classes []*classInfo
	for _, info := range l.classOrder {
		if l.c.IsTypeAssignableTo(l.c.DeclaredTypeOfSymbol(info.cls.Symbol()), i.Type()) {
			classes = append(classes, info)
		}
	}
	var lits []*litInfo
	for _, lit := range l.litOrder {
		if lit.iface == i || l.c.IsTypeAssignableTo(lit.iface.Type(), i.Type()) {
			lits = append(lits, lit)
		}
	}
	return classes, lits
}

// --- Classes ---

// satisfies reports whether an object of the class cls can be a value of
// the interface i, and reports at node why not if it cannot: every member
// of i must be a member of cls (or of a base class) that Go can reach with
// i's Go name and signature (see satisfaction). The answer is decided once
// per class and interface.
func (l *lowerer) satisfies(cls *typemap.Class, i *typemap.Iface, node *tsast.Node) bool {
	if l.satisfied == nil {
		l.satisfied = map[satKey]string{}
	}
	key := satKey{cls, i}
	why, done := l.satisfied[key]
	if !done {
		why = l.satisfaction(cls, i)
		l.satisfied[key] = why
	}
	if why != "" {
		l.unsupported(node, "An object of the class '%s' where type '%s' is expected is not supported yet: %s", cls.Name(), l.c.TypeToString(i.Type()), why)
		return false
	}
	return true
}

// satisfaction returns why an object of the class cls cannot be a value of
// the interface i, or "". A method of i must be a method of cls with the
// same Go name and representation (an override has those of the method it
// overrides, so the subclasses' objects satisfy i too); a data property a
// field (which gets a getter and setter, see fieldAccessor) or an accessor
// with i's Go names and representation, with a setter where i lets the
// property be assigned.
func (l *lowerer) satisfaction(cls *typemap.Class, i *typemap.Iface) string {
	for _, im := range i.Members() {
		mem, ok := cls.Member(im.Name, false)
		if !ok && !im.Method && im.Optional {
			if why := l.absentMember(cls, im); why != "" {
				return why
			}
			continue
		}
		if !ok || mem.Private {
			return fmt.Sprintf("the class has no member '%s' of its own that weasel-ts can reach through the interface (a member that an object of a class has from the standard library, such as an error's 'message', is not one).", im.Name)
		}
		collision := fmt.Sprintf("the Go name of the member '%s' differs between the class and the interface, because another member of one of them takes the name ('%s') that the other gives it. Rename one of the members.", im.Name, im.GoName)
		switch {
		case im.Method && mem.Kind == tsc.MemberMethod:
			if mem.GoName != im.GoName {
				return collision
			}
			if !mem.Rep.Fits(im.Rep) {
				return fmt.Sprintf("its method '%s' has another signature in Go (%s) than the interface's (%s): give it the same parameters and result type as the interface's method, as weasel-ts does not adapt one to the other yet.", im.Name, mem.Rep.Describe(), im.Rep.Describe())
			}
		case im.Method:
			return fmt.Sprintf("'%s' is a field or accessor of the class, where the interface declares a method: declare it as a method in the class, or as a property holding a function in the interface, as in '%s: (…) => …'.", im.Name, im.Name)
		case mem.Kind == tsc.MemberMethod:
			return fmt.Sprintf("'%s' is a method of the class, where the interface declares a property: reading the property through the interface would read the method without calling it, which weasel-ts does not support (WSL-I-0005 decision D). Declare '%s' as a method in the interface, as in '%s(…): …', or as a field holding an arrow function in the class.", im.Name, im.Name, im.Name)
		case mem.Kind == tsc.MemberField:
			if why := l.fieldAccessor(mem, im.GoName, im.Rep, false); why != "" {
				return why
			}
			if im.SetGoName != "" {
				if why := l.fieldAccessor(mem, im.SetGoName, im.Rep, true); why != "" {
					return why
				}
			}
		case mem.IsAccessor():
			switch {
			case !mem.HasGet:
				return fmt.Sprintf("its accessor '%s' has a setter but no getter, so reading the property through the interface would give undefined.", im.Name)
			case mem.GoName != im.GoName:
				return collision
			case !mem.Rep.Fits(im.Rep) || im.SetGoName != "" && !mem.Rep.Equal(im.Rep):
				return fmt.Sprintf("its accessor '%s' has another type in Go (%s) than the interface's property (%s): give them the same type.", im.Name, mem.Rep.Describe(), im.Rep.Describe())
			case im.SetGoName != "" && !mem.HasSet:
				return fmt.Sprintf("its accessor '%s' has a getter but no setter, where the interface lets the property be assigned (JavaScript would throw a TypeError). Declare the property readonly in the interface, or give the accessor a setter.", im.Name)
			case im.SetGoName != "" && mem.SetGoName != im.SetGoName:
				return collision
			}
		}
	}
	return ""
}

// fieldAccessor makes sure that the class that declares the field mem has
// the getter (or, with setter, the setter) goName through which an
// interface reaches the field as a property of representation rep, adding
// it (synthAccessor) if it has none, and returns why it cannot, or "". The
// name must be free in that class and in every class below it, which
// inherit the method.
func (l *lowerer) fieldAccessor(mem typemap.Member, goName string, rep typemap.Rep, setter bool) string {
	owner := l.classInfos[mem.Owner]
	if owner == nil {
		return fmt.Sprintf("the class of its field '%s' is not known.", mem.Name)
	}
	from, to := mem.Rep, rep
	if setter {
		from, to = rep, mem.Rep
	}
	if _, ok := typemap.Convert(from, to); !ok {
		return fmt.Sprintf("its field '%s' has another type in Go (%s) than the interface's property (%s), which weasel-ts does not convert: give them the same type.", mem.Name, mem.Rep.Describe(), rep.Describe())
	}
	for _, s := range owner.synth {
		if s.goName != goName {
			continue
		}
		if s.field.Name == mem.Name && s.rep.Like(rep) && s.setter == setter {
			return ""
		}
		return fmt.Sprintf("two interfaces reach its field '%s' with different types (in Go), or another field with the same Go name ('%s'), which weasel-ts does not support yet: give the interfaces' properties the same type.", mem.Name, goName)
	}
	taken := owner.cls.NameTaken(goName)
	for _, d := range owner.below() {
		taken = taken || d.cls.NameTaken(goName)
	}
	if taken {
		return fmt.Sprintf("weasel-ts reaches its field '%s' through a Go method named '%s', which a member of the class (or of a class that extends it) takes. Rename that member.", mem.Name, goName)
	}
	owner.cls.ReserveName(goName)
	owner.synth = append(owner.synth, synthAccessor{goName: goName, field: owner.cls.Fields()[mem.Field], rep: rep, setter: setter})
	return ""
}

// absentMember makes sure that the class cls has a getter (and setter) for
// the optional data property im of an interface, which cls does not have:
// the getter gives undefined, as reading the missing property does in
// JavaScript. It returns why it cannot, or "": where a class that extends
// cls declares the member (its objects have the property, which the
// getter would hide), or where the program assigns a property of that name
// through an interface (which in JavaScript would add the property to the
// object). So the setter, which Go's interface requires, is never called.
func (l *lowerer) absentMember(cls *typemap.Class, im typemap.IfaceMember) string {
	info := l.classInfos[cls]
	if info == nil {
		return fmt.Sprintf("the class has no member '%s'.", im.Name)
	}
	for _, d := range info.below() {
		if _, ok := d.cls.OwnMember(im.Name, false); ok {
			return fmt.Sprintf("the class has no member '%s', which the class '%s' that extends it declares: an object of the class may have the property or not, which weasel-ts does not tell apart yet. Declare '%s' in the class itself.", im.Name, d.cls.Name(), im.Name)
		}
	}
	if l.assignedThrough(im.Name, l.c.DeclaredTypeOfSymbol(cls.Symbol())) {
		return fmt.Sprintf("the class has no member '%s', and the program assigns a property '%s' through a behavioural interface, which would add the property to the object (JavaScript adds properties to any object), which weasel-ts does not support. Declare '%s' in the class.", im.Name, im.Name, im.Name)
	}
	add := func(goName string, setter bool) string {
		for _, s := range info.synth {
			if s.goName == goName {
				if s.absent && s.rep.Like(im.Rep) && s.setter == setter {
					return ""
				}
				return fmt.Sprintf("two interfaces reach its missing property '%s' with different types (in Go), which weasel-ts does not support yet.", im.Name)
			}
		}
		taken := info.cls.NameTaken(goName)
		for _, d := range info.below() {
			taken = taken || d.cls.NameTaken(goName)
		}
		if taken {
			return fmt.Sprintf("weasel-ts reaches the missing property '%s' through a Go method named '%s', which a member of the class (or of a class that extends it) takes. Rename that member.", im.Name, goName)
		}
		info.cls.ReserveName(goName)
		info.synth = append(info.synth, synthAccessor{goName: goName, field: typemap.Field{Name: im.Name}, rep: im.Rep, setter: setter, absent: true})
		return ""
	}
	if why := add(im.GoName, false); why != "" {
		return why
	}
	if im.SetGoName != "" {
		return add(im.SetGoName, true)
	}
	return ""
}

// assignedThrough reports whether the program assigns the property name
// (i.x = v, i.x += v, i.x++) through a value of a behavioural interface
// that may hold an object of type t: one that TypeScript lets t be
// assigned to.
func (l *lowerer) assignedThrough(name string, t tsc.Type) bool {
	if l.ifaceWritten == nil {
		l.ifaceWritten = map[string][]tsc.Type{}
		walk(l.file.AsNode(), func(n *tsast.Node) {
			if n.Kind != tsast.KindPropertyAccessExpression || !tsast.IsIdentifier(n.Name()) {
				return
			}
			if write, _ := writeKind(n); write {
				if recv := l.c.NonNullableType(l.c.TypeAtLocation(n.Expression())); typemap.IsBehavioural(l.c, recv) {
					l.ifaceWritten[n.Name().Text()] = append(l.ifaceWritten[n.Name().Text()], recv)
				}
			}
		})
	}
	for _, recv := range l.ifaceWritten[name] {
		if l.c.IsTypeAssignableTo(t, recv) {
			return true
		}
	}
	return false
}

// synthDecls returns the getters and setters that fieldAccessor and
// absentMember added to the classes:
//
//	func (this *C) get_x() float64 { return this.x }
//	func (this *C) set_x(v rt.Opt[float64]) { this.x = v.Value() }
func (l *lowerer) synthDecls() []ast.Decl {
	var out []ast.Decl
	for _, info := range l.classOrder {
		for _, s := range info.synth {
			recv := &ast.FieldList{List: []*ast.Field{{Names: []*ast.Ident{ident(thisName)}, Type: &ast.StarExpr{X: info.cls.TypeName()}}}}
			field := &ast.SelectorExpr{X: ident(thisName), Sel: ident(s.field.GoName)}
			var d *ast.FuncDecl
			switch {
			case s.absent && s.setter:
				d = &ast.FuncDecl{Recv: recv, Name: ident(s.goName),
					Type: &ast.FuncType{Params: &ast.FieldList{List: []*ast.Field{{Names: []*ast.Ident{ident("_")}, Type: l.goType(s.rep, info.decl)}}}},
					Body: &ast.BlockStmt{List: []ast.Stmt{&ast.ExprStmt{X: &ast.CallExpr{Fun: ident("panic"), Args: []ast.Expr{strLit("unreachable")}}}}}}
			case s.absent:
				d = &ast.FuncDecl{Recv: recv, Name: ident(s.goName),
					Type: &ast.FuncType{Params: &ast.FieldList{}, Results: &ast.FieldList{List: []*ast.Field{{Type: l.goType(s.rep, info.decl)}}}},
					Body: &ast.BlockStmt{List: []ast.Stmt{&ast.ReturnStmt{Results: []ast.Expr{undefinedOf(s.rep)}}}}}
			case s.setter:
				conv, _ := typemap.Convert(s.rep, s.field.Rep)
				d = &ast.FuncDecl{Recv: recv, Name: ident(s.goName),
					Type: &ast.FuncType{Params: &ast.FieldList{List: []*ast.Field{{Names: []*ast.Ident{ident("v")}, Type: l.goType(s.rep, info.decl)}}}},
					Body: &ast.BlockStmt{List: []ast.Stmt{assignStmt(field, token.ASSIGN, conv.Apply(ident("v"), s.field.Rep))}}}
			default:
				conv, _ := typemap.Convert(s.field.Rep, s.rep)
				d = &ast.FuncDecl{Recv: recv, Name: ident(s.goName),
					Type: &ast.FuncType{Params: &ast.FieldList{}, Results: &ast.FieldList{List: []*ast.Field{{Type: l.goType(s.rep, info.decl)}}}},
					Body: &ast.BlockStmt{List: []ast.Stmt{&ast.ReturnStmt{Results: []ast.Expr{conv.Apply(field, s.rep)}}}}}
			}
			out = append(out, at(l, d, info.decl))
		}
	}
	return out
}

// --- Conversions ---

// convertIface converts v to the representation to where a behavioural
// interface is involved and typemap.Convert has no conversion: an object
// of a class into a value of an interface (the most-derived object, see the
// top of this file), and values that may be null and undefined (an
// rt.Nullish) of an interface into an interface or a class, and between
// interfaces one of which implements the other. It reports false for any
// other pair.
func (l *lowerer) convertIface(v value, to typemap.Rep, node *tsast.Node) (value, bool) {
	ti, fi, fc := presentIface(to), presentIface(v.rep), presentClass(v.rep)
	switch {
	case ti != nil && fc != nil:
		if !l.satisfies(fc, ti, node) {
			return bad(to), true
		}
		switch {
		case v.rep.Kind() == typemap.KindNullish && to.Kind() == typemap.KindNullish:
			f := l.converter(v.rep.Elem(), to.Elem(), node)
			return value{x: rtCall("MapNullish", v.x, f), rep: to, pure: v.pure}, true
		case v.rep.Kind() == typemap.KindNullish:
			mid := typemap.ClassRep(fc).OrAbsent(to.Absent())
			conv, ok := typemap.Convert(v.rep, mid)
			if !ok {
				return value{}, false
			}
			v = value{x: conv.Apply(v.x, mid), rep: mid, pure: v.pure}
		}
		var x ast.Expr
		if !v.rep.Absent().IsZero() && (to.Kind() == typemap.KindNullish || !to.Absent().IsZero()) {
			// func() I { if o := x; o != nil { return o.self.(I) }; return nil }()
			o := ident("o")
			x = iife(ti.TypeName(),
				&ast.IfStmt{
					Init: assignStmt(ident("o"), token.DEFINE, v.x),
					Cond: binary(o, token.NEQ, ident("nil")),
					Body: &ast.BlockStmt{List: []ast.Stmt{&ast.ReturnStmt{Results: []ast.Expr{l.classToIface(ident("o"), fc, ti)}}}},
				},
				&ast.ReturnStmt{Results: []ast.Expr{ident("nil")}})
		} else {
			x = l.classToIface(v.x, fc, ti)
		}
		return l.convert(value{x: x, rep: typemap.IfaceRep(ti).OrAbsent(v.rep.Absent()), pure: v.pure}, to, node), true
	case fi != nil && ti != nil && fi != ti && fi.Implements(ti):
		// The same Go value, as a value of the other interface.
		switch {
		case v.rep.Kind() == typemap.KindNullish && to.Kind() == typemap.KindNullish:
			return value{x: rtCall("MapNullish", v.x, l.converter(v.rep.Elem(), to.Elem(), node)), rep: to, pure: v.pure}, true
		case v.rep.Kind() == typemap.KindNullish:
			return l.convert(v, typemap.NullishOf(typemap.IfaceRep(ti)), node), true
		}
		return l.convert(value{x: v.x, rep: asIface(v.rep, ti), pure: v.pure}, to, node), true
	case fi != nil && presentClass(to) != nil && v.rep.Kind() == typemap.KindNullish:
		// Rule 0: an I | null | undefined narrowed to a class.
		mid := typemap.IfaceRep(fi).OrAbsent(typemap.Undefined)
		if to.Kind() != typemap.KindNullish {
			if a := to.Absent(); !a.IsZero() {
				mid = typemap.IfaceRep(fi).OrAbsent(a)
			}
			conv, ok := typemap.Convert(v.rep, mid)
			if !ok {
				return value{}, false
			}
			return l.convert(value{x: conv.Apply(v.x, mid), rep: mid, pure: v.pure}, to, node), true
		}
	}
	return value{}, false
}

// classToIface returns x, a present object of the class cls, as a value of
// the interface i: its most-derived object, x.self.(I), in a hierarchy, and
// I(x) for a class without one.
func (l *lowerer) classToIface(x ast.Expr, cls *typemap.Class, i *typemap.Iface) ast.Expr {
	if info := l.classInfos[cls]; info != nil && info.hier {
		self := &ast.SelectorExpr{X: operand(x, precPrimary), Sel: ident(typemap.SelfField)}
		return &ast.TypeAssertExpr{X: self, Type: i.TypeName()}
	}
	return &ast.CallExpr{Fun: i.TypeName(), Args: []ast.Expr{x}}
}

// --- Members ---

// ifaceMember returns the interface and the member of the property access
// n, if its object is a value of a behavioural interface.
func (l *lowerer) ifaceMember(n *tsast.Node) (*typemap.Iface, typemap.IfaceMember, bool) {
	if n.Kind != tsast.KindPropertyAccessExpression || !tsast.IsIdentifier(n.Name()) {
		return nil, typemap.IfaceMember{}, false
	}
	r, err := l.m.ValueOf(l.typeAt(n.Expression()))
	if err != nil {
		return nil, typemap.IfaceMember{}, false
	}
	i := presentIface(r)
	if i == nil {
		return nil, typemap.IfaceMember{}, false
	}
	m, ok := i.Member(n.Name().Text())
	if !ok {
		l.internal(n, "the interface %s has no member '%s'", i.GoName(), n.Name().Text())
		return nil, typemap.IfaceMember{}, false
	}
	return i, m, true
}

// ifaceRecv lowers the object node of a member access on a value of the
// interface i.
func (l *lowerer) ifaceRecv(node *tsast.Node, i *typemap.Iface) value {
	v := l.expr(node)
	if fi := presentIface(v.rep); fi != nil && fi != i && v.rep.Kind() != typemap.KindNullish {
		return l.convert(v, typemap.IfaceRep(i).OrAbsent(v.rep.Absent()), node)
	}
	return v
}

// ifaceProperty lowers the property access n if it reads a data property
// of a value of a behavioural interface: o.get_x(), converted to the type
// the checker gives the read (Rule 0).
func (l *lowerer) ifaceProperty(n *tsast.Node) (value, bool) {
	i, m, ok := l.ifaceMember(n)
	if !ok {
		return value{}, false
	}
	if m.Method {
		l.internal(n, "reading the method '%s' without calling it", m.Name)
		return bad(m.Rep), true
	}
	recv := l.ifaceRecv(n.Expression(), i)
	get := &ast.CallExpr{Fun: &ast.SelectorExpr{X: operand(recv.x, precPrimary), Sel: ident(m.GoName)}}
	return l.narrowRead(n, get, m.Rep, false), true
}

// ifaceCall lowers the call n if its callee is a method of a value of a
// behavioural interface (o.m(…)): a call of the Go method, with the
// arguments as for a function call. A property holding a function is a
// function value (see ifaceProperty).
func (l *lowerer) ifaceCall(n, callee *tsast.Node, args []*tsast.Node) (value, bool) {
	i, m, ok := l.ifaceMember(callee)
	if !ok || !m.Method {
		return value{}, false
	}
	return l.callFuncValue(n, callee, args, func(e *tsast.Node) value {
		recv := l.ifaceRecv(skipParens(e).Expression(), i)
		return value{x: &ast.SelectorExpr{X: operand(recv.x, precPrimary), Sel: ident(m.GoName)}, rep: m.Rep, pure: recv.pure}
	}), true
}

// ifaceAccessor returns the accessor of the property access n if it is a
// data property of a value of a behavioural interface: its getter and
// setter.
func (l *lowerer) ifaceAccessor(n *tsast.Node) (accessor, bool) {
	i, m, ok := l.ifaceMember(n)
	if !ok || m.Method {
		return accessor{}, false
	}
	sel := func(name string) func(ast.Expr, *tsast.Node) ast.Expr {
		return func(obj ast.Expr, _ *tsast.Node) ast.Expr {
			return &ast.SelectorExpr{X: operand(obj, precPrimary), Sel: ident(name)}
		}
	}
	if m.SetGoName == "" {
		l.internal(n, "assigning the readonly property '%s'", m.Name)
	}
	return accessor{
		rep:  m.Rep,
		recv: func(node *tsast.Node) value { return l.ifaceRecv(node, i) },
		get:  sel(m.GoName),
		set:  sel(m.SetGoName),
	}, true
}

// instanceOfIface lowers x instanceof C where x, v, is a value of a
// behavioural interface (which may be null or undefined): whether its
// object, the most-derived one, is an object of C or of a subclass.
func (l *lowerer) instanceOfIface(v value, info *classInfo) value {
	x := v.x
	if v.rep.Kind() == typemap.KindNullish {
		x = methodCall(x, "ValueOr", ident("nil"))
	}
	if info.hier {
		return value{x: binary(&ast.CallExpr{Fun: ident(info.cls.CastName()), Args: []ast.Expr{x}}, token.NEQ, ident("nil")), rep: typemap.Bool}
	}
	return value{x: &ast.CallExpr{Fun: &ast.IndexExpr{X: rtSel("InstanceOf"), Index: &ast.StarExpr{X: info.cls.TypeName()}}, Args: []ast.Expr{x}}, rep: typemap.Bool}
}
