package lower

import (
	"fmt"
	"go/ast"
	"go/token"
	"runtime/debug"
	"strconv"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/emit"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/names"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Lower translates p, a program that the subset validator accepted, into a
// Go program: package main, importing the runtime as rt, with the TypeScript
// position of every statement and declaration recorded in the unit.
//
// Lowering does not check the program again: a construct it does not expect
// is a bug in weasel-ts, reported as an internal error (WSL9001) at the
// TypeScript position, never compiled by guesswork. The one exception is a
// function value that would need an adapter that lowering cannot build to
// fit the function type it is assigned to (such as a function taking a
// (number | undefined)[] where one taking a number[] is expected); that is
// reported as not supported yet (WSL2002). See adapt.
func Lower(p *tsc.Program) (unit *emit.Unit, ds []diag.Diagnostic) {
	files := p.UserFiles()
	if len(files) != 1 {
		return nil, []diag.Diagnostic{diag.Internal.Global("Lowering expects exactly one source file, got %d.", len(files))}
	}
	l := newLowerer(p, files[0])
	defer func() {
		// A panic here is a bug in weasel-ts or tsc; report it as one
		// rather than crash.
		if r := recover(); r != nil {
			unit = nil
			ds = append(l.diags, diag.Internal.Global("Lowering failed: %v\n%s", r, debug.Stack()))
		}
	}()
	unit = l.lowerFile()
	if diag.HasErrors(l.diags) {
		return nil, l.diags
	}
	return unit, l.diags
}

// newLowerer returns a lowerer for file, the source file of p.
func newLowerer(p *tsc.Program, file *tsast.SourceFile) *lowerer {
	return &lowerer{
		c:      p.Checker(),
		m:      typemap.New(p.Checker()),
		file:   file,
		names:  map[tsc.Symbol]string{},
		labels: map[*tsast.Node]label{},
		tdz:    map[tsc.Symbol]string{},

		noReturn: map[ast.Stmt]bool{},

		chains:     map[*tsast.Node]bool{},
		present:    map[*tsast.Node]bool{},
		bound:      map[*tsast.Node]value{},
		unnarrowed: map[*tsast.Node]bool{},
	}
}

// lowerer holds the state of lowering one source file.
type lowerer struct {
	c    *tsc.Checker
	m    *typemap.Mapper
	file *tsast.SourceFile
	unit *emit.Unit
	a    *analysis

	diags []diag.Diagnostic

	// names maps each declared symbol to its Go identifier.
	names map[tsc.Symbol]string
	// labels maps each labelled statement that a break or continue names
	// to its Go label.
	labels map[*tsast.Node]label
	// tdz maps each variable that is accessed early (see tdz.go) or
	// declared before a switch (see switchStmt) to the Go name of its
	// initialization flag.
	tdz map[tsc.Symbol]string
	// pkg is the package scope; scope is the current scope.
	pkg, scope *names.Scope
	// fn is the function being lowered (the program body counts as a
	// function without a result).
	fn *function
	// usesMath records that the generated code calls package math.
	usesMath bool
	// usesStrings records that the generated code calls package strings.
	usesStrings bool
	// noReturn holds the statements that call a function that never
	// returns (see neverStmt), for completes.
	noReturn map[ast.Stmt]bool
	// try collects the exits of the try statement whose block is being
	// lowered, if any, in the function being lowered (see tryStmt).
	try *tryExits
	// objs holds what printing objects needs to know about the program's
	// objects (see print.go).
	objs *objectFacts
	// chains holds the optional chains being lowered (their outermost
	// links); bound maps the receiver of each '?.' of theirs that has been
	// tested to its present value, and present holds those receivers (see
	// chain.go).
	chains  map[*tsast.Node]bool
	bound   map[*tsast.Node]value
	present map[*tsast.Node]bool
	// unnarrowed holds the references that are lowered with their declared
	// types rather than the checker's narrowed ones: receivers of '?.' (see
	// narrowedPresent) and stale reads (see open).
	unnarrowed map[*tsast.Node]bool
	// st holds the reads whose narrowing cannot be trusted (see stale.go).
	st *staleness
	// expected holds the representation that an array literal is built in,
	// where its contextual type does not say (see expectLiteral).
	expected map[*tsast.Node]typemap.Rep
	// classes holds the program's classes, by symbol (see classes.go).
	classes    map[tsc.Symbol]*classInfo
	classInfos map[*typemap.Class]*classInfo
	classOrder []*classInfo
	// ctor is the class whose constructor is being lowered, if any (for
	// super(…), see superStmt).
	ctor *classInfo
	// this is the Go name of 'this' where it may be used (in a
	// constructor, method or accessor, and the arrow functions inside
	// them), else "".
	this string
	// lits holds the object literals whose type is a behavioural
	// interface, litOrder them in source order, and satisfied the
	// classes decided to satisfy an interface or not (see ifaces.go).
	lits      map[*tsast.Node]*litInfo
	litOrder  []*litInfo
	satisfied map[satKey]string
	// writes holds the properties the program assigns through values of
	// behavioural interfaces, with the interfaces (see assignedThrough).
	ifaceWritten map[string][]tsc.Type
	// unions holds what lowering knows about the unions of object types,
	// unionOrder them in the order of first use, and unionNames the Go
	// names of their methods (see unions.go).
	unions     map[*typemap.Union]*unionInfo
	unionOrder []*unionInfo
	unionNames *names.Scope
}

// function is what lowering needs to know about the function whose body it
// is lowering.
type function struct {
	// result is the Go representation of the function's result: Void for
	// none.
	result typemap.Rep
	// labels holds the Go labels of the function: a Go function has one
	// namespace of labels, apart from its identifiers.
	labels *names.Scope
	// retVar is the Go name of the variable that a return out of a try
	// statement assigns its value to (see tryStmt), while one is lowered.
	retVar string
}

// value is a lowered expression.
type value struct {
	// x is the Go expression; nil for the value undefined (rep Undefined),
	// which has no Go expression of its own.
	x ast.Expr
	// rep is the representation of x.
	rep typemap.Rep
	// k is non-nil if x is a Go untyped numeric constant expression (see
	// num.go).
	k *numConst
	// pure reports that evaluating x has no effect and cannot fail, so it
	// may be dropped (as the operand of a conversion to undefined).
	pure bool
	// never reports that x is a call of a function whose result type is
	// never: it does not return, and has no Go value (rep is Void). See
	// neverStmt and convert.
	never bool
	// stale is not nil if x is a stale read in its declared representation:
	// it describes the values that the type of the read excludes. Only code
	// that handles them may use x other than through convert (see fit).
	stale *staleValue
	// at is not nil if x, the object of an element access, is a stale read
	// that may be absent, whose TypeError names the key: at is the read in
	// its declared representation (see checkedAt).
	at *value
	// fresh is not 0 if x is a new array that nothing else refers to: a
	// literal, or the result of slice, map and the like. It can then be of
	// any type that its elements fit (see refit). It counts the arrays that
	// are new: 2 for [[1]], whose elements are new too.
	fresh int
}

// --- Diagnostics ---

// posOf returns the TypeScript position of n.
func posOf(n *tsast.Node) emit.Pos {
	p := tsc.PositionOf(n)
	return emit.Pos{File: p.File, Line: p.Line, Col: p.Col}
}

// internal reports an internal error at n: lowering met something the
// validated subset should not contain.
func (l *lowerer) internal(n *tsast.Node, format string, args ...any) {
	p := tsc.PositionOf(n)
	l.diags = append(l.diags, diag.Internal.At(p.File, p.Line, p.Col, "Internal error while lowering to Go: "+format, args...))
}

// unsupported reports a construct that lowering cannot translate yet.
func (l *lowerer) unsupported(n *tsast.Node, format string, args ...any) {
	p := tsc.PositionOf(n)
	l.diags = append(l.diags, diag.UnsupportedSyntax.At(p.File, p.Line, p.Col, format, args...))
}

// bad returns a placeholder value after an error has been reported. The
// unit is not used when there are errors.
func bad(rep typemap.Rep) value {
	return value{x: ident("_"), rep: rep}
}

// at records the TypeScript position of n for the statement s and returns s.
func at[S ast.Node](l *lowerer, s S, n *tsast.Node) S {
	return emit.At(l.unit, s, posOf(n))
}

// --- Types ---

// repOf returns the representation of a variable, parameter or element of
// type t.
func (l *lowerer) repOf(t tsc.Type, node *tsast.Node) typemap.Rep {
	r, err := l.m.Of(t)
	if err != nil {
		l.internal(node, "%v", err)
		return typemap.Float64
	}
	return r
}

// valueRepOf returns the representation of an expression of type t (which
// may be undefined).
func (l *lowerer) valueRepOf(t tsc.Type, node *tsast.Node) typemap.Rep {
	r, err := l.m.ValueOf(t)
	if err != nil {
		l.internal(node, "%v", err)
		return typemap.Float64
	}
	return r
}

// declaredRep returns the representation of the variable, parameter or
// function that s names: that of its declared type. A catch binding, of type
// unknown, is Go any (see catchClause). A variable that may be read before it
// is assigned holds undefined too (see tdz.go).
func (l *lowerer) declaredRep(s tsc.Symbol, node *tsast.Node) typemap.Rep {
	if d := l.a.decls[s]; d != nil && d.Parent != nil && d.Parent.Kind == tsast.KindCatchClause {
		return typemap.Unknown
	}
	if d := l.a.decls[s]; d != nil && d.Kind == tsast.KindParameter && isNeverVar(l.c, s) {
		return typemap.Never // x: never (see neverValue)
	}
	r := l.repOf(l.c.TypeOfSymbol(s), node)
	if l.mayBeUnset(s) && !acceptsAbsent(r, false) {
		r = r.WithUndefined()
	}
	return r
}

// signature returns the Func representation of a function declaration or
// arrow function.
func (l *lowerer) signature(fn *tsast.Node) typemap.Rep {
	r, err := l.m.SignatureOf(l.c.SignatureFromDeclaration(fn))
	if err != nil {
		l.internal(fn, "%v", err)
		return typemap.FuncOf(nil, typemap.Void)
	}
	return r
}

// goType returns the Go type of r.
func (l *lowerer) goType(r typemap.Rep, node *tsast.Node) ast.Expr {
	t := r.GoType()
	if t == nil {
		l.internal(node, "the representation %s has no Go type", r)
		return ident("_")
	}
	return t
}

// baseKind returns the kind of the type of the expression n, with literal
// types widened to their primitive.
func (l *lowerer) baseKind(n *tsast.Node) tsc.TypeKind {
	return l.c.BaseTypeOfLiteralType(l.typeAt(n)).Kind()
}

// --- Names ---

// declare gives the declaration decl (a variable, parameter or function) a
// Go name in the current scope.
func (l *lowerer) declare(decl *tsast.Node, exported bool) string {
	name := decl.Name()
	s := l.c.DeclarationSymbol(decl)
	if s.IsZero() {
		l.internal(decl, "the declaration of '%s' has no symbol", name.Text())
		return "_"
	}
	goName := l.scope.Declare(name.Text(), exported)
	l.names[s] = goName
	return goName
}

// nameOf returns the Go name of the declaration with symbol s.
func (l *lowerer) nameOf(s tsc.Symbol, node *tsast.Node) string {
	n, ok := l.names[s]
	if !ok {
		l.internal(node, "'%s' has no Go name", s.Name())
		return "_"
	}
	return n
}

// enter starts a nested scope, and returns the function that leaves it.
func (l *lowerer) enter() func() {
	outer := l.scope
	l.scope = names.NewScope(outer)
	return func() { l.scope = outer }
}

// --- The file ---

// lowerFile lowers the source file into a Go file: package-level variables
// (the top-level variables that functions use), the top-level functions,
// and main, which runs the top-level statements in rt.Main.
func (l *lowerer) lowerFile() *emit.Unit {
	file := &ast.File{Name: ident("main")}
	l.unit = emit.NewUnit(file)
	l.a = analyze(l.c, l.file)
	l.pkg = names.NewScope(nil)
	l.pkg.Reserve("math")
	l.pkg.Reserve("strings")
	l.scope = l.pkg
	// The classes' and structs' names come first: see registerShapes.
	l.registerClasses()
	l.registerShapes()
	l.registerHierarchies()
	l.decideClassTDZ()
	if l.rejectEarly() {
		return l.unit
	}

	stmts := l.file.Statements.Nodes
	// Every top-level name goes into the package scope, also those of
	// variables local to main, so that none hides another.
	l.declareBlock(stmts, true)

	var vars, funcs []ast.Decl
	for _, s := range stmts {
		if s.Kind != tsast.KindVariableStatement {
			continue
		}
		for _, vd := range declarations(s.AsVariableStatement().DeclarationList) {
			for _, d := range boundNames(vd) {
				sym := l.a.symbolOf(d)
				l.initFlag(sym, l.names[sym]) // before a function checks it
			}
		}
	}
	for _, s := range stmts {
		switch s.Kind {
		case tsast.KindVariableStatement:
			for _, vd := range s.AsVariableStatement().DeclarationList.AsVariableDeclarationList().Declarations.Nodes {
				for _, d := range boundNames(vd) {
					if sym := l.a.symbolOf(d); l.a.ahead[sym] && !isNeverVar(l.c, sym) {
						rep := l.declaredRep(sym, d)
						spec := &ast.ValueSpec{Names: []*ast.Ident{ident(l.names[sym])}, Type: l.goType(rep, d)}
						vars = append(vars, at(l, &ast.GenDecl{Tok: token.VAR, Specs: []ast.Spec{spec}}, d))
						if flag, ok := l.tdz[sym]; ok {
							spec := &ast.ValueSpec{Names: []*ast.Ident{ident(flag)}, Type: ident("bool")}
							vars = append(vars, at(l, &ast.GenDecl{Tok: token.VAR, Specs: []ast.Spec{spec}}, d))
						}
					}
				}
			}
		case tsast.KindFunctionDeclaration:
			funcs = append(funcs, l.funcDecl(s))
		}
	}

	l.fn = &function{result: typemap.Void, labels: names.NewScope(nil)}
	restore := l.enter()
	body := l.block(stmts, true)
	restore()
	mainLit := &ast.FuncLit{Type: &ast.FuncType{Params: &ast.FieldList{}}, Body: &ast.BlockStmt{List: body}}
	mainBody := at(l, &ast.ExprStmt{X: rtCall("Main", mainLit)}, l.file.AsNode())
	mainDecl := &ast.FuncDecl{
		Name: ident("main"),
		Type: &ast.FuncType{Params: &ast.FieldList{}},
		Body: &ast.BlockStmt{List: []ast.Stmt{mainBody}},
	}
	l.unit.SetPos(mainDecl, emit.Pos{File: l.file.FileName().AsString(), Line: 1, Col: 1})

	// The classes' methods are lowered here, before the imports are
	// decided: they may use package math or strings too. Then the
	// structs of the object literals of behavioural interfaces, and the
	// getters and setters that the conversions of classes to them added.
	classes := l.classDecls()
	classes = append(classes, l.litDecls()...)
	classes = append(classes, l.synthDecls()...)
	imports := &ast.GenDecl{Tok: token.IMPORT}
	if l.usesMath {
		imports.Specs = append(imports.Specs, &ast.ImportSpec{Path: strLit("math")})
	}
	if l.usesStrings {
		imports.Specs = append(imports.Specs, &ast.ImportSpec{Path: strLit("strings")})
	}
	imports.Specs = append(imports.Specs, &ast.ImportSpec{Path: strLit(emit.RTImportPath)})
	if len(imports.Specs) > 1 {
		imports.Lparen = 1 // print as a parenthesized list
	}
	file.Decls = append(file.Decls, imports)
	// The unions' methods use the structs of their members, and the
	// structs' fields (and the interfaces' methods) may use unions: mark
	// what is used until nothing new is, then declare it.
	var unionDecls []ast.Decl
	for used := -1; ; {
		unionDecls = l.unionDecls()
		for _, s := range l.m.Shapes() {
			if s.Used() {
				_ = s.GoDecl()
			}
		}
		for _, i := range l.m.Ifaces() {
			if i.Used() {
				_ = i.GoDecl()
			}
		}
		n := 0
		for _, u := range l.m.Unions() {
			if u.Used() {
				n++
			}
		}
		for _, s := range l.m.Shapes() {
			if s.Used() {
				n++
			}
		}
		if n == used {
			break
		}
		used = n
	}
	shapeDecls := l.shapeDecls()
	file.Decls = append(file.Decls, shapeDecls...)
	file.Decls = append(file.Decls, unionDecls...)
	file.Decls = append(file.Decls, classes...)
	file.Decls = append(file.Decls, l.classPrintDecls()...)
	file.Decls = append(file.Decls, vars...)
	file.Decls = append(file.Decls, funcs...)
	file.Decls = append(file.Decls, mainDecl)
	return l.unit
}

// funcDecl lowers a top-level function declaration to a Go function.
func (l *lowerer) funcDecl(n *tsast.Node) *ast.FuncDecl {
	name := l.names[l.a.symbolOf(n)]
	typ, body := l.function(n)
	return at(l, &ast.FuncDecl{Name: ident(name), Type: typ, Body: body}, n)
}

// function lowers a function declaration or arrow function: its Go
// signature and body.
func (l *lowerer) function(n *tsast.Node) (*ast.FuncType, *ast.BlockStmt) {
	return l.functionAs(n, l.signature(n))
}

// functionAs lowers a function declaration or arrow function with the
// signature sig: its own, or (for an arrow function, see arrowFunction) one
// with more parameters, which the function ignores, or without a result,
// where the function's result is dropped.
func (l *lowerer) functionAs(n *tsast.Node, sig typemap.Rep) (*ast.FuncType, *ast.BlockStmt) {
	return l.functionWith(n, sig, func() (*ast.FieldList, []ast.Stmt) {
		if params := n.Parameters(); len(params) > len(sig.Params()) {
			l.internal(n, "the signature has %d parameters, the declaration %d", len(sig.Params()), len(params))
			return &ast.FieldList{}, nil
		}
		return l.parameters(n, sig)
	})
}

// functionWith is functionAs with the parameters declared by params, which
// returns the Go parameters and the statements that begin the body.
func (l *lowerer) functionWith(n *tsast.Node, sig typemap.Rep, params func() (*ast.FieldList, []ast.Stmt)) (*ast.FuncType, *ast.BlockStmt) {
	outerFn, outerTry := l.fn, l.try
	l.fn = &function{result: sig.Result(), labels: names.NewScope(nil)}
	l.try = nil
	defer func() { l.fn, l.try = outerFn, outerTry }()
	defer l.enter()()

	fields, prologue := params()
	typ := &ast.FuncType{Params: fields}
	if r := sig.Result(); r.HasGoType() {
		typ.Results = &ast.FieldList{List: []*ast.Field{{Type: l.goType(r, n)}}}
	}

	var list []ast.Stmt
	body := n.Body()
	if body.Kind == tsast.KindBlock {
		list = l.block(body.AsBlock().Statements.Nodes, false)
	} else {
		// An arrow function with an expression body.
		if sig.Result().Kind() == typemap.KindVoid {
			list = l.exprStmt(body)
		} else {
			list = l.deliver(body, sink{kind: sinkReturn, rep: sig.Result()})
		}
	}
	list = l.implicitReturn(append(prologue, list...), n)
	return typ, &ast.BlockStmt{List: list}
}

// implicitReturn completes a function body that Go does not see ending in a
// terminating statement. A function whose result can be undefined returns
// undefined at its end, as in JavaScript. For any other result type the
// checker has proved the end unreachable (a function of type number or
// number | null must return one), and the body ends with a panic that Go
// requires. So does a body whose end is unreachable because every path to
// it throws (see completes): Go does not know that rt.Throw never returns.
func (l *lowerer) implicitReturn(list []ast.Stmt, fn *tsast.Node) []ast.Stmt {
	r := l.fn.result
	if r.Kind() == typemap.KindVoid || isTerminatingList(list) {
		return list
	}
	end := fn.Body()
	var s ast.Stmt
	switch {
	case !l.completesList(list):
		s = &ast.ExprStmt{X: &ast.CallExpr{Fun: ident("panic"), Args: []ast.Expr{strLit("unreachable")}}}
	case r.Kind() == typemap.KindOpt && r.Absent().Kind() == typemap.KindUndefined:
		s = &ast.ReturnStmt{Results: []ast.Expr{typemap.NoneOf.Apply(nil, r)}}
	case r.Kind() == typemap.KindNullish:
		s = &ast.ReturnStmt{Results: []ast.Expr{typemap.NullishUndefined.Apply(nil, r)}}
	case r.IsReference() && r.Absent().Kind() != typemap.KindNull:
		s = &ast.ReturnStmt{Results: []ast.Expr{ident("nil")}}
	default:
		if l.st.doubtful() {
			// The checker may be wrong: a value that no case of a switch
			// has gets here.
			list = append(list, at(l, &ast.ExprStmt{X: rtCall("Unreachable")}, end))
		}
		s = &ast.ExprStmt{X: &ast.CallExpr{Fun: ident("panic"), Args: []ast.Expr{strLit("unreachable")}}}
	}
	return append(list, at(l, s, end))
}

// mathCall returns math.name(args...) and records the import.
func (l *lowerer) mathCall(name string, args ...ast.Expr) *ast.CallExpr {
	l.usesMath = true
	return &ast.CallExpr{Fun: &ast.SelectorExpr{X: ident("math"), Sel: ident(name)}, Args: args}
}

// quote returns the Go literal for a JavaScript string value as tsc's
// scanner holds it, which is UTF-8: the scanner joins a surrogate pair
// written as escapes into its code point, and the subset validator rejects a
// literal that holds a lone surrogate (WSL-A-0004), the only value that
// UTF-8 cannot represent. Joining such values (adjacent literal texts of a
// concatenation) keeps them UTF-8.
func quote(s string) *ast.BasicLit {
	return &ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(s)}
}

// describeKind names a node kind for internal error messages.
func describeKind(n *tsast.Node) string { return fmt.Sprintf("%v", n.Kind) }
