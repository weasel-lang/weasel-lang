package lower

import (
	"go/ast"
	"go/token"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Subclasses of Error (WSL-T-0036).
//
// A class that extends Error, TypeError or RangeError is a class of a
// hierarchy (hierarchy.go) whose root embeds rt.Error besides its field
// self:
//
//	type NotFound struct { self INotFound; rt.Error; code float64 }
//
// Its objects are errors: the runtime's InstanceOf checks accept them, as
// embedding promotes rt.Error's methods. The constructor binds the rt.Error
// to the new object and its class's name (rt.BindError), so that a value of
// type Error that points at the rt.Error inside an object (&x.Error, the
// ErrorUpcast conversion) can be converted back (ErrorDowncast:
// asNotFound(e.Self())), and an uncaught report names the class as Node.js
// does. super(message) at the root, or JavaScript's implicit constructor
// constructor(message) { super(message); } where neither the class nor its
// bases declare one, is rt.InitError(&this.Error, message), which sets the
// kind, the name and the message (likewise InitTypeError, InitRangeError);
// new and super(…) then take the arguments of new Error(…) (errorArgs):
//
//	func NewNotFound(message ...string) (this *NotFound) {
//		this = &NotFound{}
//		this.self = this
//		rt.BindError(&this.Error, this, "NotFound")
//		rt.InitError(&this.Error, message...)
//		return
//	}
//
// message and name read this.Error.Message and this.Error.Name; the
// statement this.name = v in a constructor assigns this.Error.Name. `${e}`
// and "x" + e are this.Error.String(). throw e throws &e.Error, which
// rt.Throw throws as the object itself, so that a catch clause narrows it
// with the class's cast function (AssertClass: asNotFound(e)).
//
// Printing an error stays rejected, but an uncaught one is reported with
// its own enumerable properties, its fields, as Node.js does: each class of
// a hierarchy of subclasses of Error whose fields can be printed gets the
// tables of printing (see reportErrorClasses).

// errorMemberNames are the members that an object of a subclass of Error
// has from the library (the subset rejects declaring them).
var errorMemberNames = map[string]bool{"name": true, "message": true, "stack": true, "cause": true}

// errorConstructor reports whether new C(…) of the class info runs the
// library's error constructor with its own arguments: info is a subclass of
// Error, and neither it nor the classes it extends declare a constructor.
func (l *lowerer) errorConstructor(info *classInfo) bool {
	if !info.cls.IsError() {
		return false
	}
	for k := info; k != nil; k = k.base {
		for _, m := range k.decl.Members() {
			if m.Kind == tsast.KindConstructor && m.Body() != nil {
				return false
			}
		}
	}
	return true
}

// errorArgs lowers the arguments of new Error(…), or of new or super(…) that
// pass them on to Error's constructor: none, or a message. A message that is
// undefined is no message, as in JavaScript: none for the literal
// undefined, and the empty string, which an absent message reads as, for a
// string that may be undefined.
func (l *lowerer) errorArgs(args []*tsast.Node, n *tsast.Node) ([]ast.Expr, bool) {
	switch len(args) {
	case 0:
		return nil, true
	case 1:
	default:
		l.internal(n, "an error constructed with %d arguments", len(args))
		return nil, false
	}
	m := l.expr(args[0])
	switch {
	case m.rep.Kind() == typemap.KindString:
		return []ast.Expr{m.x}, true
	case m.rep.Kind() == typemap.KindUndefined && m.x == nil:
		return nil, true
	case m.rep.Kind() == typemap.KindOpt && m.rep.Elem().Kind() == typemap.KindString && m.rep.Absent().Kind() == typemap.KindUndefined:
		return []ast.Expr{methodCall(m.x, "ValueOr", strLit(""))}, true
	}
	l.internal(args[0], "an error message of representation %s", m.rep.Describe())
	return nil, false
}

// errorInit returns the call that runs the library's error constructor for
// an object of the class info, with the arguments args (spread, a message
// parameter ...string, if spread): rt.InitError(&this.Error, args…) (or
// InitTypeError, InitRangeError) at the root of the hierarchy, else the
// init function of its base class, whose constructor passes them on.
func (l *lowerer) errorInit(info *classInfo, args []ast.Expr, spread bool) *ast.CallExpr {
	var call *ast.CallExpr
	if info.base != nil {
		call = l.initCall(info.base, args)
	} else {
		part := &ast.UnaryExpr{Op: token.AND, X: &ast.SelectorExpr{X: ident(thisName), Sel: ident(typemap.ErrorField)}}
		call = rtCall("Init"+info.cls.ErrorBase(), append([]ast.Expr{part}, args...)...)
	}
	if spread {
		call.Ellipsis = 1
	}
	return call
}

// errorPart returns x.Error, the rt.Error inside v, an object of a subclass
// of Error that is not nil.
func errorPart(v value) ast.Expr {
	return &ast.SelectorExpr{X: operand(v.x, precPrimary), Sel: ident(typemap.ErrorField)}
}

// isErrorClass reports whether r is an object of a subclass of Error, which
// may be null or undefined (but not an rt.Nullish).
func isErrorClass(r typemap.Rep) bool {
	return r.Kind() == typemap.KindClass && r.Class().IsError()
}

// errorClassMember lowers the member access n if it reads the message or
// name of an object of a subclass of Error: x.Error.Message or
// x.Error.Name.
func (l *lowerer) errorClassMember(n *tsast.Node, field string) (value, bool) {
	r, err := l.m.ValueOf(l.typeAt(n.Expression()))
	if err != nil || !isErrorClass(r) || !r.Absent().IsZero() {
		return value{}, false
	}
	v := l.classRecv(n.Expression(), l.classInfos[r.Class()])
	return value{x: &ast.SelectorExpr{X: errorPart(v), Sel: ident(field)}, rep: typemap.String}, true
}

// nameAssignment lowers the statement this.name = rhs (n) of a constructor
// of a subclass of Error, if lhs is this.name there: this.Error.Name = v.
func (l *lowerer) nameAssignment(n, lhs, rhs *tsast.Node) ([]ast.Stmt, bool) {
	if lhs.Name().Text() != "name" || skipParens(lhs.Expression()).Kind != tsast.KindThisKeyword {
		return nil, false
	}
	r, err := l.m.ValueOf(l.typeAt(lhs.Expression()))
	if err != nil || !isErrorClass(r) {
		return nil, false
	}
	this := l.expr(lhs.Expression())
	target := &ast.SelectorExpr{X: errorPart(this), Sel: ident("Name")}
	if l.branches(rhs) {
		tmp := l.scope.Fresh("name")
		out := []ast.Stmt{at(l, varDecl(tmp, ident("string"), nil), n)}
		out = append(out, l.deliver(rhs, sink{kind: sinkStore, rep: typemap.String, name: tmp})...)
		return append(out, at(l, assignStmt(target, token.ASSIGN, ident(tmp)), n)), true
	}
	v := l.convert(l.expr(rhs), typemap.String, rhs)
	return []ast.Stmt{at(l, assignStmt(target, token.ASSIGN, l.typed(v, typemap.String, rhs)), n)}, true
}

// errorRef converts v, an error or an object of a subclass of Error, either
// of which may be null or undefined, to a *rt.Error that may be nil.
func (l *lowerer) errorRef(v value, node *tsast.Node) value {
	if v.rep.Kind() == typemap.KindNullish {
		v = value{x: methodCall(v.x, "ValueOr", ident("nil")), rep: v.rep.Elem().OrAbsent(typemap.Undefined), pure: v.pure}
	}
	if v.rep.Kind() == typemap.KindError {
		return v
	}
	return l.convert(v, typemap.Error.OrAbsent(v.rep.Absent()), node)
}

// convertError converts v to the representation to where an rt.Nullish is
// involved and the two are an error and an object of a subclass of Error
// (typemap.Convert handles them as references that may be nil): through
// the reference on the rt.Nullish's side. It reports false for any other
// pair.
func (l *lowerer) convertError(v value, to typemap.Rep, node *tsast.Node) (value, bool) {
	errorish := func(r typemap.Rep) bool {
		if r.Kind() == typemap.KindNullish {
			r = r.Elem()
		}
		return r.Kind() == typemap.KindError || isErrorClass(r)
	}
	if !errorish(v.rep) || !errorish(to) || v.rep.Kind() != typemap.KindNullish && to.Kind() != typemap.KindNullish {
		return value{}, false
	}
	switch {
	case v.rep.Kind() == typemap.KindNullish && to.Kind() == typemap.KindNullish:
		f := l.converter(v.rep.Elem(), to.Elem(), node)
		return value{x: rtCall("MapNullish", v.x, f), rep: to, pure: v.pure}, true
	case v.rep.Kind() == typemap.KindNullish:
		mid := v.rep.Elem().OrAbsent(typemap.Undefined)
		if !to.Absent().IsZero() {
			mid = v.rep.Elem().OrAbsent(to.Absent())
		}
		return l.convert(l.convert(v, mid, node), to, node), true
	default:
		mid := to.Elem().OrAbsent(v.rep.Absent())
		return l.convert(l.convert(v, mid, node), to, node), true
	}
}

// isErrorRep reports whether r is an error, which may be null or undefined.
func isErrorRep(r typemap.Rep) bool {
	if r.Kind() == typemap.KindNullish {
		r = r.Elem()
	}
	return r.Kind() == typemap.KindError
}

// asError returns r, an object of a class or an rt.Nullish of one, as an
// error: the same absent values.
func asError(r typemap.Rep) typemap.Rep {
	if r.Kind() == typemap.KindNullish {
		return typemap.NullishOf(typemap.Error)
	}
	return typemap.Error.OrAbsent(r.Absent())
}

// reportErrorClasses adds the hierarchies of subclasses of Error whose
// fields can be printed to the printed classes, so that their objects have
// the tables with which the runtime reports an uncaught one with its
// properties, as Node.js does (rt.Main). A hierarchy without fields that
// are printed needs none: its report has no properties.
func (l *lowerer) reportErrorClasses() {
	for _, info := range l.classOrder {
		if info.base != nil || !info.cls.IsError() {
			continue
		}
		ok, fields := true, false
		seen := map[any]bool{}
		for _, k := range info.family() {
			for _, f := range k.cls.Fields() {
				if !f.Hidden {
					fields = true
					ok = ok && l.reportableRep(f.Rep, seen)
				}
			}
		}
		if ok && fields {
			l.objs.collectPrinted(classRep(info))
		}
	}
}

// reportableRep reports whether the runtime prints a value of
// representation r as Node.js's util.inspect does: a primitive, null or
// undefined, or an array or object of such (a class's objects, of every
// class of its hierarchy, without its private fields), any of which may be
// null or undefined. Not a function, nor an error, which Node.js prints
// with its stack. seen holds the shapes and classes being checked.
func (l *lowerer) reportableRep(r typemap.Rep, seen map[any]bool) bool {
	switch r.Kind() {
	case typemap.KindFloat64, typemap.KindString, typemap.KindBool,
		typemap.KindUndefined, typemap.KindNull, typemap.KindNullOrUndefined:
		return true
	case typemap.KindOpt, typemap.KindNullish, typemap.KindArray, typemap.KindMap, typemap.KindSet, typemap.KindDict:
		for _, e := range r.Elems() {
			if !l.reportableRep(e, seen) {
				return false
			}
		}
		_, ok := r.NullMask()
		return ok
	case typemap.KindStruct, typemap.KindTuple:
		s := structOf(r)
		if seen[s] {
			return true
		}
		seen[s] = true
		for _, f := range s.Fields() {
			if !l.reportableRep(f.Rep, seen) {
				return false
			}
		}
		return true
	case typemap.KindUnion:
		for _, m := range r.Union().Members() {
			if !l.reportableRep(m, seen) {
				return false
			}
		}
		return true
	case typemap.KindIface:
		if seen[r.Iface()] {
			return true
		}
		seen[r.Iface()] = true
		classes, lits := l.implementers(r.Iface())
		for _, info := range classes {
			if !l.reportableRep(typemap.ClassRep(info.cls), seen) {
				return false
			}
		}
		for _, lit := range lits {
			for _, f := range lit.fields {
				if f.holdsFunction() && !l.printsFunction(lit, f) || !f.holdsFunction() && !l.reportableRep(f.member.Rep, seen) {
					return false
				}
			}
		}
		return true
	case typemap.KindClass:
		c := r.Class()
		if c.IsError() {
			return false
		}
		if seen[c] {
			return true
		}
		seen[c] = true
		classes := []*typemap.Class{c}
		if info := l.classInfos[c]; info != nil {
			for _, d := range info.below() {
				classes = append(classes, d.cls)
			}
		}
		for _, k := range classes {
			for _, f := range k.Fields() {
				if !f.Hidden && !l.reportableRep(f.Rep, seen) {
					return false
				}
			}
		}
		return true
	}
	return false
}
