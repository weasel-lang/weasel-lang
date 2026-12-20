package rt

// Opt is an optional value: the representation of a TypeScript type
// T | undefined or T | null when T has a value representation (number,
// boolean, string). The type says which absent value an empty Opt is; the
// zero Opt is empty. Generated code converts an Opt into a Nullish, for
// T | null | undefined, with OrUndefined or OrNull (see nullish.go).
//
// Opt is a small value type and never allocates. Generated code narrows an
// Opt with IsSome before calling Value, as the TypeScript checker requires.
type Opt[T any] struct {
	v  T
	ok bool
}

// Some returns an Opt holding v.
func Some[T any](v T) Opt[T] { return Opt[T]{v: v, ok: true} }

// None returns an empty Opt, the value undefined.
func None[T any]() Opt[T] { return Opt[T]{} }

// IsSome reports whether o holds a value.
func (o Opt[T]) IsSome() bool { return o.ok }

// Value returns the value held by o. It traps if o is empty (whether it
// stands for null or undefined depends on the type): generated code
// calls it only where the checker has narrowed the type to T, so reaching
// the trap means a bug in the compiler or the runtime.
func (o Opt[T]) Value() T {
	if !o.ok {
		Trapf("read of an absent value (null or undefined)")
	}
	return o.v
}

// ValueOr returns the value held by o, or def if o is empty.
func (o Opt[T]) ValueOr(def T) T {
	if !o.ok {
		return def
	}
	return o.v
}

// Get returns the value held by o and whether there is one.
func (o Opt[T]) Get() (T, bool) { return o.v, o.ok }

// get returns the value held, as an interface, and whether there is one. It
// lets the console functions print an Opt directly; whether an empty Opt is
// undefined or null depends on the type it represents (see WithNulls).
func (o Opt[T]) get() (any, bool) { return o.v, o.ok }

// optional is implemented by every Opt instantiation.
type optional interface{ get() (any, bool) }
