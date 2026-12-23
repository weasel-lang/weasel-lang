package typemap

import (
	"fmt"
	"go/ast"
	"go/token"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
)

// Conversion is the code to insert where a Go value of one representation is
// used as another: Rule 0 of WSL-A-0003 (a reference to a variable converts
// from its declared type to its narrowed type), and values flowing into a
// slot of a different representation (an assignment, an argument, a return).
// The checker has proved every conversion safe.
type Conversion int

// The conversions. Convert says which one applies; Apply builds it.
const (
	// None: the value is used as it is.
	None Conversion = iota
	// UnwrapOpt: rt.Opt[T] or rt.Nullish[T] to T, as x.Value(). Rule 0,
	// after narrowing T | undefined to T (x !== undefined, assignment of a
	// T, …).
	UnwrapOpt
	// WrapSome: T to rt.Opt[T], as rt.Some[T](x). A T flows into a
	// T | undefined slot.
	WrapSome
	// NoneOf: undefined or null to rt.Opt[T], as rt.None[T](). The value
	// undefined (null) flows into a T | undefined (T | null) slot of a
	// value representation.
	NoneOf
	// Nil: undefined or null to a reference representation, as nil. The
	// value flows into a T | undefined or T | null slot of a reference
	// representation.
	Nil
	// WrapNullish: T to rt.Nullish[T], as rt.NullishOf[T](x).
	WrapNullish
	// NullishNull: null to rt.Nullish[T], as rt.NullishNull[T]().
	NullishNull
	// NullishUndefined: undefined to rt.Nullish[T], as
	// rt.NullishUndefined[T]().
	NullishUndefined
	// OptOrNull: an rt.Opt[T] for T | null to rt.Nullish[T], as
	// x.OrNull().
	OptOrNull
	// OptOrUndefined: an rt.Opt[T] for T | undefined to rt.Nullish[T], as
	// x.OrUndefined().
	OptOrUndefined
	// RefOrNull: a reference for R | null to rt.Nullish[R], as
	// rt.RefOrNull(x): nil is null.
	RefOrNull
	// RefOrUndefined: a reference for R | undefined to rt.Nullish[R], as
	// rt.RefOrUndefined(x): nil is undefined.
	RefOrUndefined
	// NullishOpt: rt.Nullish[T] to an rt.Opt[T], as x.Opt(). Rule 0, after
	// narrowing T | null | undefined to T | null or T | undefined: either
	// absent value, of which the checker has proved only one possible, is
	// the empty Opt.
	NullishOpt
	// NullishRef: rt.Nullish[R] to the reference R that may be absent, as
	// x.ValueOr(nil). Rule 0, after narrowing R | null | undefined to
	// R | null or R | undefined.
	NullishRef
	// AssertError: Go any (a catch binding of type unknown) to *rt.Error, as
	// rt.AsError(x). Rule 0, after narrowing the binding with
	// e instanceof Error (or TypeError, RangeError).
	AssertError
	// Upcast: an object of a class to one of its base classes, *D to *B,
	// as &x.B: the base's part of the object, which Go's embedding puts in
	// the subclass's struct (WSL-T-0035). x is not nil.
	Upcast
	// UpcastNullable: Upcast of a value that may be nil, into a slot that
	// may be: func() *B { if o := x; o != nil { return &o.B }; return nil }().
	UpcastNullable
	// Downcast: an object of a class to one of its subclasses, *B to *D,
	// as asD(x.self): the conversion of the hierarchy's most-derived object
	// (see Class.SetCastName). Rule 0, after the checker has narrowed the
	// value to the subclass (x instanceof D), and the result of a method
	// returning this; x is not nil.
	Downcast
	// DowncastNullable: Downcast of a value that may be nil, into a slot
	// that may be: func() *D { if o := x; o != nil { return asD(o.self) };
	// return nil }().
	DowncastNullable
	// ErrorUpcast: an object of a subclass of Error to *rt.Error, as
	// &x.Error: the rt.Error that the root of its hierarchy embeds
	// (WSL-T-0036). x is not nil.
	ErrorUpcast
	// ErrorUpcastNullable: ErrorUpcast of a value that may be nil, into a
	// slot that may be: func() *rt.Error { if o := x; o != nil { return
	// &o.Error }; return nil }().
	ErrorUpcastNullable
	// ErrorDowncast: an *rt.Error to an object of a subclass of Error, as
	// asD(x.Self()): the object that the error is part of (rt.Error.Self),
	// converted by the class's cast function. Rule 0, after the checker has
	// narrowed the value to the subclass (x instanceof D). Self is nil-safe,
	// and so is the cast, so x may be nil.
	ErrorDowncast
	// AssertClass: Go any (a catch binding of type unknown) to an object of
	// a subclass of Error, as asD(x). Rule 0, after narrowing the binding
	// with e instanceof D: the thrown value is the object itself (see
	// rt.Throw).
	AssertClass
	// IfaceToClass: a value of a behavioural interface to an object of a
	// class, as asD(x) for a class with a cast function (a class of a
	// hierarchy, see Class.SetCastName), else rt.As[*D](x). Rule 0, after
	// the checker has narrowed the value with x instanceof D: the interface
	// value holds the most-derived object (WSL-T-0037). Both are nil for
	// a nil x.
	IfaceToClass
	// ToUnion: an object of a member of a union of object types (or of a
	// subclass of a member class), or a value of a union whose members the
	// union includes (Union.Includes), to a value of the union
	// (WSL-T-0038): U(x) for a data shape, a class without a hierarchy and
	// a union; x.self.(U), the most-derived object, for a class of a
	// hierarchy. A nil union value converts to nil; an object x is not nil.
	ToUnion
	// ToUnionNullable: ToUnion of an object that may be nil, into a slot
	// that may be: func() U { if o := x; o != nil { return U(o) }; return
	// nil }() (o.self.(U) for a class of a hierarchy), since Go's U(o) of a
	// nil pointer is not a nil U.
	ToUnionNullable
	// SelfToUnion and SelfToUnionNullable: ToUnion and ToUnionNullable of
	// an object of a class of a hierarchy: x.self.(U), the most-derived
	// object.
	SelfToUnion
	SelfToUnionNullable
	// FromUnion: a value of a union of object types to one of its members,
	// or to a union of some of its members. Rule 0, after the checker has
	// narrowed the value (by its discriminant, with 'in' or instanceof):
	// rt.Narrow[T](x) for a data shape, a class without a hierarchy or a
	// union: a type assertion that gives nil for a nil x and traps, rather
	// than panic, if a narrowing that a call has invalidated (WSL-T-0026)
	// is wrong; asC(x) for a class of a hierarchy, also where the union's
	// members are all subclasses of it (a value of Dog | Cat into an
	// Animal slot).
	FromUnion // ToMixed: a number, string or boolean to a mixed union of primitives
	// (Go any), as any(x).
	ToMixed
	// NullToMixed: null to a mixed union, as rt.Null. (Undefined is Nil.)
	NullToMixed
	// OptToMixed: an rt.Opt for T | undefined to a mixed union, as
	// rt.OptAny(x): nil where it is empty.
	OptToMixed
	// NullOptToMixed: an rt.Opt for T | null to a mixed union, as
	// rt.NullOptAny(x): rt.Null where it is empty.
	NullOptToMixed
	// NullishToMixed: an rt.Nullish[T] to a mixed union, as
	// rt.NullishAny(x).
	NullishToMixed
	// Unbox: a mixed union to one of its members, as rt.Unbox[T](x). Rule
	// 0, after the checker has narrowed the value (typeof x === "string").
	// It traps, rather than panic, if a narrowing that a call has
	// invalidated (WSL-T-0026) is wrong.
	Unbox
	// UnboxOpt: a mixed union to an rt.Opt[T], as rt.UnboxOpt[T](x). Rule
	// 0, after narrowing to T | undefined or T | null.
	UnboxOpt
	// UnboxNullish: a mixed union to an rt.Nullish[T], as
	// rt.UnboxNullish[T](x). Rule 0, after narrowing to
	// T | null | undefined.
	UnboxNullish
)

var conversionNames = [...]string{
	None:      "none",
	UnwrapOpt: "unwrap-opt",
	WrapSome:  "wrap-some",
	NoneOf:    "none-of",
	Nil:       "nil",

	WrapNullish:      "wrap-nullish",
	NullishNull:      "nullish-null",
	NullishUndefined: "nullish-undefined",
	OptOrNull:        "opt-or-null",
	OptOrUndefined:   "opt-or-undefined",
	RefOrNull:        "ref-or-null",
	RefOrUndefined:   "ref-or-undefined",
	NullishOpt:       "nullish-opt",
	NullishRef:       "nullish-ref",
	AssertError:      "assert-error",
	Upcast:           "upcast",
	UpcastNullable:   "upcast-nullable",
	Downcast:         "downcast",
	DowncastNullable: "downcast-nullable",

	ErrorUpcast:         "error-upcast",
	ErrorUpcastNullable: "error-upcast-nullable",
	ErrorDowncast:       "error-downcast",
	AssertClass:         "assert-class",
	IfaceToClass:        "iface-to-class",
	ToUnion:             "to-union",
	ToUnionNullable:     "to-union-nullable",
	SelfToUnion:         "self-to-union",
	SelfToUnionNullable: "self-to-union-nullable",
	FromUnion:           "from-union",
	ToMixed:             "to-mixed",
	NullToMixed:         "null-to-mixed",
	OptToMixed:          "opt-to-mixed",
	NullOptToMixed:      "null-opt-to-mixed",
	NullishToMixed:      "nullish-to-mixed",
	Unbox:               "unbox",
	UnboxOpt:            "unbox-opt",
	UnboxNullish:        "unbox-nullish",
}

func (c Conversion) String() string {
	if c >= 0 && int(c) < len(conversionNames) {
		return conversionNames[c]
	}
	return "Conversion(?)"
}

// Convert returns the conversion that turns a Go value of representation from
// into representation to, and false if there is none: a combination that the
// checker should not have allowed, or that weasel-ts cannot convert yet (such
// as between Func representations that differ), which lowering reports as an
// internal error.
//
// For Rule 0, from is the declared representation (Mapper.Of of the declared
// type) and to the narrowed one (Mapper.ValueOf of the type at the
// reference). For a value flowing into a slot, from is the value's
// representation and to the slot's. Where the two have one Go type, there is a
// conversion (None) only if from Fits to: an array does not convert to one
// whose elements have a wider type, unless that is readonly (see alias.go).
//
// A to of Undefined, Null or NullOrUndefined (a reference narrowed to an
// absent value) keeps the value as it is (None): an empty rt.Opt, a nil
// reference or an absent rt.Nullish. The expression then still has
// representation from.
//
// The absent value of an Opt or reference decides between conversions
// into an rt.Nullish (OptOrNull or OptOrUndefined), and an Opt for null and
// one for undefined do not convert into each other, nor does null flow into
// a T | undefined slot or undefined into a T | null one.
func Convert(from, to Rep) (Conversion, bool) {
	switch {
	case from.IsZero() || to.IsZero() || from.Kind() == KindVoid || to.Kind() == KindVoid:
		return 0, false
	case from.Fits(to):
		return None, true
	case to.Kind() == KindUndefined || to.Kind() == KindNull || to.Kind() == KindNullOrUndefined:
		if from.Kind() == KindOpt || from.Kind() == KindNullish || from.IsReference() || from.Kind() == KindMixed {
			return None, true
		}
	case from.Kind() == KindUndefined || from.Kind() == KindNull:
		switch {
		case to.Kind() == KindMixed && from.Kind() == KindNull:
			return NullToMixed, true
		case to.Kind() == KindMixed:
			return Nil, true
		case to.Kind() == KindNullish && from.Kind() == KindNull:
			return NullishNull, true
		case to.Kind() == KindNullish:
			return NullishUndefined, true
		case to.Kind() == KindOpt && to.absent == from.Kind():
			return NoneOf, true
		case to.IsReference() && to.absent != oppositeAbsent(from.Kind()):
			return Nil, true
		}
	case from.Kind() == KindUnknown && to.Kind() == KindError:
		return AssertError, true
	case from.Kind() == KindUnknown && to.Kind() == KindClass && to.class.IsError():
		return AssertClass, true
	case from.Kind() == KindClass && to.Kind() == KindError && from.class.IsError():
		if from.absent != KindInvalid && to.absent != KindInvalid {
			return ErrorUpcastNullable, true
		}
		return ErrorUpcast, true
	case from.Kind() == KindError && to.Kind() == KindClass && to.class.IsError():
		return ErrorDowncast, true
	case from.Kind() == KindClass && to.Kind() == KindClass:
		nullable := from.absent != KindInvalid && to.absent != KindInvalid
		switch {
		case from.class.Inherits(to.class) && nullable:
			return UpcastNullable, true
		case from.class.Inherits(to.class):
			return Upcast, true
		case to.class.Inherits(from.class) && nullable:
			return DowncastNullable, true
		case to.class.Inherits(from.class):
			return Downcast, true
		}
	case from.Kind() == KindIface && to.Kind() == KindIface:
		if from.iface.Implements(to.iface) {
			return None, true
		}
	case from.Kind() == KindIface && to.Kind() == KindClass:
		return IfaceToClass, true
	case to.Kind() == KindUnion && (from.Kind() == KindStruct || from.Kind() == KindClass):
		if !to.union.Covers(from.present()) {
			return 0, false
		}
		self := from.kind == KindClass && from.class.cast != ""
		switch {
		case from.absent != KindInvalid && to.absent != KindInvalid && self:
			return SelfToUnionNullable, true
		case from.absent != KindInvalid && to.absent != KindInvalid:
			return ToUnionNullable, true
		case self:
			return SelfToUnion, true
		}
		return ToUnion, true
	case from.Kind() == KindUnion && to.Kind() == KindUnion:
		if to.union.Includes(from.union) {
			return ToUnion, true
		}
		return FromUnion, true
	case from.Kind() == KindUnion && to.Kind() == KindStruct:
		if from.union.Covers(to.present()) {
			return FromUnion, true
		}
	case from.Kind() == KindUnion && to.Kind() == KindClass:
		switch {
		case to.class.cast != "":
			// A class of a hierarchy: a member, a subclass of one, or a
			// base class of every member.
			return FromUnion, true
		case from.union.Covers(to.present()):
			return FromUnion, true
		}
	case to.Kind() == KindMixed:
		switch from.Kind() {
		case KindFloat64, KindString, KindBool:
			return ToMixed, true
		case KindOpt:
			if from.absent == KindNull {
				return NullOptToMixed, true
			}
			return OptToMixed, true
		case KindNullish:
			if from.Elem().IsValue() {
				return NullishToMixed, true
			}
		}
	case from.Kind() == KindMixed:
		switch to.Kind() {
		case KindFloat64, KindString, KindBool:
			return Unbox, true
		case KindOpt:
			return UnboxOpt, true
		case KindNullish:
			if to.Elem().IsValue() {
				return UnboxNullish, true
			}
		}
	case from.Kind() == KindOpt && from.Elem().Fits(to):
		return UnwrapOpt, true
	case to.Kind() == KindOpt && from.Fits(to.Elem()):
		return WrapSome, true
	case to.Kind() == KindNullish:
		switch {
		case from.Kind() == KindOpt && from.Elem().Fits(to.Elem()) && from.absent == KindNull:
			return OptOrNull, true
		case from.Kind() == KindOpt && from.Elem().Fits(to.Elem()):
			return OptOrUndefined, true
		case from.IsReference() && from.Fits(to.Elem()) && from.absent == KindNull:
			return RefOrNull, true
		case from.IsReference() && from.Fits(to.Elem()) && from.absent == KindUndefined:
			return RefOrUndefined, true
		case from.Fits(to.Elem()):
			return WrapNullish, true
		}
	case from.Kind() == KindNullish:
		switch {
		case to.IsReference() && from.Elem().Fits(to) && to.absent != KindInvalid:
			return NullishRef, true
		case from.Elem().Fits(to):
			return UnwrapOpt, true
		case to.Kind() == KindOpt && from.Elem().Fits(to.Elem()):
			return NullishOpt, true
		}
	}
	return 0, false
}

// oppositeAbsent returns null for undefined and undefined for null.
func oppositeAbsent(k Kind) Kind {
	if k == KindNull {
		return KindUndefined
	}
	return KindNull
}

// Conversion maps the TypeScript types from and to with ValueOf and returns
// the conversion between their representations (see Convert). For Rule 0,
// from is the declared type of a variable or parameter (Checker.TypeOfSymbol)
// and to its narrowed type at a reference (Checker.TypeAtLocation).
//
// The error is an *Unsupported if either type has no representation, and a
// plain error if there is no conversion between them.
func (m *Mapper) Conversion(from, to tsc.Type) (Conversion, error) {
	f, err := m.ValueOf(from)
	if err != nil {
		return 0, err
	}
	t, err := m.ValueOf(to)
	if err != nil {
		return 0, err
	}
	conv, ok := Convert(f, t)
	if !ok {
		return 0, fmt.Errorf("no conversion from %s (%s) to %s (%s)", m.c.TypeToString(from), f, m.c.TypeToString(to), t)
	}
	return conv, nil
}

// Apply returns the Go expression that converts x, of the representation that
// Convert was given as from, to representation to:
//
//	None              x
//	UnwrapOpt         x.Value()
//	WrapSome          rt.Some[T](x)
//	NoneOf            rt.None[T]()
//	Nil               nil
//	WrapNullish       rt.NullishOf[T](x)
//	NullishNull       rt.NullishNull[T]()
//	NullishUndefined  rt.NullishUndefined[T]()
//	OptOrNull         x.OrNull()
//	OptOrUndefined    x.OrUndefined()
//	RefOrNull         rt.RefOrNull(x)
//	RefOrUndefined    rt.RefOrUndefined(x)
//	NullishOpt        x.Opt()
//	NullishRef        x.ValueOr(nil)
//	AssertError       rt.AsError(x)
//	Upcast            &x.B
//	UpcastNullable    func() *B { if o := x; o != nil { return &o.B }; return nil }()
//	Downcast          asD(x.self)
//	DowncastNullable  func() *D { if o := x; o != nil { return asD(o.self) }; return nil }()
//	ErrorUpcast       &x.Error
//	ErrorUpcastNullable func() *rt.Error { if o := x; o != nil { return &o.Error }; return nil }()
//	ErrorDowncast     asD(x.Self())
//	AssertClass       asD(x)
//	IfaceToClass      asD(x), or rt.As[*D](x)
//	ToUnion           U(x)
//	ToUnionNullable   func() U { if o := x; o != nil { return U(o) }; return nil }()
//	SelfToUnion       x.self.(U)
//	SelfToUnionNullable func() U { if o := x; o != nil { return o.self.(U) }; return nil }()
//	FromUnion         rt.Narrow[T](x), or asC(x)
//	ToMixed           any(x)
//	NullToMixed         rt.Null
//	OptToMixed        rt.OptAny(x)
//	NullOptToMixed    rt.NullOptAny(x)
//	NullishToMixed    rt.NullishAny(x)
//	Unbox             rt.Unbox[T](x)
//	UnboxOpt          rt.UnboxOpt[T](x)
//	UnboxNullish      rt.UnboxNullish[T](x)
//
// NoneOf, Nil, NullishNull and NullishUndefined drop x, which stands for an
// absent value: the caller must not pass an x whose evaluation has side
// effects. Apply returns nil for an unknown conversion.
func (c Conversion) Apply(x ast.Expr, to Rep) ast.Expr {
	switch c {
	case None:
		return x
	case UnwrapOpt:
		return method(x, "Value")
	case WrapSome:
		return &ast.CallExpr{Fun: runtimeType("Some", to.Elem().GoType()), Args: []ast.Expr{x}}
	case NoneOf:
		return &ast.CallExpr{Fun: runtimeType("None", to.Elem().GoType())}
	case Nil:
		return ast.NewIdent("nil")
	case WrapNullish:
		return &ast.CallExpr{Fun: runtimeType("NullishOf", to.Elem().GoType()), Args: []ast.Expr{x}}
	case NullishNull:
		return &ast.CallExpr{Fun: runtimeType("NullishNull", to.Elem().GoType())}
	case NullishUndefined:
		return &ast.CallExpr{Fun: runtimeType("NullishUndefined", to.Elem().GoType())}
	case OptOrNull:
		return method(x, "OrNull")
	case OptOrUndefined:
		return method(x, "OrUndefined")
	case RefOrNull, RefOrUndefined:
		name := "RefOrNull"
		if c == RefOrUndefined {
			name = "RefOrUndefined"
		}
		return &ast.CallExpr{Fun: &ast.SelectorExpr{X: ast.NewIdent(RuntimePackage), Sel: ast.NewIdent(name)}, Args: []ast.Expr{x}}
	case NullishOpt:
		return method(x, "Opt")
	case NullishRef:
		return method(x, "ValueOr", ast.NewIdent("nil"))
	case AssertError:
		return &ast.CallExpr{Fun: &ast.SelectorExpr{X: ast.NewIdent(RuntimePackage), Sel: ast.NewIdent("AsError")}, Args: []ast.Expr{x}}
	case Upcast:
		return upcast(x, to.class)
	case Downcast:
		return downcast(x, to.class)
	case ErrorUpcast:
		return errorPart(x)
	case ErrorDowncast:
		return &ast.CallExpr{Fun: ast.NewIdent(to.class.CastName()), Args: []ast.Expr{method(x, "Self")}}
	case AssertClass:
		return &ast.CallExpr{Fun: ast.NewIdent(to.class.CastName()), Args: []ast.Expr{x}}
	case IfaceToClass:
		if to.class.cast != "" {
			return &ast.CallExpr{Fun: ast.NewIdent(to.class.CastName()), Args: []ast.Expr{x}}
		}
		return &ast.CallExpr{Fun: runtimeType("As", to.GoType()), Args: []ast.Expr{x}}
	case ToUnion, SelfToUnion:
		return toUnion(x, to, c == SelfToUnion)
	case ToMixed:
		if isIntLiteral(x) {
			// An untyped integer constant would be an int in an any.
			x = &ast.CallExpr{Fun: ast.NewIdent("float64"), Args: []ast.Expr{x}}
		}
		return &ast.CallExpr{Fun: ast.NewIdent("any"), Args: []ast.Expr{x}}
	case NullToMixed:
		return &ast.SelectorExpr{X: ast.NewIdent(RuntimePackage), Sel: ast.NewIdent("Null")}
	case OptToMixed, NullOptToMixed, NullishToMixed:
		name := map[Conversion]string{OptToMixed: "OptAny", NullOptToMixed: "NullOptAny", NullishToMixed: "NullishAny"}[c]
		return &ast.CallExpr{Fun: &ast.SelectorExpr{X: ast.NewIdent(RuntimePackage), Sel: ast.NewIdent(name)}, Args: []ast.Expr{x}}
	case Unbox:
		return &ast.CallExpr{Fun: runtimeType("Unbox", to.GoType()), Args: []ast.Expr{x}}
	case UnboxOpt, UnboxNullish:
		name := "UnboxOpt"
		if c == UnboxNullish {
			name = "UnboxNullish"
		}
		return &ast.CallExpr{Fun: runtimeType(name, to.Elem().GoType()), Args: []ast.Expr{x}}
	case FromUnion:
		if to.kind == KindClass && to.class.cast != "" {
			return &ast.CallExpr{Fun: ast.NewIdent(to.class.CastName()), Args: []ast.Expr{x}}
		}
		return &ast.CallExpr{Fun: runtimeType("Narrow", to.GoType()), Args: []ast.Expr{x}}
	case ToUnionNullable, SelfToUnionNullable:
		body := []ast.Stmt{
			&ast.IfStmt{
				Init: &ast.AssignStmt{Lhs: []ast.Expr{ast.NewIdent("o")}, Tok: token.DEFINE, Rhs: []ast.Expr{x}},
				Cond: &ast.BinaryExpr{X: ast.NewIdent("o"), Op: token.NEQ, Y: ast.NewIdent("nil")},
				Body: &ast.BlockStmt{List: []ast.Stmt{&ast.ReturnStmt{Results: []ast.Expr{toUnion(ast.NewIdent("o"), to, c == SelfToUnionNullable)}}}},
			},
			&ast.ReturnStmt{Results: []ast.Expr{ast.NewIdent("nil")}},
		}
		typ := &ast.FuncType{Params: &ast.FieldList{}, Results: &ast.FieldList{List: []*ast.Field{{Type: to.GoType()}}}}
		return &ast.CallExpr{Fun: &ast.FuncLit{Type: typ, Body: &ast.BlockStmt{List: body}}}
	case UpcastNullable, DowncastNullable, ErrorUpcastNullable:
		o := ast.NewIdent("o")
		var conv ast.Expr
		switch c {
		case UpcastNullable:
			conv = upcast(o, to.class)
		case DowncastNullable:
			conv = downcast(o, to.class)
		default:
			conv = errorPart(o)
		}
		body := []ast.Stmt{
			&ast.IfStmt{
				Init: &ast.AssignStmt{Lhs: []ast.Expr{ast.NewIdent("o")}, Tok: token.DEFINE, Rhs: []ast.Expr{x}},
				Cond: &ast.BinaryExpr{X: ast.NewIdent("o"), Op: token.NEQ, Y: ast.NewIdent("nil")},
				Body: &ast.BlockStmt{List: []ast.Stmt{&ast.ReturnStmt{Results: []ast.Expr{conv}}}},
			},
			&ast.ReturnStmt{Results: []ast.Expr{ast.NewIdent("nil")}},
		}
		typ := &ast.FuncType{Params: &ast.FieldList{}, Results: &ast.FieldList{List: []*ast.Field{{Type: to.GoType()}}}}
		return &ast.CallExpr{Fun: &ast.FuncLit{Type: typ, Body: &ast.BlockStmt{List: body}}}
	}
	return nil
}

// isIntLiteral reports whether x is an integer literal, negated or not.
func isIntLiteral(x ast.Expr) bool {
	if u, ok := x.(*ast.UnaryExpr); ok && u.Op == token.SUB {
		x = u.X
	}
	lit, ok := x.(*ast.BasicLit)
	return ok && lit.Kind == token.INT
}

// toUnion returns x, a present object or a union value, as a value of the
// union of to: with self (an object of a class of a hierarchy) its
// most-derived object, x.self.(U), else U(x).
func toUnion(x ast.Expr, to Rep, self bool) ast.Expr {
	if self {
		return &ast.TypeAssertExpr{X: &ast.SelectorExpr{X: primary(x), Sel: ast.NewIdent(SelfField)}, Type: to.union.TypeName()}
	}
	return &ast.CallExpr{Fun: to.union.TypeName(), Args: []ast.Expr{x}}
}

// upcast returns &x.B, the part of the object x (a pointer to a struct of
// a subclass of b) that is b's struct.
func upcast(x ast.Expr, b *Class) ast.Expr {
	return &ast.UnaryExpr{Op: token.AND, X: &ast.SelectorExpr{X: primary(x), Sel: b.TypeName().(*ast.Ident)}}
}

// errorPart returns &x.Error, the rt.Error inside the object x of a
// subclass of Error.
func errorPart(x ast.Expr) ast.Expr {
	return &ast.UnaryExpr{Op: token.AND, X: &ast.SelectorExpr{X: primary(x), Sel: ast.NewIdent(ErrorField)}}
}

// downcast returns asD(x.self): the object x (a pointer to the struct of a
// base class of d) as d's.
func downcast(x ast.Expr, d *Class) ast.Expr {
	return &ast.CallExpr{Fun: ast.NewIdent(d.CastName()), Args: []ast.Expr{&ast.SelectorExpr{X: primary(x), Sel: ast.NewIdent(SelfField)}}}
}

// primary returns x, in parentheses unless it is a primary expression.
func primary(x ast.Expr) ast.Expr {
	switch x.(type) {
	case *ast.Ident, *ast.SelectorExpr, *ast.CallExpr, *ast.IndexExpr, *ast.IndexListExpr, *ast.ParenExpr:
		return x
	}
	return &ast.ParenExpr{X: x}
}

// method returns x.name(args...), with x in parentheses unless it is a
// primary expression.
func method(x ast.Expr, name string, args ...ast.Expr) ast.Expr {
	switch x.(type) {
	case *ast.Ident, *ast.SelectorExpr, *ast.CallExpr, *ast.IndexExpr, *ast.IndexListExpr, *ast.ParenExpr:
	default:
		x = &ast.ParenExpr{X: x}
	}
	return &ast.CallExpr{Fun: &ast.SelectorExpr{X: x, Sel: ast.NewIdent(name)}, Args: args}
}
