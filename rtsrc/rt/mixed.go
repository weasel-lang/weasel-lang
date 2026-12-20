package rt

import (
	"math"
	"reflect"
)

// A mixed union of primitives (string | number, number | boolean | null, …,
// WSL-A-0003 "Other unions") is a Go any holding each member's own
// representation: a float64 for a number, a string, a bool, nil for
// undefined and Null for null. The two absent values stay apart, so Go's ==
// on two such values is JavaScript's === (the dynamic types must be the same,
// and float64 == makes NaN unequal to itself and -0 equal to 0), and the
// value prints, converts to a string and answers typeof by itself.

// TypeOf returns what JavaScript's typeof gives for the value v: v is a
// value of a mixed union, a caught value (unknown), or any other value whose
// representation cannot be absent (a number, a string, a boolean, a function,
// an array, an object or an error).
func TypeOf(v any) string {
	switch v.(type) {
	case nil, UndefinedType:
		return "undefined"
	case float64:
		return "number"
	case string:
		return "string"
	case bool:
		return "boolean"
	case NullType:
		return "object"
	case Function:
		return "function"
	}
	if reflect.ValueOf(v).Kind() == reflect.Func {
		return "function"
	}
	return "object"
}

// TypeOfPresent returns present if the value is present, else absent: typeof
// of a value that may be absent (an rt.Opt, or a reference whose nil is
// undefined or null), whose typeof when present the compiler knows.
func TypeOfPresent(isPresent bool, present, absent string) string {
	if isPresent {
		return present
	}
	return absent
}

// TypeOfNullish returns typeof of n: present if it holds a value,
// "undefined" or "object" (for null) if it does not.
func TypeOfNullish[T any](n Nullish[T], present string) string {
	switch n.state {
	case stateNull:
		return "object"
	case stateUndefined:
		return "undefined"
	}
	return present
}

// Unbox returns the T that x, a value of a mixed union, holds: the
// conversion of a value narrowed by its type (typeof x === "string"), Rule
// 0 of WSL-A-0003. Where a narrowing does not hold, which only a call that
// assigns the variable can bring about (WSL-T-0026), it traps rather than
// panic.
func Unbox[T any](x any) T {
	v, ok := x.(T)
	if !ok {
		Trapf("a value narrowed by its type does not have that type")
	}
	return v
}

// UnboxOpt returns x, a value of a mixed union narrowed to T | undefined or
// T | null, as an Opt: empty for either absent value (the checker has
// proved only one of them possible).
func UnboxOpt[T any](x any) Opt[T] {
	switch x.(type) {
	case nil, NullType:
		return None[T]()
	}
	return Some(Unbox[T](x))
}

// UnboxNullish returns x, a value of a mixed union narrowed to
// T | null | undefined, as a Nullish.
func UnboxNullish[T any](x any) Nullish[T] {
	switch x.(type) {
	case nil:
		return NullishUndefined[T]()
	case NullType:
		return NullishNull[T]()
	}
	return NullishOf(Unbox[T](x))
}

// OptAny returns o, an Opt for T | undefined, as a value of a mixed union:
// its value, or nil (undefined).
func OptAny[T any](o Opt[T]) any {
	if !o.ok {
		return nil
	}
	return o.v
}

// NullOptAny returns o, an Opt for T | null, as a value of a mixed union:
// its value, or Null.
func NullOptAny[T any](o Opt[T]) any {
	if !o.ok {
		return Null
	}
	return o.v
}

// NullishAny returns n as a value of a mixed union: its value, Null or nil
// (undefined).
func NullishAny[T any](n Nullish[T]) any {
	switch n.state {
	case stateNull:
		return Null
	case stateUndefined:
		return nil
	}
	return n.v
}

// AnyToString converts x, a value of a mixed union, to a string as
// JavaScript's ToString does (a template literal placeholder, or an operand
// of + with a string).
func AnyToString(x any) string {
	switch v := x.(type) {
	case nil:
		return "undefined"
	case NullType:
		return "null"
	case float64:
		return NumberToString(v)
	case string:
		return v
	case bool:
		return BoolToString(v)
	}
	panic("rt: AnyToString of a value that is not a primitive")
}

// AnyToNumber converts x, a value of a mixed union, to a number as
// JavaScript's Number(x) does.
func AnyToNumber(x any) float64 {
	switch v := x.(type) {
	case nil:
		return math.NaN()
	case NullType:
		return 0
	case float64:
		return v
	case string:
		return StringToNumber(v)
	case bool:
		return BoolToNumber(v)
	}
	panic("rt: AnyToNumber of a value that is not a primitive")
}

// TruthyAny reports whether x, a value of a mixed union, is truthy:
// undefined, null, false, 0, -0, NaN and "" are falsy.
func TruthyAny(x any) bool {
	switch v := x.(type) {
	case nil, NullType:
		return false
	case float64:
		return v != 0 && v == v
	case string:
		return v != ""
	case bool:
		return v
	}
	return true
}

// IsNullish reports whether x, a value of a mixed union, is null or
// undefined (x == null).
func IsNullish(x any) bool {
	switch x.(type) {
	case nil, NullType:
		return true
	}
	return false
}
