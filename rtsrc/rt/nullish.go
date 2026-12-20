package rt

import "reflect"

// NullType is the type of Null.
type NullType struct{}

// Null is the JavaScript value null where it is passed as a value of its own,
// for example as an argument to ConsoleLog. Where null is one state of a
// typed value, it is represented by an empty Opt or a nil reference (for
// T | null) or by a Nullish (for T | null | undefined).
var Null NullType

// nullishState is the state of a Nullish. The zero state is undefined, so
// that the zero Nullish is undefined, as the zero Opt is.
type nullishState uint8

const (
	stateUndefined nullishState = iota
	stateNull
	statePresent
)

// Nullish is a value that may be null or undefined: the representation of a
// TypeScript type T | null | undefined, where T is a value or a reference
// representation. It keeps the two absent values apart, because === and
// printing tell them apart. The zero Nullish is undefined.
//
// Nullish is a small value type and never allocates. Two Nullish values are
// == exactly when JavaScript's === says so (for comparable T): the absent
// states hold T's zero value.
type Nullish[T any] struct {
	v     T
	state nullishState
}

// NullishOf returns a Nullish holding v.
func NullishOf[T any](v T) Nullish[T] { return Nullish[T]{v: v, state: statePresent} }

// NullishNull returns the Nullish that is null.
func NullishNull[T any]() Nullish[T] { return Nullish[T]{state: stateNull} }

// NullishUndefined returns the Nullish that is undefined.
func NullishUndefined[T any]() Nullish[T] { return Nullish[T]{} }

// IsPresent reports whether n holds a value: it is neither null nor
// undefined.
func (n Nullish[T]) IsPresent() bool { return n.state == statePresent }

// IsNull reports whether n is null.
func (n Nullish[T]) IsNull() bool { return n.state == stateNull }

// IsUndefined reports whether n is undefined.
func (n Nullish[T]) IsUndefined() bool { return n.state == stateUndefined }

// Value returns the value held by n. It traps if n is null or undefined:
// generated code calls it only where the checker has narrowed the type to T.
func (n Nullish[T]) Value() T {
	switch n.state {
	case stateNull:
		Trapf("read of an absent value (null)")
	case stateUndefined:
		Trapf("read of an absent value (undefined)")
	}
	return n.v
}

// ValueOr returns the value held by n, or def if n is null or undefined.
func (n Nullish[T]) ValueOr(def T) T {
	if n.state != statePresent {
		return def
	}
	return n.v
}

// Get returns the value held by n and whether there is one.
func (n Nullish[T]) Get() (T, bool) { return n.v, n.state == statePresent }

// Opt returns n as an Opt: the value held, or the empty Opt if n is null or
// undefined. Generated code calls it where the checker has narrowed the type
// to T | null or T | undefined, so that only one absent value is possible.
func (n Nullish[T]) Opt() Opt[T] { return Opt[T]{v: n.v, ok: n.state == statePresent} }

// OrNull returns o, the representation of a T | null, as a Nullish: the
// empty Opt is null.
func (o Opt[T]) OrNull() Nullish[T] {
	if !o.ok {
		return NullishNull[T]()
	}
	return NullishOf(o.v)
}

// OrUndefined returns o, the representation of a T | undefined, as a
// Nullish: the empty Opt is undefined.
func (o Opt[T]) OrUndefined() Nullish[T] {
	if !o.ok {
		return NullishUndefined[T]()
	}
	return NullishOf(o.v)
}

// RefOrNull returns r, a reference (an *Array or a function) of a type
// R | null, as a Nullish: nil is null.
func RefOrNull[T any](r T) Nullish[T] {
	if isNil(r) {
		return NullishNull[T]()
	}
	return NullishOf(r)
}

// RefOrUndefined returns r, a reference (an *Array or a function) of a type
// R | undefined, as a Nullish: nil is undefined.
func RefOrUndefined[T any](r T) Nullish[T] {
	if isNil(r) {
		return NullishUndefined[T]()
	}
	return NullishOf(r)
}

// NullOptElem returns the result of reading an element of an array of
// T | null, Array.Get's Opt[Opt[T]], as the T | null | undefined that
// JavaScript's read gives: undefined past the end, null for an empty
// element.
func NullOptElem[T any](o Opt[Opt[T]]) Nullish[T] {
	if !o.ok {
		return NullishUndefined[T]()
	}
	return o.v.OrNull()
}

// NullRefElem returns the result of reading an element of an array of
// R | null, where R is a reference, Array.Get's Opt[R], as the
// R | null | undefined that JavaScript's read gives: undefined past the
// end, null for a nil element.
func NullRefElem[T any](o Opt[T]) Nullish[T] {
	if !o.ok {
		return NullishUndefined[T]()
	}
	return RefOrNull(o.v)
}

// AbsentAs returns n, which is null or undefined, as the same absent value
// of a Nullish of another type: a falsy array or function that may be null or
// undefined, returned by '&&' as a value of the type of the right operand.
func AbsentAs[U, T any](n Nullish[T]) Nullish[U] {
	if n.state == statePresent {
		Trapf("AbsentAs of a present value")
	}
	return Nullish[U]{state: n.state}
}

// MapNullish returns f of n's value if it is present, else the same absent
// value as a Nullish of f's result type: the conversion of an object of a
// class that may be null or undefined to its base class or subclass.
func MapNullish[U, T any](n Nullish[T], f func(T) U) Nullish[U] {
	if n.state == statePresent {
		return Nullish[U]{v: f(n.v), state: statePresent}
	}
	return Nullish[U]{state: n.state}
}

// isNil reports whether v, a reference representation, is nil.
func isNil[T any](v T) bool {
	if a, ok := any(v).(nilable); ok {
		return a.isNil()
	}
	rv := reflect.ValueOf(&v).Elem()
	switch rv.Kind() {
	case reflect.Func, reflect.Pointer, reflect.Interface, reflect.Map, reflect.Slice:
		return rv.IsNil()
	}
	return false
}

// nilable is implemented by the runtime's reference types (every *Array
// instantiation), so that isNil needs no reflection for them.
type nilable interface{ isNil() bool }

// boxed returns the value as an interface: the held value, Null or
// Undefined. It lets the console functions print a Nullish directly.
func (n Nullish[T]) boxed() any {
	switch n.state {
	case stateNull:
		return Null
	case stateUndefined:
		return Undefined
	}
	return n.v
}

// nullishValue is implemented by every Nullish instantiation.
type nullishValue interface{ boxed() any }
