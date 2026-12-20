package typemap

import (
	"fmt"
	"go/ast"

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
	// UnwrapOpt: rt.Opt[T] to T, as x.Value(). Rule 0, after narrowing
	// T | undefined to T (x !== undefined, assignment of a T, …).
	UnwrapOpt
	// WrapSome: T to rt.Opt[T], as rt.Some[T](x). A T flows into a
	// T | undefined slot.
	WrapSome
	// NoneOf: undefined to rt.Opt[T], as rt.None[T](). The value undefined
	// flows into a T | undefined slot of a value representation.
	NoneOf
	// Nil: undefined to a reference representation, as nil. The value
	// undefined flows into a T | undefined slot of a reference
	// representation.
	Nil
)

var conversionNames = [...]string{
	None:      "none",
	UnwrapOpt: "unwrap-opt",
	WrapSome:  "wrap-some",
	NoneOf:    "none-of",
	Nil:       "nil",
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
// representation and to the slot's.
//
// A to of Undefined (a reference narrowed to undefined) keeps the value as it
// is (None): an rt.Opt that is None, or a nil reference. The expression then
// still has representation from.
func Convert(from, to Rep) (Conversion, bool) {
	switch {
	case from.IsZero() || to.IsZero() || from.Kind() == KindVoid || to.Kind() == KindVoid:
		return 0, false
	case from.Equal(to):
		return None, true
	case to.Kind() == KindUndefined:
		if from.Kind() == KindOpt || from.IsReference() {
			return None, true
		}
	case from.Kind() == KindUndefined:
		if to.Kind() == KindOpt {
			return NoneOf, true
		}
		if to.IsReference() {
			return Nil, true
		}
	case from.Kind() == KindOpt && from.Elem().Equal(to):
		return UnwrapOpt, true
	case to.Kind() == KindOpt && to.Elem().Equal(from):
		return WrapSome, true
	}
	return 0, false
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
//	None       x
//	UnwrapOpt  x.Value()
//	WrapSome   rt.Some[T](x)
//	NoneOf     rt.None[T]()
//	Nil        nil
//
// NoneOf and Nil drop x, which stands for the value undefined: the caller must
// not pass an x whose evaluation has side effects. Apply returns nil for an
// unknown conversion.
func (c Conversion) Apply(x ast.Expr, to Rep) ast.Expr {
	switch c {
	case None:
		return x
	case UnwrapOpt:
		switch x.(type) {
		case *ast.Ident, *ast.SelectorExpr, *ast.CallExpr, *ast.IndexExpr, *ast.IndexListExpr, *ast.ParenExpr:
		default:
			x = &ast.ParenExpr{X: x}
		}
		return &ast.CallExpr{Fun: &ast.SelectorExpr{X: x, Sel: ast.NewIdent("Value")}}
	case WrapSome:
		return &ast.CallExpr{Fun: runtimeType("Some", to.Elem().GoType()), Args: []ast.Expr{x}}
	case NoneOf:
		return &ast.CallExpr{Fun: runtimeType("None", to.Elem().GoType())}
	case Nil:
		return ast.NewIdent("nil")
	}
	return nil
}
