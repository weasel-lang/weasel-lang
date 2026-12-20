package rt

// Opt is an optional value: the representation of a TypeScript type
// T | undefined when T has a value representation (number, boolean, string).
// The zero Opt is empty (undefined).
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

// Value returns the value held by o. It traps if o is empty: generated code
// calls it only where the checker has narrowed the type to T, so reaching
// the trap means a bug in the compiler or the runtime.
func (o Opt[T]) Value() T {
	if !o.ok {
		Trapf("read of an absent value (undefined)")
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

// boxed returns the value as an interface: the held value, or Undefined.
// It lets ConsoleLog and ConsoleError print an Opt directly.
func (o Opt[T]) boxed() any {
	if !o.ok {
		return Undefined
	}
	return o.v
}

// optional is implemented by every Opt instantiation.
type optional interface{ boxed() any }
