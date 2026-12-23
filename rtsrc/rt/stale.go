package rt

import "math"

// Reads of a value that the TypeScript checker has narrowed, where a call or
// an aliased write may have changed it since (a stale narrowing, WSL-T-0026).
// Where JavaScript needs the value to be present or to be a function, the
// Need functions throw its TypeError; where the value flows on as the
// narrowed type, which a Go value cannot misrepresent, the Held functions
// trap if it does not have that type.

// Need returns x, a reference, and throws a TypeError with the message msg if
// it is nil (undefined or null).
func Need[T comparable](x T, msg string) T {
	var zero T
	if x == zero {
		Throw(NewTypeError(msg))
	}
	return x
}

// NeedFunc is Need for a function.
func NeedFunc[F any](f F, msg string) F {
	if isNil(f) {
		Throw(NewTypeError(msg))
	}
	return f
}

// NeedOpt returns the value that x holds, and throws a TypeError with the
// message msg if it holds none.
func NeedOpt[T any](x Opt[T], msg string) T {
	if !x.ok {
		Throw(NewTypeError(msg))
	}
	return x.v
}

// NeedNullish returns the value that x holds, and throws a TypeError if it is
// undefined (with the message undef) or null (with the message null).
func NeedNullish[T any](x Nullish[T], undef, null string) T {
	switch x.state {
	case stateUndefined:
		Throw(NewTypeError(undef))
	case stateNull:
		Throw(NewTypeError(null))
	}
	return x.v
}

// NeedAny returns the T that x, a value of a mixed union, holds, and throws a
// TypeError if it is undefined, null or a value of another type, with the
// message for each.
func NeedAny[T any](x any, undef, null, other string) T {
	switch x.(type) {
	case nil:
		Throw(NewTypeError(undef))
	case NullType:
		Throw(NewTypeError(null))
	}
	v, ok := x.(T)
	if !ok {
		Throw(NewTypeError(other))
	}
	return v
}

// NeedAt returns x, whose property key is read (or, if set, assigned), and
// throws JavaScript's TypeError if it is nil: absent is "undefined" or
// "null". The key is a string or a number.
func NeedAt[T comparable](x T, key any, absent string, set bool) T {
	var zero T
	if x == zero {
		throwAt(key, absent, set)
	}
	return x
}

// NeedNullishAt is NeedAt for a value that may be undefined or null.
func NeedNullishAt[T any](x Nullish[T], key any, set bool) T {
	switch x.state {
	case stateUndefined:
		throwAt(key, "undefined", set)
	case stateNull:
		throwAt(key, "null", set)
	}
	return x.v
}

func throwAt(key any, absent string, set bool) {
	if set {
		Throw(NewTypeError("Cannot set properties of " + absent + " (setting '" + AnyToString(key) + "')"))
	}
	Throw(NewTypeError("Cannot read properties of " + absent + " (reading '" + AnyToString(key) + "')"))
}

// staleMsg is the message of the trap for a value that has lost the type it
// was narrowed to.
const staleMsg = "a value narrowed by its type does not have that type"

// Held returns x, a reference, and traps if it is nil.
func Held[T any](x T) T {
	if isNil(x) {
		Trapf("read of an absent value")
	}
	return x
}

// HeldAs returns f(x), the conversion of the reference x to a narrower type,
// which gives nil for a value of another type: nil for a nil x, and a trap if
// x does not have the type.
func HeldAs[T, U any](x T, f func(T) U) U {
	var zero U
	if isNil(x) {
		return zero
	}
	u := f(x)
	if isNil(u) {
		Trapf(staleMsg)
	}
	return u
}

// HeldNullish returns x, and traps if it is null (if null) or undefined
// (otherwise).
func HeldNullish[T any](x Nullish[T], null bool) Nullish[T] {
	if null && x.state == stateNull || !null && x.state == stateUndefined {
		Trapf("read of an absent value")
	}
	return x
}

// HeldAny returns x, a value of a mixed union, and traps unless it is of one
// of the given types: "number", "string", "boolean", "undefined" or "null".
func HeldAny(x any, types ...string) any {
	t := TypeOf(x)
	if x == Null {
		t = "null"
	}
	for _, want := range types {
		if t == want {
			return x
		}
	}
	Trapf(staleMsg)
	return nil
}

// IndexAny returns the array index that x, a number, undefined, null or a
// boolean, is: NaN, which no array has, for any value but a number.
func IndexAny(x any) float64 {
	if v, ok := x.(float64); ok {
		return v
	}
	return math.NaN()
}

// compareAny compares two primitives as JavaScript's < does: strings in
// UTF-16 order, anything else as numbers. It reports false if one is NaN.
func compareAny(x, y any) (int, bool) {
	a, ok1 := x.(string)
	b, ok2 := y.(string)
	if ok1 && ok2 {
		return CompareUTF16(a, b), true
	}
	m, n := AnyToNumber(x), AnyToNumber(y)
	switch {
	case m < n:
		return -1, true
	case m > n:
		return 1, true
	}
	return 0, m == n
}

// LessAny is x < y of two primitives.
func LessAny(x, y any) bool { c, ok := compareAny(x, y); return ok && c < 0 }

// LessEqualAny is x <= y of two primitives.
func LessEqualAny(x, y any) bool { c, ok := compareAny(x, y); return ok && c <= 0 }

// GreaterAny is x > y of two primitives.
func GreaterAny(x, y any) bool { c, ok := compareAny(x, y); return ok && c > 0 }

// GreaterEqualAny is x >= y of two primitives.
func GreaterEqualAny(x, y any) bool { c, ok := compareAny(x, y); return ok && c >= 0 }

// Lost traps: x is null or undefined, where the type checker has promised a
// value whose absence a T cannot represent.
func Lost[T any](x any) T {
	Trapf("read of an absent value")
	var zero T
	return zero
}

// EndIndexAny returns the number that x, an optional end index of an array
// method, converts to: +Infinity for undefined.
func EndIndexAny(x any) float64 {
	if x == nil {
		return math.Inf(1)
	}
	return AnyToNumber(x)
}

// SeparatorAny returns the string that x, the argument of Array.join,
// separates the elements with: a comma for undefined.
func SeparatorAny(x any) string {
	if x == nil {
		return ","
	}
	return AnyToString(x)
}

// MessageAny returns the message of an error constructed with x: empty for
// undefined.
func MessageAny(x any) string {
	if x == nil {
		return ""
	}
	return AnyToString(x)
}

// InMaybe is k in d for a dictionary that may be nil: absent, which says
// "undefined" or "null".
func InMaybe[V any](k string, d *Dict[V], absent string) bool {
	if d == nil {
		Throw(NewTypeError("Cannot use 'in' operator to search for '" + k + "' in " + absent))
	}
	return d.Has(k)
}

// InNullish is InMaybe for a dictionary that may be undefined or null.
func InNullish[V any](k string, d Nullish[*Dict[V]]) bool {
	if d.IsUndefined() {
		return InMaybe[V](k, nil, "undefined")
	}
	return InMaybe(k, d.v, "null")
}
