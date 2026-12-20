package lower

import (
	"go/ast"
	"go/token"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/names"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Classes (WSL-A-0003 Classes, WSL-I-0005 decisions D and F, WSL-T-0034).
//
// A class C, declared at the top level of the file, is the Go struct C (see
// typemap.Class), always used as *C, with:
//
//	type C struct { x float64; a float64; p float64 }       the instance fields
//	func NewC(x float64, z_ rt.Opt[float64]) (this *C)       the constructor
//	func (this *C) m(k float64) float64 { … }                a method
//	func (this *C) get_size() float64 { … }                  a getter
//	func (this *C) set_size(v float64) { … }                 a setter
//	var C_count float64                                      a static field
//	func C_make() *C { … }                                   a static method
//
// Construction follows JavaScript (with useDefineForClassFields, as tsc
// emits a class for ES2022 and later): new C(…) evaluates its arguments,
// then the constructor allocates the object, runs the field initializers
// in definition order, applies the parameters' default values, assigns the
// parameter properties (tsc assigns them at the top of the constructor's
// body), and runs the body. A field without an initializer holds its Go
// zero value until it is assigned, where JavaScript holds undefined; the
// validator makes sure no code sees the difference (see subset's
// unsafeThis). A return in the constructor's body returns the object: the
// Go function's result is named this, and the body lowers as one without a
// result.
//
// Methods, getters and setters are Go methods on *C whose receiver is
// named this; 'this' in them, and in the arrow functions inside them, is
// that receiver. o.m(…) calls o.m, o.size calls o.get_size(), and
// o.size = v, o.size += v and o.size++ call the getter and the setter in
// JavaScript's order, with o evaluated once (see accessors). Reading a
// method without calling it is rejected (decision D).
//
// Static fields are package-level variables, assigned where the class
// declaration is evaluated, in order with the other top-level statements;
// static methods are package-level functions. A static member is reached as
// C.x and called as C.m(…).
//
// A class declaration has a temporal dead zone: JavaScript throws a
// ReferenceError where code that runs before the declaration has been
// evaluated uses the class. tsc reports such a use in top-level code, but
// not in a function that is called before the declaration. So a class that
// is used inside a function outside its own body gets a flag, set where
// the declaration is evaluated (after its static fields), and those uses
// check it (rt.TDZ, a trap, as for a switch's variables).

// classInfo is what lowering needs to know about a class declaration.
type classInfo struct {
	cls  *typemap.Class
	decl *tsast.Node
	// tdz is the Go name of the class's initialization flag, or "" if no
	// use needs it (see the top of this file).
	tdz string
	// The class's place in its hierarchy (see hierarchy.go): the class it
	// extends, the classes that extend it, in source order, and whether it
	// is in a hierarchy at all (it extends a class, is extended, or is
	// abstract).
	base     *classInfo
	children []*classInfo
	hier     bool
	// init is the Go name of the function that initializes an object of
	// a class that has subclasses (initC), which its constructor and the
	// subclasses' super(…) call; "" for other classes.
	init string
	// iface is the Go name of the interface of the hierarchy (at its root)
	// or of the methods and accessors that the class introduces and a
	// subclass overrides (elsewhere), or ""; virtual lists those members.
	iface   string
	virtual []typemap.Member
	// synth holds the getters and setters through which behavioural
	// interfaces reach the class's fields (see ifaces.go).
	synth []synthAccessor
}

// thisName is the Go name of 'this' in a constructor, method or accessor.
// It is reserved in the package scope, so that no other name takes it.
const thisName = "this"

// registerClasses maps the instance type of every class declaration of the
// file, in source order, before anything else is mapped, so that each
// class's Go name is its own where it can be (see Mapper.NameShapes).
func (l *lowerer) registerClasses() {
	l.classes = map[tsc.Symbol]*classInfo{}
	l.classInfos = map[*typemap.Class]*classInfo{}
	l.pkg.Reserve(thisName)
	for _, s := range l.file.Statements.Nodes {
		if s.Kind != tsast.KindClassDeclaration {
			continue
		}
		sym := l.c.SymbolAtLocation(s.Name())
		r, err := l.m.Of(l.c.DeclaredTypeOfSymbol(sym))
		if err != nil || r.Kind() != typemap.KindClass {
			l.internal(s, "the class '%s' has no representation: %v", sym.Name(), err)
			continue
		}
		r.Class().Decl = s
		info := &classInfo{cls: r.Class(), decl: s}
		l.classes[sym], l.classInfos[info.cls] = info, info
		l.classOrder = append(l.classOrder, info)
	}
	l.linkClasses()
}

// decideClassTDZ gives each class that is used inside a function outside
// its own declaration an initialization flag, and records those uses
// (tdzRefs). Uses in top-level code, and in the class's static field
// initializers, which run as the declaration is evaluated, need none: tsc
// reports those that come before the declaration.
func (l *lowerer) decideClassTDZ() {
	l.tdzRefs = map[*tsast.Node]bool{}
	walk(l.file.AsNode(), func(n *tsast.Node) {
		if !tsast.IsIdentifier(n) || tsast.IsDeclarationName(n) {
			return
		}
		info := l.classes[l.c.SymbolAtLocation(n)]
		if info == nil || !isClassValueUse(n) || !inDeferredCode(n, info.decl) {
			return
		}
		if info.tdz == "" {
			info.tdz = l.pkg.Fresh(info.cls.GoName() + "_init")
		}
		l.tdzRefs[n] = true
	})
}

// isClassValueUse reports whether the identifier n of a class is used as a
// value: the callee of new, the right operand of instanceof, or the object
// of a static member.
func isClassValueUse(n *tsast.Node) bool {
	p, c := n.Parent, n
	for p != nil && p.Kind == tsast.KindParenthesizedExpression {
		p, c = p.Parent, p
	}
	switch {
	case p == nil:
		return false
	case p.Kind == tsast.KindNewExpression:
		return p.Expression() == c
	case p.Kind == tsast.KindBinaryExpression:
		return p.AsBinaryExpression().Right == c
	case p.Kind == tsast.KindPropertyAccessExpression:
		return p.Expression() == c
	}
	return false
}

// inDeferredCode reports whether n is inside a function, method,
// constructor, accessor or instance field initializer that is not part of
// the class declaration decl: code that may run at any time.
func inDeferredCode(n, decl *tsast.Node) bool {
	deferred := false
	for p := n.Parent; p != nil; p = p.Parent {
		if p == decl {
			return false
		}
		switch p.Kind {
		case tsast.KindFunctionDeclaration, tsast.KindArrowFunction, tsast.KindMethodDeclaration,
			tsast.KindConstructor, tsast.KindGetAccessor, tsast.KindSetAccessor:
			deferred = true
		case tsast.KindPropertyDeclaration:
			if !tsast.HasStaticModifier(p) {
				deferred = true
			}
		}
	}
	return deferred
}

// classOfIdent returns the class that the identifier n refers to, if it is
// one of the program's classes.
func (l *lowerer) classOfIdent(n *tsast.Node) (*classInfo, bool) {
	n = skipParens(n)
	if !tsast.IsIdentifier(n) {
		return nil, false
	}
	info := l.classes[l.c.SymbolAtLocation(n)]
	return info, info != nil
}

// classTDZ wraps x, a use of the class info through its identifier ref, in
// the check of the class's initialization flag, if the use needs it.
func (l *lowerer) classTDZ(x ast.Expr, info *classInfo, ref *tsast.Node) ast.Expr {
	if !l.tdzRefs[skipParens(ref)] {
		return x
	}
	return rtCall("TDZ", x, ident(info.tdz), quote(info.cls.Name()))
}

// classTDZStmt returns the statement that checks the class's
// initialization flag for the use ref, or nil if it needs no check.
func (l *lowerer) classTDZStmt(info *classInfo, ref *tsast.Node) ast.Stmt {
	if !l.tdzRefs[skipParens(ref)] {
		return nil
	}
	return at(l, &ast.ExprStmt{X: rtCall("CheckTDZ", ident(info.tdz), quote(info.cls.Name()))}, ref)
}

// classRep returns the representation of the objects of a class.
func classRep(info *classInfo) typemap.Rep {
	return typemap.ClassRep(info.cls)
}

// --- Declarations ---

// classDecls returns the Go declarations of every class: its struct type,
// its initialization flag, its static fields, its constructor, its methods
// and accessors, and its static methods.
func (l *lowerer) classDecls() []ast.Decl {
	var out []ast.Decl
	for _, s := range l.file.Statements.Nodes {
		if s.Kind != tsast.KindClassDeclaration {
			continue
		}
		info := l.classes[l.c.SymbolAtLocation(s.Name())]
		if info == nil {
			continue
		}
		cls := info.cls
		out = append(out, at(l, l.structDecl(info), s))
		cls.TypeName() // generated code uses the class
		out = append(out, l.interfaceDecls(info)...)
		if info.tdz != "" {
			out = append(out, at(l, &ast.GenDecl{Tok: token.VAR, Specs: []ast.Spec{&ast.ValueSpec{Names: []*ast.Ident{ident(info.tdz)}, Type: ident("bool")}}}, s))
		}
		for _, mem := range cls.Members() {
			if mem.Static && mem.Kind == tsc.MemberField {
				spec := &ast.ValueSpec{Names: []*ast.Ident{ident(mem.GoName)}, Type: l.goType(mem.Rep, mem.Node)}
				out = append(out, at(l, &ast.GenDecl{Tok: token.VAR, Specs: []ast.Spec{spec}}, mem.Node))
			}
		}
		out = append(out, l.constructorDecls(info)...)
		for _, mem := range cls.Members() {
			switch {
			case mem.Kind == tsc.MemberField, mem.Abstract:
			case mem.Static:
				out = append(out, l.staticMethodDecl(mem))
			case mem.IsAccessor():
				out = append(out, l.accessorDecls(info, mem)...)
			default:
				out = append(out, l.methodDecl(info, mem.Node, mem.GoName, mem.Rep))
			}
		}
	}
	// The cast functions last: the methods above may call them.
	for _, info := range l.classOrder {
		out = append(out, l.castDecls(info)...)
	}
	return out
}

// classStmt lowers a class declaration as a statement of the program: the
// initializers of its static fields, in order, and then the setting of its
// initialization flag.
func (l *lowerer) classStmt(n *tsast.Node) []ast.Stmt {
	info := l.classes[l.c.SymbolAtLocation(n.Name())]
	if info == nil {
		l.internal(n, "a class that was not registered")
		return nil
	}
	var out []ast.Stmt
	for _, mem := range info.cls.Members() {
		if !mem.Static || mem.Kind != tsc.MemberField || !mem.Initializer {
			continue
		}
		init := mem.Node.Initializer()
		if l.branches(init) {
			out = append(out, l.deliver(init, sink{kind: sinkStore, rep: mem.Rep, name: mem.GoName})...)
			continue
		}
		v := l.convert(l.expr(init), mem.Rep, init)
		out = append(out, at(l, assignStmt(ident(mem.GoName), token.ASSIGN, l.typed(v, mem.Rep, init)), mem.Node))
	}
	if info.tdz != "" {
		out = append(out, at(l, assignStmt(ident(info.tdz), token.ASSIGN, ident("true")), n))
	}
	return out
}

// constructorDecls lowers the constructor of a class (see the top of this
// file and of hierarchy.go): NewC, which allocates the object and
// initializes it, and for a class that has subclasses initC, which
// initializes the part of an object that is C's and which the subclasses'
// super(…) calls too.
//
//	func NewC(params…) (this *C) {
//		this = &C{}
//		this.self = this     in a hierarchy
//		this.a = …           the field initializers
//		…                    the parameters' default values
//		this.x = x           the parameter properties
//		…                    the body
//		return
//	}
//
// For a subclass, the parameters' default values come first, then the
// body, in which super(…) (see superStmt) calls the base's init function
// and then runs the field initializers and assigns the parameter
// properties, as JavaScript does once the base's constructor has
// returned. A subclass without a constructor has JavaScript's implicit
// one, constructor(...args) { super(...args); }: it passes its parameters,
// those of its base's constructor, on. A subclass of Error is lowered as a
// subclass even at the root of its hierarchy, whose super(…) runs Error's
// constructor (see errorclasses.go); where it and its bases have implicit
// constructors, they take the message (message ...string).
func (l *lowerer) constructorDecls(info *classInfo) []ast.Decl {
	cls := info.cls
	if cls.Abstract() && len(info.children) == 0 {
		return nil // never constructed
	}
	rep := classRep(info)
	var ctor *tsast.Node
	for _, m := range info.decl.Members() {
		if m.Kind == tsast.KindConstructor && m.Body() != nil {
			ctor = m
		}
	}
	pos := info.decl
	if ctor != nil {
		pos = ctor
	}
	outerFn, outerTry, outerThis, outerCtor := l.fn, l.try, l.this, l.ctor
	l.fn = &function{result: typemap.Void, labels: names.NewScope(nil)}
	l.try, l.this, l.ctor = nil, thisName, info
	defer func() { l.fn, l.try, l.this, l.ctor = outerFn, outerTry, outerThis, outerCtor }()
	defer l.enter()()

	var (
		sig      typemap.Rep
		params   = &ast.FieldList{}
		prologue []ast.Stmt
		list     []ast.Stmt
	)
	// A subclass of Error whose constructor, and those of its bases, are
	// implicit passes its arguments on to Error's: a message at most.
	implicitError := ctor == nil && l.errorConstructor(info)
	switch {
	case ctor != nil:
		sig = l.signature(ctor)
		params, prologue = l.parameters(ctor, sig)
	case implicitError:
		sig = typemap.FuncOf(nil, typemap.Void)
		params = &ast.FieldList{List: []*ast.Field{{Names: []*ast.Ident{ident(l.scope.Fresh("message"))}, Type: &ast.Ellipsis{Elt: ident("string")}}}}
	case info.base != nil:
		sig, params = l.implicitParameters(info)
	default:
		sig = typemap.FuncOf(nil, typemap.Void)
	}
	if info.base == nil && !info.cls.IsError() {
		list = append(list, l.fieldInits(info)...)
		list = append(list, prologue...)
		list = append(list, l.parameterProperties(info)...)
	} else {
		list = append(list, prologue...)
	}
	switch {
	case ctor != nil:
		list = append(list, l.block(ctor.Body().AsBlock().Statements.Nodes, false)...)
	case implicitError:
		// constructor(message) { super(message); }
		list = append(list, at(l, &ast.ExprStmt{X: l.errorInit(info, []ast.Expr{ident(params.List[0].Names[0].Name)}, true)}, info.decl))
		list = append(list, l.fieldInits(info)...)
	case info.base != nil:
		// The implicit constructor: super(...args).
		var args []ast.Expr
		for _, f := range params.List {
			for _, n := range f.Names {
				args = append(args, ident(n.Name))
			}
		}
		list = append(list, at(l, &ast.ExprStmt{X: l.initCall(info.base, args)}, info.decl))
		list = append(list, l.fieldInits(info)...)
	}
	alloc := []ast.Stmt{at(l, assignStmt(ident(thisName), token.ASSIGN, &ast.UnaryExpr{Op: token.AND, X: &ast.CompositeLit{Type: cls.TypeName()}}), info.decl)}
	if info.hier {
		alloc = append(alloc, at(l, assignStmt(&ast.SelectorExpr{X: ident(thisName), Sel: ident(typemap.SelfField)}, token.ASSIGN, ident(thisName)), info.decl))
	}
	if cls.IsError() {
		// rt.BindError(&this.Error, this, "C")
		part := &ast.UnaryExpr{Op: token.AND, X: &ast.SelectorExpr{X: ident(thisName), Sel: ident(typemap.ErrorField)}}
		alloc = append(alloc, at(l, &ast.ExprStmt{X: rtCall("BindError", part, ident(thisName), quote(cls.Name()))}, info.decl))
	}
	newType := func(params *ast.FieldList) *ast.FuncType {
		return &ast.FuncType{Params: params, Results: &ast.FieldList{List: []*ast.Field{{Names: []*ast.Ident{ident(thisName)}, Type: l.goType(rep, pos)}}}}
	}
	if len(info.children) == 0 {
		list = append(alloc, list...)
		if !isTerminatingList(list) {
			list = append(list, &ast.ReturnStmt{})
		}
		return []ast.Decl{at(l, &ast.FuncDecl{Name: ident(cls.ConstructorName()), Type: newType(params), Body: &ast.BlockStmt{List: list}}, pos)}
	}
	// initC(this *C, params…), and NewC calling it.
	initParams := &ast.FieldList{List: append([]*ast.Field{{Names: []*ast.Ident{ident(thisName)}, Type: l.goType(rep, pos)}}, params.List...)}
	out := []ast.Decl{at(l, &ast.FuncDecl{Name: ident(info.init), Type: &ast.FuncType{Params: initParams}, Body: &ast.BlockStmt{List: list}}, pos)}
	if cls.Abstract() {
		return out
	}
	newParams := &ast.FieldList{}
	var args []ast.Expr
	if implicitError {
		newParams = &ast.FieldList{List: []*ast.Field{{Names: []*ast.Ident{ident(params.List[0].Names[0].Name)}, Type: &ast.Ellipsis{Elt: ident("string")}}}}
		params = &ast.FieldList{}
		args = []ast.Expr{ident(newParams.List[0].Names[0].Name)}
	}
	for i, f := range params.List {
		nf := &ast.Field{Type: l.goType(sig.Params()[l.paramIndex(params, i)], pos)}
		for _, n := range f.Names {
			name := n.Name
			if name == "_" {
				name = l.scope.Fresh("arg")
			}
			nf.Names = append(nf.Names, ident(name))
			args = append(args, ident(name))
		}
		newParams.List = append(newParams.List, nf)
	}
	call := &ast.CallExpr{Fun: ident(info.init), Args: append([]ast.Expr{ident(thisName)}, args...)}
	if implicitError {
		call.Ellipsis = 1
	}
	body := append(alloc, at(l, &ast.ExprStmt{X: call}, pos), &ast.ReturnStmt{})
	return append(out, at(l, &ast.FuncDecl{Name: ident(cls.ConstructorName()), Type: newType(newParams), Body: &ast.BlockStmt{List: body}}, pos))
}

// paramIndex returns the index in the signature of the first parameter of
// the field i of params (a field may declare several parameters).
func (l *lowerer) paramIndex(params *ast.FieldList, i int) int {
	k := 0
	for _, f := range params.List[:i] {
		k += len(f.Names)
	}
	return k
}

// fieldInits returns the statements that run the field initializers of
// the class of info on this, in definition order.
func (l *lowerer) fieldInits(info *classInfo) []ast.Stmt {
	var list []ast.Stmt
	for _, mem := range info.cls.Members() {
		if mem.Kind != tsc.MemberField || mem.Static || !mem.Initializer {
			continue
		}
		list = append(list, l.storeField(mem, mem.Node.Initializer())...)
	}
	return list
}

// parameterProperties returns the statements that assign the parameter
// properties of the class of info (this.x = x), as tsc's esnext output does:
// at the start of a base class's constructor, right after super(…) in a
// subclass's.
func (l *lowerer) parameterProperties(info *classInfo) []ast.Stmt {
	var list []ast.Stmt
	for _, mem := range info.cls.Members() {
		if !mem.ParameterProperty {
			continue
		}
		sym := l.a.symbolOf(mem.Node)
		v := l.convert(value{x: ident(l.nameOf(sym, mem.Node)), rep: l.declaredRep(sym, mem.Node), pure: true}, mem.Rep, mem.Node)
		list = append(list, at(l, assignStmt(thisField(mem), token.ASSIGN, v.x), mem.Node))
	}
	return list
}

// thisField returns this.x for the instance field mem.
func thisField(mem typemap.Member) ast.Expr {
	return &ast.SelectorExpr{X: ident(thisName), Sel: ident(mem.GoName)}
}

// storeField returns the statements that assign the value of init to the
// instance field mem of this: a field initializer.
func (l *lowerer) storeField(mem typemap.Member, init *tsast.Node) []ast.Stmt {
	if l.branches(init) {
		tmp := l.scope.Fresh(mem.GoName)
		out := []ast.Stmt{at(l, varDecl(tmp, l.goType(mem.Rep, init), nil), mem.Node)}
		out = append(out, l.deliver(init, sink{kind: sinkStore, rep: mem.Rep, name: tmp})...)
		return append(out, at(l, assignStmt(thisField(mem), token.ASSIGN, ident(tmp)), mem.Node))
	}
	v := l.convert(l.expr(init), mem.Rep, init)
	return []ast.Stmt{at(l, assignStmt(thisField(mem), token.ASSIGN, l.typed(v, mem.Rep, init)), mem.Node)}
}

// methodDecl lowers the method, getter or setter n of a class, with the
// signature sig, to the Go method name on *C.
func (l *lowerer) methodDecl(info *classInfo, n *tsast.Node, name string, sig typemap.Rep) *ast.FuncDecl {
	outerThis := l.this
	l.this = thisName
	defer func() { l.this = outerThis }()
	typ, body := l.functionAs(n, sig)
	recv := &ast.FieldList{List: []*ast.Field{{Names: []*ast.Ident{ident(thisName)}, Type: &ast.StarExpr{X: info.cls.TypeName()}}}}
	return at(l, &ast.FuncDecl{Recv: recv, Name: ident(name), Type: typ, Body: body}, n)
}

// accessorDecls lowers an accessor: its getter, func (this *C) get_x() T,
// and its setter, func (this *C) set_x(v T).
func (l *lowerer) accessorDecls(info *classInfo, mem typemap.Member) []ast.Decl {
	var out []ast.Decl
	for _, m := range info.decl.Members() {
		if m.Name() == nil || m.Name().Text() != mem.Name || tsast.HasStaticModifier(m) {
			continue
		}
		switch m.Kind {
		case tsast.KindGetAccessor:
			out = append(out, l.methodDecl(info, m, mem.GoName, typemap.FuncOf(nil, mem.Rep)))
		case tsast.KindSetAccessor:
			out = append(out, l.methodDecl(info, m, mem.SetGoName, typemap.FuncOf([]typemap.Rep{mem.Rep}, typemap.Void)))
		}
	}
	return out
}

// staticMethodDecl lowers a static method to a package-level function.
func (l *lowerer) staticMethodDecl(mem typemap.Member) *ast.FuncDecl {
	outerThis := l.this
	l.this = ""
	defer func() { l.this = outerThis }()
	typ, body := l.functionAs(mem.Node, mem.Rep)
	return at(l, &ast.FuncDecl{Name: ident(mem.GoName), Type: typ, Body: body}, mem.Node)
}

// --- Expressions ---

// thisValue lowers 'this': the receiver of the method, or the object the
// constructor builds.
func (l *lowerer) thisValue(n *tsast.Node) value {
	if l.this == "" {
		l.internal(n, "'this' outside a constructor, method or accessor")
		return bad(typemap.Float64)
	}
	return value{x: ident(l.this), rep: l.valueRepOf(l.typeAt(n), n), pure: true}
}

// newClassObject lowers new C(…) of a class of the program: a call of its
// constructor function, with the arguments as for a function call.
func (l *lowerer) newClassObject(n *tsast.Node, info *classInfo) value {
	if l.errorConstructor(info) {
		// NewC(message...), as new Error(…) (see errorclasses.go).
		args, ok := l.errorArgs(n.Arguments(), n)
		if !ok {
			return bad(classRep(info))
		}
		return value{x: &ast.CallExpr{Fun: l.classTDZ(ident(info.cls.ConstructorName()), info, n.Expression()), Args: args}, rep: classRep(info)}
	}
	sig, err := l.m.SignatureOf(l.c.ResolvedSignature(n))
	if err != nil {
		l.internal(n, "%v", err)
		return bad(classRep(info))
	}
	callee := n.Expression()
	return l.callFuncValue(n, callee, n.Arguments(), func(*tsast.Node) value {
		return value{x: l.classTDZ(ident(info.cls.ConstructorName()), info, callee), rep: sig}
	})
}

// classMember returns the class and the member of the property access n,
// on an object of a class (static false) or on a class (static true), or
// false if n is neither.
func (l *lowerer) classMember(n *tsast.Node) (*classInfo, typemap.Member, bool, bool) {
	if n.Kind != tsast.KindPropertyAccessExpression {
		return nil, typemap.Member{}, false, false
	}
	recv := n.Expression()
	static := false
	var cls *typemap.Class
	var info *classInfo
	if i, ok := l.classOfIdent(recv); ok {
		info, cls, static = i, i.cls, true
	} else {
		r, err := l.m.ValueOf(l.typeAt(recv))
		if err != nil || present(r).Kind() != typemap.KindClass {
			return nil, typemap.Member{}, false, false
		}
		cls = present(r).Class()
		info = l.classInfos[cls]
	}
	mem, ok := cls.Member(n.Name().Text(), static)
	if !ok && !static && cls.IsError() && errorMemberNames[n.Name().Text()] {
		return nil, typemap.Member{}, false, false // see errorClassMember
	}
	if !ok || info == nil {
		l.internal(n, "the class %s has no member '%s'", cls.GoName(), n.Name().Text())
		return nil, typemap.Member{}, false, false
	}
	return info, mem, static, true
}

// classProperty lowers the property access n if it reads a member of a
// class or of its objects: a static field (the package-level variable), a
// field (see fieldRead) or a getter (o.get_x()), converted to the type the
// checker gives the read (Rule 0).
func (l *lowerer) classProperty(n *tsast.Node) (value, bool) {
	info, mem, static, ok := l.classMember(n)
	if !ok {
		return value{}, false
	}
	switch {
	case static && mem.Kind == tsc.MemberField:
		return l.narrowRead(n, l.classTDZ(ident(mem.GoName), info, n.Expression()), mem.Rep, false), true
	case mem.Kind == tsc.MemberField:
		return l.fieldRead(n, l.classRecv(n.Expression(), info)), true
	case mem.IsAccessor() && mem.HasGet:
		recv := l.classRecv(n.Expression(), info)
		get := &ast.CallExpr{Fun: l.virtualSel(recv.x, n.Expression(), info, mem, mem.GoName)}
		return l.narrowRead(n, get, mem.Rep, false), true
	}
	l.internal(n, "reading the member '%s' of %s", mem.Name, info.cls.GoName())
	return bad(mem.Rep), true
}

// narrowRead converts x, a read of a value of representation rep (a
// field, a static field, a getter's result), to the type the checker gives
// the read n at this point (Rule 0).
func (l *lowerer) narrowRead(n *tsast.Node, x ast.Expr, rep typemap.Rep, pure bool) value {
	narrowed := l.valueRepOf(l.typeAt(n), n)
	if isAbsentRep(narrowed) {
		return value{x: x, rep: rep, pure: pure}
	}
	conv, ok := typemap.Convert(rep, narrowed)
	if !ok {
		l.internal(n, "no conversion from the member's %s to the narrowed %s", rep.Describe(), narrowed.Describe())
		return bad(narrowed)
	}
	return value{x: conv.Apply(x, narrowed), rep: narrowed, pure: pure}
}

// classCall lowers the call n if its callee is a method of a class's
// objects (o.m(…)) or a static method (C.m(…)): a call of the Go method or
// function, with the arguments as for a function call. It reports false
// for any other callee, a field holding a function included, which is a
// function value.
func (l *lowerer) classCall(n, callee *tsast.Node, args []*tsast.Node) (value, bool) {
	info, mem, static, ok := l.classMember(callee)
	if !ok || mem.Kind != tsc.MemberMethod {
		return value{}, false
	}
	if static {
		return l.callFuncValue(n, callee, args, func(*tsast.Node) value {
			return value{x: l.classTDZ(ident(mem.GoName), info, callee.Expression()), rep: mem.Rep}
		}), true
	}
	v := l.callFuncValue(n, callee, args, func(e *tsast.Node) value {
		recvNode := skipParens(e).Expression()
		recv := l.classRecv(recvNode, info)
		return value{x: l.virtualSel(recv.x, recvNode, info, mem, mem.GoName), rep: mem.Rep, pure: recv.pure}
	})
	return l.narrowResult(n, v), true
}

// narrowResult converts v, the result of the call n of a method, to the
// type the checker gives the call where that is a subclass of the
// method's result class: a method of a base class that returns this,
// called on an object of a subclass.
func (l *lowerer) narrowResult(n *tsast.Node, v value) value {
	if v.rep.Kind() != typemap.KindClass {
		return v
	}
	r, err := l.m.ValueOf(l.typeAt(n))
	if err != nil || r.Kind() != typemap.KindClass || r.Class() == v.rep.Class() {
		return v
	}
	return l.convert(v, r, n)
}

// instanceOfClass lowers x instanceof C for a class C of the program: x is
// an object of C, which may be null or undefined (x != nil, or
// x.IsPresent() for an rt.Nullish), or a caught exception, Go any
// (rt.InstanceOf[*C](x)).
func (l *lowerer) instanceOfClass(n *tsast.Node, info *classInfo) value {
	b := n.AsBinaryExpression()
	v := l.expr(b.Left)
	x := l.classTDZ(v.x, info, b.Right)
	switch {
	case v.rep.Kind() == typemap.KindUnknown && info.hier:
		// Whether the value is an object of the class or of one of its
		// subclasses.
		return value{x: binary(&ast.CallExpr{Fun: ident(info.cls.CastName()), Args: []ast.Expr{x}}, token.NEQ, ident("nil")), rep: typemap.Bool}
	case v.rep.Kind() == typemap.KindUnknown:
		return value{x: &ast.CallExpr{Fun: &ast.IndexExpr{X: rtSel("InstanceOf"), Index: l.goType(classRep(info), n)}, Args: []ast.Expr{x}}, rep: typemap.Bool}
	case isErrorRep(v.rep) && info.cls.IsError():
		// An error, which may be the rt.Error inside an object of the
		// class: asC(x.Self()) != nil.
		v.x = x
		e := l.errorRef(v, b.Left)
		self := methodCall(operand(e.x, precPrimary), "Self")
		return value{x: binary(&ast.CallExpr{Fun: ident(info.cls.CastName()), Args: []ast.Expr{self}}, token.NEQ, ident("nil")), rep: typemap.Bool}
	case presentIface(v.rep) != nil || presentUnion(v.rep) != nil:
		v.x = x
		return l.instanceOfIface(v, info)
	case v.rep.Kind() == typemap.KindClass && v.rep.Class().Inherits(info.cls):
		return value{x: binary(x, token.NEQ, ident("nil")), rep: typemap.Bool}
	case v.rep.Kind() == typemap.KindNullish && v.rep.Elem().Kind() == typemap.KindClass && v.rep.Elem().Class().Inherits(info.cls):
		return value{x: methodCall(x, "IsPresent"), rep: typemap.Bool}
	case v.rep.Kind() == typemap.KindClass || v.rep.Kind() == typemap.KindNullish:
		v.x = x
		return l.instanceOfHierarchy(v, info, b.Left)
	}
	l.internal(b.Left, "'instanceof %s' on a value of representation %s", info.cls.Name(), v.rep.Describe())
	return bad(typemap.Bool)
}

// --- Assignments ---

// staticTarget returns the target of the static field n (C.x): its
// package-level variable, and the statement that checks the class's
// initialization flag first, if any.
func (l *lowerer) staticTarget(n *tsast.Node, info *classInfo, mem typemap.Member) (*target, []ast.Stmt) {
	var pre []ast.Stmt
	if s := l.classTDZStmt(info, n.Expression()); s != nil {
		pre = append(pre, s)
	}
	return &target{node: n, rep: mem.Rep, sym: heap, name: mem.GoName, static: true}, pre
}

// accessor is a property that is read and written through Go methods: an
// accessor of a class (classAccessor), or a data property of a behavioural
// interface (ifaceAccessor, see ifaces.go).
type accessor struct {
	// rep is the representation of the property's value: the getter's
	// result and the setter's parameter.
	rep typemap.Rep
	// recv lowers the object of an access.
	recv func(node *tsast.Node) value
	// get and set return the callees of the getter and of the setter on
	// obj, the lowered object of the access whose object is recvNode.
	get, set func(obj ast.Expr, recvNode *tsast.Node) ast.Expr
}

// classAccessor returns the accessor of the member mem, an accessor of the
// class info (calls dispatch as virtualSel decides).
func (l *lowerer) classAccessor(info *classInfo, mem typemap.Member) accessor {
	return accessor{
		rep:  mem.Rep,
		recv: func(node *tsast.Node) value { return l.classRecv(node, info) },
		get: func(obj ast.Expr, recvNode *tsast.Node) ast.Expr {
			return l.virtualSel(obj, recvNode, info, mem, mem.GoName)
		},
		set: func(obj ast.Expr, recvNode *tsast.Node) ast.Expr {
			return l.virtualSel(obj, recvNode, info, mem, mem.SetGoName)
		},
	}
}

// accessorAssign lowers the assignment or compound assignment n of the
// accessor lhs (o.x): JavaScript evaluates o, then (for a compound
// assignment) calls the getter, evaluates the right-hand side, combines,
// and calls the setter. As a statement, o.x = v is o.set_x(v), with o
// pinned if v may assign it (see operands); otherwise o goes into a
// temporary unless it is a variable that the right-hand side cannot
// assign, and the getter's value and the result into temporaries. The
// assignment's value is the value given to the setter.
func (l *lowerer) accessorAssign(n *tsast.Node, op tsast.Kind, lhs, rhs *tsast.Node, acc accessor, asValue bool) ([]ast.Stmt, value) {
	if op == tsast.KindEqualsToken && !asValue {
		vals := l.operands([]*tsast.Node{lhs.Expression(), rhs}, func(i int, x *tsast.Node) value {
			if i == 0 {
				return acc.recv(x)
			}
			return l.convert(l.expr(x), acc.rep, x)
		})
		call := &ast.CallExpr{Fun: acc.set(vals[0].x, lhs.Expression()), Args: []ast.Expr{l.typed(vals[1], acc.rep, rhs)}}
		return []ast.Stmt{at(l, &ast.ExprStmt{X: call}, n)}, value{}
	}
	obj, pre := l.accessorObject(lhs, rhs, acc)
	var v value
	if op == tsast.KindEqualsToken {
		v = l.convert(l.expr(rhs), acc.rep, rhs)
	} else {
		cur := l.scope.Fresh("cur")
		get := &ast.CallExpr{Fun: acc.get(obj, lhs.Expression())}
		pre = append(pre, at(l, assignStmt(ident(cur), token.DEFINE, l.narrowRead(lhs, get, acc.rep, false).x), n))
		curRep := l.valueRepOf(l.typeAt(lhs), lhs)
		v = l.convert(l.combine(op, value{x: ident(cur), rep: curRep, pure: true}, rhs), acc.rep, n)
	}
	tmp := l.scope.Fresh("v")
	pre = append(pre, at(l, assignStmt(ident(tmp), token.DEFINE, l.typed(v, acc.rep, n)), n))
	pre = append(pre, at(l, &ast.ExprStmt{X: &ast.CallExpr{Fun: acc.set(obj, lhs.Expression()), Args: []ast.Expr{ident(tmp)}}}, n))
	if !asValue {
		return []ast.Stmt{at(l, &ast.BlockStmt{List: pre}, n)}, value{}
	}
	return pre, value{x: ident(tmp), rep: acc.rep}
}

// accessorObject evaluates the object of the accessor access n (o.x), whose
// accessor is used after rhs (if not nil) is evaluated, into an expression
// that can be used more than once: the object's variable, unless rhs may
// assign it, else a temporary.
func (l *lowerer) accessorObject(n, rhs *tsast.Node, acc accessor) (ast.Expr, []ast.Stmt) {
	writes := map[tsc.Symbol]bool{}
	if rhs != nil {
		writes = l.a.mayWrite(rhs)
	}
	recvNode := n.Expression()
	recv := acc.recv(recvNode)
	if recv.pure && isIdent(recv.x) && !intersects(l.a.readsUnordered(recvNode), writes) || skipParens(recvNode).Kind == tsast.KindSuperKeyword {
		// super is this.B, which nothing assigns (and copying it would
		// copy the struct).
		return recv.x, nil
	}
	tmp := l.scope.Fresh("o")
	return ident(tmp), []ast.Stmt{at(l, assignStmt(ident(tmp), token.DEFINE, recv.x), recvNode)}
}

// accessorInc lowers ++ or -- on the accessor operand (o.x): the object
// once, the getter, then the setter with the value plus or minus one. With
// asValue, the old value (postfix) or the new one (prefix) is the result.
func (l *lowerer) accessorInc(n, operand *tsast.Node, acc accessor, asValue bool) ([]ast.Stmt, value) {
	op := unaryOperator(n)
	arith := tsast.KindPlusToken
	if op == tsast.KindMinusMinusToken {
		arith = tsast.KindMinusToken
	}
	obj, stmts := l.accessorObject(operand, nil, acc)
	old := l.scope.Fresh("old")
	get := &ast.CallExpr{Fun: acc.get(obj, operand.Expression())}
	cur := l.convert(l.narrowRead(operand, get, acc.rep, false), typemap.Float64, operand)
	stmts = append(stmts, at(l, assignStmt(ident(old), token.DEFINE, cur.x), n))
	one := value{x: &ast.BasicLit{Kind: token.INT, Value: "1"}, rep: typemap.Float64, k: newNumConst(1), pure: true}
	next := l.arith(arith, value{x: ident(old), rep: typemap.Float64}, one)
	nv := l.scope.Fresh("next")
	stmts = append(stmts, at(l, assignStmt(ident(nv), token.DEFINE, next.x), n))
	set := acc.set(obj, operand.Expression())
	stmts = append(stmts, at(l, &ast.ExprStmt{X: &ast.CallExpr{Fun: set, Args: []ast.Expr{l.convert(value{x: ident(nv), rep: typemap.Float64}, acc.rep, n).x}}}, n))
	result := value{x: ident(nv), rep: typemap.Float64}
	if n.Kind == tsast.KindPostfixUnaryExpression {
		result = value{x: ident(old), rep: typemap.Float64}
	}
	if !asValue {
		return []ast.Stmt{at(l, &ast.BlockStmt{List: stmts}, n)}, result
	}
	return stmts, result
}
