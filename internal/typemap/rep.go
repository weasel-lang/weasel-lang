package typemap

import (
	"fmt"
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
	// If HasRest, the last parameter is a rest parameter: an *rt.Array that
	// the caller builds from the remaining arguments.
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
	// KindError is *rt.Error, for the standard library's Error, TypeError
	// and RangeError (and unions of them). A reference.
	KindError
	// KindUnknown is Go any, for the type unknown of a catch binding
	// (WSL-A-0003): an interface holding the caught value, which in the
	// subset is always an *rt.Error. Mapper.ValueOf gives it for an
	// expression of type unknown; Of does not, since unknown is supported
	// only as the type of a catch binding, which the lowering declares
	// itself.
	KindUnknown
	// KindStruct is *S, for a data shape: an interface, type alias or
	// object type literal with only properties, and the type of an object
	// literal (WSL-A-0003 rule 2). Shape says which struct. A reference.
	KindStruct
	// KindClass is *C, for the instance type of a class the program
	// declares (WSL-A-0003 Classes). Class says which class. A reference.
	KindClass
	// KindIface is the Go interface I of a behavioural interface
	// (WSL-A-0003 rule 1). Iface says which. A reference: nil is absent.
	KindIface
	// KindUnion is the Go interface of a union of object types (WSL-A-0003
	// rule 4): data shapes and classes. Union says which. A reference: nil
	// is absent.
	KindUnion
	// KindNever is the type never of a parameter (x: never, as in
	// assertNever): a function that the checker proves is never called
	// with a value. Its Go type is rt.Never, and the lowering never reads
	// it.
	KindNever
	// KindMixed is Go any, for a mixed union of primitives (string |
	// number, number | boolean | null, "a" | 1, …; WSL-A-0003 "Other
	// unions"): the any holds each member's own representation, a float64,
	// string or bool, with nil for undefined and rt.Null for null. Every
	// mixed union has this one representation, whatever its members, so
	// values move between mixed unions unchanged, and Go's == on two of
	// them is JavaScript's ===.
	KindMixed
	// KindTuple is *S, for a tuple type [A, B] of a fixed number of
	// elements: a struct with a field per element. Tuple says which struct.
	// A reference. It is a kind of its own, apart from KindStruct, because a
	// tuple is an array to JavaScript, not an object with named properties.
	KindTuple
	// KindMap is *rt.Map[Key, Elem], for Map<K, V> and ReadonlyMap<K, V>. A
	// reference.
	KindMap
	// KindSet is *rt.Set[Elem], for Set<T> and ReadonlySet<T>. A reference.
	KindSet
	// KindDict is *rt.Dict[Elem], for Record<string, T> and an object type
	// whose only member is an index signature [key: string]: T. A reference.
	KindDict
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
	KindError:           "error",
	KindUnknown:         "unknown",
	KindStruct:          "struct",
	KindClass:           "class",
	KindIface:           "iface",
	KindUnion:           "union",
	KindNever:           "never",
	KindMixed:           "mixed",
	KindTuple:           "tuple",
	KindMap:             "map",
	KindSet:             "set",
	KindDict:            "dict",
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
	elem   *Rep  // KindArray, KindOpt, KindNullish, KindMap (value), KindSet, KindDict
	params []Rep // KindFunc; KindMap: the key
	result *Rep  // KindFunc; KindVoid for no result
	// rest says the last parameter of a Func is a rest parameter.
	rest bool
	// absent is the absent value that an empty Opt or a nil reference
	// stands for: KindUndefined or KindNull, or for a reference that cannot
	// be absent KindInvalid. It is not part of the Go type.
	absent Kind
	// shape is the struct of a KindStruct or a KindTuple: one per
	// structure, shared by every Rep of it (see Shape).
	shape *Shape
	// class is the class of a KindClass.
	class *Class
	// iface is the interface of a KindIface.
	iface *Iface
	// union is the union of a KindUnion.
	union *Union
	// mixed is the set of members of a KindMixed (see MixedOf). It is not
	// part of the Go type.
	mixed MixedMembers
	// literals are the literal types of the key and the value of a KindMap,
	// or of the value of a KindSet (see MapOf). They are not part of the Go
	// type.
	literals [2]string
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
	// Error is *rt.Error, the representation of Error, TypeError and
	// RangeError.
	Error = Rep{kind: KindError}
	// Unknown is Go any, the representation of a catch binding of type
	// unknown.
	Unknown = Rep{kind: KindUnknown}
	// Never is rt.Never, the representation of a parameter of type never.
	Never = Rep{kind: KindNever}
)

// MixedMembers is a set of the members of a mixed union of primitives: the
// primitive types, and the absent values, that its values can be.
type MixedMembers uint8

// The members of a mixed union.
const (
	MixedNumber MixedMembers = 1 << iota
	MixedString
	MixedBoolean
	MixedUndefined
	MixedNull
)

var mixedNames = [...]string{"number", "string", "boolean", "undefined", "null"}

// String returns the members separated by "|", as "number|string|null".
func (s MixedMembers) String() string {
	var parts []string
	for i, name := range mixedNames {
		if s&(1<<i) != 0 {
			parts = append(parts, name)
		}
	}
	return strings.Join(parts, "|")
}

// MixedOf returns the representation of a mixed union of primitives with
// the members s: Go any. Every mixed union has the same Go type and the
// same encoding of each member, so Equal does not compare the members;
// they are part of a data shape's structure (see shapeKey), so that an
// object is never seen through a type that leaves out a member it may
// hold.
func MixedOf(s MixedMembers) Rep { return Rep{kind: KindMixed, mixed: s} }

// Members returns the members of a Mixed representation.
func (r Rep) Members() MixedMembers { return r.mixed }

// ArrayOf returns *rt.Array[elem].
func ArrayOf(elem Rep) Rep { return Rep{kind: KindArray, elem: &elem} }

// MapOf returns *rt.Map[key, value]. keyLiteral and valueLiteral are the
// literal types of the key and the value, or "" (see Field.Literal). They
// are part of the representation, as are the members of a mixed union and
// the absent values of a reference in the key or the value: a map can be
// written through each of its types, so a Map<"a" | "b", number> used as a
// Map<string, number>, which TypeScript allows, could get a key that its
// other type leaves out. Equal tells such maps apart, and rule 5 of
// WSL-A-0003 rejects the assignment.
func MapOf(key, value Rep, keyLiteral, valueLiteral string) Rep {
	return Rep{kind: KindMap, params: []Rep{key}, elem: &value, literals: [2]string{keyLiteral, valueLiteral}}
}

// SetOf returns *rt.Set[value]; literal is the literal type of the value, or
// "" (see MapOf).
func SetOf(value Rep, literal string) Rep {
	return Rep{kind: KindSet, elem: &value, literals: [2]string{literal}}
}

// DictOf returns *rt.Dict[value]; literal is the literal type of the value,
// or "" (see MapOf).
func DictOf(value Rep, literal string) Rep {
	return Rep{kind: KindDict, elem: &value, literals: [2]string{literal}}
}

// Key returns the key of a Map, or the zero Rep for other kinds.
func (r Rep) Key() Rep {
	if r.kind != KindMap {
		return Rep{}
	}
	return r.params[0]
}

// Elems returns the representations of the values that a value of an Array,
// an Opt, a Nullish, a Map (its keys and its values), a Set or a Dict holds, or nil
// for other kinds.
func (r Rep) Elems() []Rep {
	switch r.kind {
	case KindArray, KindOpt, KindNullish, KindSet, KindDict:
		return []Rep{*r.elem}
	case KindMap:
		return []Rep{r.params[0], *r.elem}
	}
	return nil
}

// NullMask returns the depths at which the absent values in a value of
// representation r are null, as a bit mask: bit 0 for r itself, bit 1 for
// the elements of an array or a set and the keys and values of a map, and so
// on, as the runtime needs it to print the value (rt.WithNulls). It reports
// false if a map's keys and values need different marks at one depth (a
// Map<(number | null)[], (number | undefined)[]>), which the mask cannot
// say.
func (r Rep) NullMask() (uint64, bool) {
	nulls, undefineds, ok := r.absentMasks()
	return nulls, ok && nulls&undefineds == 0
}

// absentMasks returns the depths at which r holds absent values that are
// null and that are undefined, and whether NullMask can tell them apart.
func (r Rep) absentMasks() (nulls, undefineds uint64, ok bool) {
	ok = true
	switch r.kind {
	case KindArray, KindMap, KindSet, KindDict:
		for _, e := range r.Elems() {
			n, u, k := e.absentMasks()
			nulls, undefineds, ok = nulls|n<<1, undefineds|u<<1, ok && k
		}
	case KindNullish:
		nulls, undefineds, ok = r.elem.absentMasks()
	}
	switch r.absent {
	case KindNull:
		nulls |= 1
	case KindUndefined:
		undefineds |= 1
	}
	return nulls, undefineds, ok && nulls&undefineds == 0
}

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

// RestFuncOf returns func(params...) result whose last parameter, an Array,
// is a rest parameter (...xs: T[]): callers pass the arguments from that
// position on in a new *rt.Array[T].
func RestFuncOf(params []Rep, result Rep) Rep {
	r := FuncOf(params, result)
	r.rest = true
	return r
}

// HasRest reports whether r is a Func whose last parameter is a rest
// parameter.
func (r Rep) HasRest() bool { return r.rest }

// WithUndefined returns the representation of r | undefined: an Opt for a
// plain value, an rt.Nullish for an Opt for null, a reference that may be
// undefined for a reference that cannot be absent, an rt.Nullish for one
// that may be null, a mixed union with undefined added for a mixed union,
// and r itself if it can be undefined already. It is the
// representation of an optional parameter as a caller sees it.
func (r Rep) WithUndefined() Rep {
	switch {
	case r.kind == KindFloat64 || r.kind == KindBool || r.kind == KindString:
		return OptOf(r)
	case r.kind == KindOpt && r.absent == KindNull:
		return NullishOf(r.Elem())
	case r.IsReference() && r.absent == KindInvalid:
		return r.OrAbsent(Undefined)
	case r.IsReference() && r.absent == KindNull:
		return NullishOf(r)
	case r.kind == KindMixed:
		r.mixed |= MixedUndefined
	}
	return r
}

// present returns r without its absent value: the representation of its
// value where it is present.
func (r Rep) present() Rep {
	r.absent = KindInvalid
	return r
}

// Present returns r, a reference that may be absent, as one that cannot
// be, and r itself for other kinds.
func (r Rep) Present() Rep {
	if r.IsReference() {
		return r.present()
	}
	return r
}

// Kind returns r's kind.
func (r Rep) Kind() Kind { return r.kind }

// IsZero reports whether r is the zero (invalid) Rep.
func (r Rep) IsZero() bool { return r.kind == KindInvalid }

// Elem returns the element of an Array, the value of an Opt, a Nullish, a
// Map or a Set, or the zero Rep for other kinds.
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
// value (undefined) is Go's nil: Array, Func, Error, Struct, Class, Iface,
// Union, Tuple, Map, Set and Dict. A
// T | undefined over a reference representation is represented by the
// reference itself.
func (r Rep) IsReference() bool {
	switch r.kind {
	case KindArray, KindFunc, KindError, KindStruct, KindClass, KindIface, KindUnion, KindTuple, KindMap, KindSet, KindDict:
		return true
	}
	return false
}

// Shape returns the struct of a Struct representation, or nil for other
// kinds (a Tuple included, see Tuple).
func (r Rep) Shape() *Shape {
	if r.kind != KindStruct {
		return nil
	}
	return r.shape
}

// Tuple returns the struct of a Tuple representation, whose fields are the
// tuple's elements in order, or nil for other kinds.
func (r Rep) Tuple() *Shape {
	if r.kind != KindTuple {
		return nil
	}
	return r.shape
}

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
func (r Rep) HasGoType() bool {
	return r.IsValue() || r.IsReference() || r.kind == KindUnknown || r.kind == KindNever || r.kind == KindMixed
}

// Equal reports whether r and o are the same representation: the same Go
// type, for an Opt the same absent value, and for a Func the same rest
// parameter (func(*rt.Array[float64]) is (xs: number[]) => … or
// (...xs: number[]) => …, which are called differently). The absent value of a
// reference is not compared: number[] and number[] | null are the same Go
// value, and assignable to each other's slots in both directions as far as
// Go is concerned. For a Map, a Set or a Dict, everything in it is compared, literal
// types, mixed members and absent values too (see MapOf).
func (r Rep) Equal(o Rep) bool {
	if r.kind != o.kind {
		return false
	}
	switch r.kind {
	case KindOpt:
		return r.absent == o.absent && r.elem.Equal(*o.elem)
	case KindArray, KindNullish:
		return r.elem.Equal(*o.elem)
	case KindMap, KindSet, KindDict:
		var a, b strings.Builder
		r.present().key(&a)
		o.present().key(&b)
		return a.String() == b.String()
	case KindStruct, KindTuple:
		return r.shape == o.shape
	case KindClass:
		return r.class == o.class
	case KindIface:
		return r.iface == o.iface
	case KindUnion:
		return r.union == o.union
	case KindFunc:
		if len(r.params) != len(o.params) || r.rest != o.rest || !r.result.Equal(*o.result) {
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
// qualified by RuntimePackage: float64, *rt.Array[string], *rt.Error, rt.Opt[bool],
// rt.Nullish[float64], func(float64, *rt.Array[string]) bool, any. It returns nil if r has no Go type
// (see HasGoType). Each call builds fresh nodes, so the result can be placed
// in a syntax tree without sharing.
func (r Rep) GoType() ast.Expr {
	switch r.kind {
	case KindFloat64, KindBool, KindString:
		return ast.NewIdent(r.kind.String())
	case KindArray:
		return &ast.StarExpr{X: runtimeType("Array", r.elem.GoType())}
	case KindMap:
		return &ast.StarExpr{X: runtimeType("Map", r.params[0].GoType(), r.elem.GoType())}
	case KindSet:
		return &ast.StarExpr{X: runtimeType("Set", r.elem.GoType())}
	case KindDict:
		return &ast.StarExpr{X: runtimeType("Dict", r.elem.GoType())}
	case KindError:
		return &ast.StarExpr{X: &ast.SelectorExpr{X: ast.NewIdent(RuntimePackage), Sel: ast.NewIdent("Error")}}
	case KindUnknown, KindMixed:
		return ast.NewIdent("any")
	case KindOpt:
		return runtimeType("Opt", r.elem.GoType())
	case KindNullish:
		return runtimeType("Nullish", r.elem.GoType())
	case KindStruct, KindTuple:
		return &ast.StarExpr{X: r.shape.TypeName()}
	case KindClass:
		return &ast.StarExpr{X: r.class.TypeName()}
	case KindIface:
		return r.iface.TypeName()
	case KindUnion:
		return r.union.TypeName()
	case KindNever:
		return &ast.SelectorExpr{X: ast.NewIdent(RuntimePackage), Sel: ast.NewIdent("Never")}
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

func runtimeType(name string, args ...ast.Expr) ast.Expr {
	x := &ast.SelectorExpr{X: ast.NewIdent(RuntimePackage), Sel: ast.NewIdent(name)}
	if len(args) == 1 {
		return &ast.IndexExpr{X: x, Index: args[0]}
	}
	return &ast.IndexListExpr{X: x, Indices: args}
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
	case KindStruct, KindTuple:
		b.WriteString("*" + r.shape.GoName())
	case KindClass:
		b.WriteString("*" + r.class.GoName())
	case KindIface:
		b.WriteString(r.iface.GoName())
	case KindUnion:
		b.WriteString(r.union.GoName())
	case KindNever:
		b.WriteString(RuntimePackage + ".Never")
	case KindError:
		b.WriteString("*" + RuntimePackage + ".Error")
	case KindUnknown, KindMixed:
		b.WriteString("any")
	case KindArray:
		b.WriteString("*" + RuntimePackage + ".Array[")
		r.elem.write(b)
		b.WriteString("]")
	case KindMap:
		b.WriteString("*" + RuntimePackage + ".Map[")
		r.params[0].write(b)
		b.WriteString(", ")
		r.elem.write(b)
		b.WriteString("]")
	case KindSet:
		b.WriteString("*" + RuntimePackage + ".Set[")
		r.elem.write(b)
		b.WriteString("]")
	case KindDict:
		b.WriteString("*" + RuntimePackage + ".Dict[")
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
// "rt.Opt[float64](null)" or "*rt.Array[rt.Opt[string](undefined)](null)",
// with the literal types of a Map, a Set or a Dict after it,
// and with "..." before a rest parameter, as in
// "func(float64, ...*rt.Array[float64])": for tests and internal error
// messages.
func (r Rep) Describe() string {
	var b strings.Builder
	r.describe(&b)
	return b.String()
}

func (r Rep) describe(b *strings.Builder) {
	switch r.kind {
	case KindStruct, KindTuple:
		b.WriteString("*" + r.shape.GoName())
	case KindClass:
		b.WriteString("*" + r.class.GoName())
	case KindIface:
		b.WriteString(r.iface.GoName())
	case KindUnion:
		b.WriteString(r.union.GoName())
	case KindNever:
		b.WriteString(RuntimePackage + ".Never")
	case KindError:
		b.WriteString("*" + RuntimePackage + ".Error")
	case KindUnknown:
		b.WriteString("any")
	case KindMixed:
		b.WriteString("any(" + r.mixed.String() + ")")
	case KindArray:
		b.WriteString("*" + RuntimePackage + ".Array[")
		r.elem.describe(b)
		b.WriteString("]")
	case KindMap:
		b.WriteString("*" + RuntimePackage + ".Map[")
		r.params[0].describe(b)
		b.WriteString(", ")
		r.elem.describe(b)
		b.WriteString("]")
		r.describeLiterals(b)
	case KindSet:
		b.WriteString("*" + RuntimePackage + ".Set[")
		r.elem.describe(b)
		b.WriteString("]")
		r.describeLiterals(b)
	case KindDict:
		b.WriteString("*" + RuntimePackage + ".Dict[")
		r.elem.describe(b)
		b.WriteString("]")
		r.describeLiterals(b)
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
			if r.rest && i == len(r.params)-1 {
				b.WriteString("...")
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

// describeLiterals writes the literal types of a Map or a Set.
func (r Rep) describeLiterals(b *strings.Builder) {
	if r.literals != [2]string{} {
		fmt.Fprintf(b, "(%s)", strings.Trim(strings.Join(r.literals[:], ", "), ", "))
	}
}
