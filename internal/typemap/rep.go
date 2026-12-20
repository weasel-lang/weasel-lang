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
	// KindOpt is rt.Opt[Elem], for T | undefined and T | null where T has
	// a value representation. Absent says which of the two absent values
	// an empty Opt stands for.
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
	// KindNullish is rt.Nullish[Elem], for T | null | undefined: T, a value
	// or a reference representation, or either absent value.
	KindNullish
	// KindNull is the type of the value null itself, as KindUndefined is
	// that of undefined: no Go type, only the type of an expression (the
	// literal null, a reference narrowed to null).
	KindNull
	// KindNullOrUndefined is the type null | undefined, as a reference
	// narrowed by x == null has it. Like KindUndefined it has no Go type.
	KindNullOrUndefined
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
	KindNullish:   "nullish",
	KindNull:      "null",

	KindNullOrUndefined: "null-or-undefined",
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
	elem   *Rep  // KindArray, KindOpt, KindNullish
	params []Rep // KindFunc
	result *Rep  // KindFunc; KindVoid for no result
	// absent is the absent value that an empty Opt or a nil reference
	// stands for: KindUndefined or KindNull, or for a reference that cannot
	// be absent KindInvalid. It is not part of the Go type.
	absent Kind
}

// The representations without components.
var (
	Float64   = Rep{kind: KindFloat64}
	Bool      = Rep{kind: KindBool}
	String    = Rep{kind: KindString}
	Void      = Rep{kind: KindVoid}
	Undefined = Rep{kind: KindUndefined}
	Null      = Rep{kind: KindNull}
	// NullOrUndefined is the representation of an expression of type
	// null | undefined.
	NullOrUndefined = Rep{kind: KindNullOrUndefined}
)

// ArrayOf returns *rt.Array[elem].
func ArrayOf(elem Rep) Rep { return Rep{kind: KindArray, elem: &elem} }

// OptOf returns rt.Opt[elem] for elem | undefined. elem must be a value
// representation.
func OptOf(elem Rep) Rep { return Rep{kind: KindOpt, elem: &elem, absent: KindUndefined} }

// NullOptOf returns rt.Opt[elem] for elem | null: an empty Opt is null. elem
// must be a value representation.
func NullOptOf(elem Rep) Rep { return Rep{kind: KindOpt, elem: &elem, absent: KindNull} }

// NullishOf returns rt.Nullish[elem] for elem | null | undefined. elem is a
// value representation other than an Opt, or a reference that cannot be
// absent.
func NullishOf(elem Rep) Rep {
	elem.absent = KindInvalid
	return Rep{kind: KindNullish, elem: &elem}
}

// OrAbsent returns the reference representation r whose nil stands for the
// absent value a (Undefined or Null), for r | undefined or r | null. For
// any other r or a it returns r unchanged.
func (r Rep) OrAbsent(a Rep) Rep {
	if r.IsReference() && (a.kind == KindUndefined || a.kind == KindNull) {
		r.absent = a.kind
	}
	return r
}

// Absent returns the absent value that an empty Opt or a nil reference of
// representation r stands for: Undefined or Null. It returns the zero Rep
// for a reference that cannot be absent and for other kinds.
func (r Rep) Absent() Rep {
	switch r.absent {
	case KindUndefined:
		return Undefined
	case KindNull:
		return Null
	}
	return Rep{}
}

// FuncOf returns func(params...) result; result Void means no result.
func FuncOf(params []Rep, result Rep) Rep {
	return Rep{kind: KindFunc, params: append([]Rep(nil), params...), result: &result}
}

// Kind returns r's kind.
func (r Rep) Kind() Kind { return r.kind }

// IsZero reports whether r is the zero (invalid) Rep.
func (r Rep) IsZero() bool { return r.kind == KindInvalid }

// Elem returns the element of an Array or the value of an Opt or a Nullish,
// or the zero Rep for other kinds.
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
// needs an rt.Opt: Float64, Bool, String, and Opt and Nullish themselves.
func (r Rep) IsValue() bool {
	switch r.kind {
	case KindFloat64, KindBool, KindString, KindOpt, KindNullish:
		return true
	}
	return false
}

// HasGoType reports whether r has a Go type: every valid kind except Void,
// Undefined, Null and NullOrUndefined.
func (r Rep) HasGoType() bool { return r.IsValue() || r.IsReference() }

// Equal reports whether r and o are the same representation: the same Go
// type, and for an Opt the same absent value. The absent value of a
// reference is not compared: number[] and number[] | null are the same Go
// value, and assignable to each other's slots in both directions as far as
// Go is concerned.
func (r Rep) Equal(o Rep) bool {
	if r.kind != o.kind {
		return false
	}
	switch r.kind {
	case KindOpt:
		return r.absent == o.absent && r.elem.Equal(*o.elem)
	case KindArray, KindNullish:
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
// rt.Nullish[float64], func(float64, *rt.Array[string]) bool. It returns nil if r has no Go type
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
	case KindNullish:
		return runtimeType("Nullish", r.elem.GoType())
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
// or "func(float64) bool". Void, Undefined, Null and NullOrUndefined, which
// have no Go type, print as "void", "undefined", "null" and
// "null-or-undefined", and the zero Rep as "invalid". The absent value of
// an Opt or a reference is not shown; see Describe.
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
	case KindNullish:
		b.WriteString(RuntimePackage + ".Nullish[")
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

// Describe returns r as String does, followed by the absent value of each
// Opt and absent-able reference in it in parentheses, such as
// "rt.Opt[float64](null)" or "*rt.Array[rt.Opt[string](undefined)](null)":
// for tests and internal error messages.
func (r Rep) Describe() string {
	var b strings.Builder
	r.describe(&b)
	return b.String()
}

func (r Rep) describe(b *strings.Builder) {
	switch r.kind {
	case KindArray:
		b.WriteString("*" + RuntimePackage + ".Array[")
		r.elem.describe(b)
		b.WriteString("]")
	case KindOpt:
		b.WriteString(RuntimePackage + ".Opt[")
		r.elem.describe(b)
		b.WriteString("]")
	case KindNullish:
		b.WriteString(RuntimePackage + ".Nullish[")
		r.elem.describe(b)
		b.WriteString("]")
	case KindFunc:
		b.WriteString("func(")
		for i, p := range r.params {
			if i > 0 {
				b.WriteString(", ")
			}
			p.describe(b)
		}
		b.WriteString(")")
		if r.result.HasGoType() {
			b.WriteString(" ")
			r.result.describe(b)
		}
	default:
		b.WriteString(r.kind.String())
	}
	if r.absent != KindInvalid {
		b.WriteString("(" + r.absent.String() + ")")
	}
}
