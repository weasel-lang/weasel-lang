package typemap

import (
	"go/ast"
	"strings"
)

// RuntimePackage is the identifier under which generated Go code imports the
// runtime package (import path weaselgen/rt). GoType qualifies runtime types
// with it.
const RuntimePackage = "rt"

// Kind is the kind of a Go representation.
type Kind int

// The kinds of representation.
const (
	// KindInvalid is the zero Rep's kind: no representation.
	KindInvalid Kind = iota
	// KindFloat64 is float64, for number and numeric literal types.
	KindFloat64
	// KindBool is bool, for boolean, true and false.
	KindBool
	// KindString is string (holding UTF-8), for string, string literal and
	// template literal types.
	KindString
	// KindArray is *rt.Array[Elem], for T[] and readonly T[]. A reference.
	KindArray
	// KindOpt is rt.Opt[Elem], for T | undefined where T has a value
	// representation.
	KindOpt
	// KindFunc is func(Params...) Result, for function types. A reference.
	KindFunc
	// KindVoid is the absence of a result: a function returning void. It
	// has no Go type and appears only as a Func's result (see
	// Mapper.Result).
	KindVoid
	// KindUndefined is the type of the value undefined itself. It has no Go
	// type: it appears only as the type of an expression (see
	// Mapper.ValueOf), such as a reference narrowed to undefined or the
	// literal undefined, for Convert to say how it fits the representation
	// it flows into.
	KindUndefined
)

var kindNames = [...]string{
	KindInvalid:   "invalid",
	KindFloat64:   "float64",
	KindBool:      "bool",
	KindString:    "string",
	KindArray:     "array",
	KindOpt:       "opt",
	KindFunc:      "func",
	KindVoid:      "void",
	KindUndefined: "undefined",
}

func (k Kind) String() string {
	if k >= 0 && int(k) < len(kindNames) {
		return kindNames[k]
	}
	return "Kind(?)"
}

// Rep is the Go representation of a TypeScript type (WSL-A-0003). Reps are
// immutable values; compare them with Equal. The zero Rep is invalid.
type Rep struct {
	kind   Kind
	elem   *Rep  // KindArray, KindOpt
	params []Rep // KindFunc
	result *Rep  // KindFunc; KindVoid for no result
}

// The representations without components.
var (
	Float64   = Rep{kind: KindFloat64}
	Bool      = Rep{kind: KindBool}
	String    = Rep{kind: KindString}
	Void      = Rep{kind: KindVoid}
	Undefined = Rep{kind: KindUndefined}
)

// ArrayOf returns *rt.Array[elem].
func ArrayOf(elem Rep) Rep { return Rep{kind: KindArray, elem: &elem} }

// OptOf returns rt.Opt[elem]. elem must be a value representation.
func OptOf(elem Rep) Rep { return Rep{kind: KindOpt, elem: &elem} }

// FuncOf returns func(params...) result; result Void means no result.
func FuncOf(params []Rep, result Rep) Rep {
	return Rep{kind: KindFunc, params: append([]Rep(nil), params...), result: &result}
}

// Kind returns r's kind.
func (r Rep) Kind() Kind { return r.kind }

// IsZero reports whether r is the zero (invalid) Rep.
func (r Rep) IsZero() bool { return r.kind == KindInvalid }

// Elem returns the element of an Array or the value of an Opt, or the zero
// Rep for other kinds.
func (r Rep) Elem() Rep {
	if r.elem == nil {
		return Rep{}
	}
	return *r.elem
}

// Params returns a Func's parameter representations (a copy).
func (r Rep) Params() []Rep { return append([]Rep(nil), r.params...) }

// Result returns a Func's result representation, Void for no result, or the
// zero Rep for other kinds.
func (r Rep) Result() Rep {
	if r.result == nil {
		return Rep{}
	}
	return *r.result
}

// IsReference reports whether r is a reference representation, whose absent
// value (undefined) is Go's nil: Array and Func. A T | undefined over a
// reference representation is represented by the reference itself.
func (r Rep) IsReference() bool { return r.kind == KindArray || r.kind == KindFunc }

// IsValue reports whether r is a value representation, whose absent value
// needs an rt.Opt: Float64, Bool, String and Opt itself.
func (r Rep) IsValue() bool {
	switch r.kind {
	case KindFloat64, KindBool, KindString, KindOpt:
		return true
	}
	return false
}

// HasGoType reports whether r has a Go type: every valid kind except Void and
// Undefined.
func (r Rep) HasGoType() bool { return r.IsValue() || r.IsReference() }

// Equal reports whether r and o are the same representation.
func (r Rep) Equal(o Rep) bool {
	if r.kind != o.kind {
		return false
	}
	switch r.kind {
	case KindArray, KindOpt:
		return r.elem.Equal(*o.elem)
	case KindFunc:
		if len(r.params) != len(o.params) || !r.result.Equal(*o.result) {
			return false
		}
		for i := range r.params {
			if !r.params[i].Equal(o.params[i]) {
				return false
			}
		}
	}
	return true
}

// GoType returns a new go/ast expression for r's Go type, with runtime types
// qualified by RuntimePackage: float64, *rt.Array[string], rt.Opt[bool],
// func(float64, *rt.Array[string]) bool. It returns nil if r has no Go type
// (see HasGoType). Each call builds fresh nodes, so the result can be placed
// in a syntax tree without sharing.
func (r Rep) GoType() ast.Expr {
	switch r.kind {
	case KindFloat64, KindBool, KindString:
		return ast.NewIdent(r.kind.String())
	case KindArray:
		return &ast.StarExpr{X: runtimeType("Array", r.elem.GoType())}
	case KindOpt:
		return runtimeType("Opt", r.elem.GoType())
	case KindFunc:
		ft := &ast.FuncType{Params: &ast.FieldList{}}
		for _, p := range r.params {
			ft.Params.List = append(ft.Params.List, &ast.Field{Type: p.GoType()})
		}
		if r.result.HasGoType() {
			ft.Results = &ast.FieldList{List: []*ast.Field{{Type: r.result.GoType()}}}
		}
		return ft
	}
	return nil
}

func runtimeType(name string, arg ast.Expr) ast.Expr {
	return &ast.IndexExpr{
		X:     &ast.SelectorExpr{X: ast.NewIdent(RuntimePackage), Sel: ast.NewIdent(name)},
		Index: arg,
	}
}

// String returns r's Go type as gofmt prints it, such as "*rt.Array[float64]"
// or "func(float64) bool". Void and Undefined, which have no Go type, print as
// "void" and "undefined", and the zero Rep as "invalid".
func (r Rep) String() string {
	var b strings.Builder
	r.write(&b)
	return b.String()
}

func (r Rep) write(b *strings.Builder) {
	switch r.kind {
	case KindArray:
		b.WriteString("*" + RuntimePackage + ".Array[")
		r.elem.write(b)
		b.WriteString("]")
	case KindOpt:
		b.WriteString(RuntimePackage + ".Opt[")
		r.elem.write(b)
		b.WriteString("]")
	case KindFunc:
		b.WriteString("func(")
		for i, p := range r.params {
			if i > 0 {
				b.WriteString(", ")
			}
			p.write(b)
		}
		b.WriteString(")")
		if r.result.HasGoType() {
			b.WriteString(" ")
			r.result.write(b)
		}
	default:
		b.WriteString(r.kind.String())
	}
}
