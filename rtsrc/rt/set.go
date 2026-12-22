package rt

import "iter"

// Set is a JavaScript Set of values of type T: the representation of the
// TypeScript types Set<T> and ReadonlySet<T>. It keeps its values in
// insertion order and compares them with SameValueZero (see table).
//
// A Set is always used through a pointer, *Set[T], as a Map is.
type Set[T comparable] struct {
	t table[T, struct{}]
}

// NewSet returns a new set of values, added in order, the lowering of
// new Set() and new Set([v, …]).
func NewSet[T comparable](values ...T) *Set[T] {
	s := &Set[T]{t: newTable[T, struct{}](len(values))}
	for _, v := range values {
		s.Add(v)
	}
	return s
}

// SetFrom returns a new set of the values of seq, added in order, the
// lowering of new Set(iterable).
func SetFrom[T comparable](seq iter.Seq[T]) *Set[T] {
	s := NewSet[T]()
	for v := range seq {
		s.Add(v)
	}
	return s
}

// SetCopy returns a new set of the values of s, the lowering of
// new Set(set). V8 copies a set into a table with room for half as many
// values again, unlike the table that adding the values one by one makes
// (see v8Table), so the copy may hold more values before it is full.
func SetCopy[T comparable](s *Set[T]) *Set[T] {
	return SetCopyFunc(s, func(v T) T { return v })
}

// SetCopyFunc is SetCopy with each value converted by f.
func SetCopyFunc[T, U comparable](s *Set[T], f func(T) U) *Set[U] {
	n := s.t.size()
	out := &Set[U]{t: newTable[U, struct{}](n)}
	out.t.v8.reserve(n + n/2)
	for v := range s.Values() {
		out.Add(f(v))
	}
	return out
}

// Size returns the number of values, the JavaScript property size.
func (s *Set[T]) Size() float64 { return float64(s.t.size()) }

// Has reports whether the set has the value v, the JavaScript method has.
func (s *Set[T]) Has(v T) bool { return s.t.has(v) }

// Add adds the value v and returns s, the JavaScript method add. A value
// that the set has already keeps its place in the order. Add throws a
// RangeError if the set is full, as V8 does at 2^24 values.
func (s *Set[T]) Add(v T) *Set[T] {
	s.add(v, "Set maximum size exceeded")
	return s
}

// add adds v, or throws a RangeError with the message full.
func (s *Set[T]) add(v T, full string) {
	if !s.t.put(v, struct{}{}) {
		Throw(NewRangeError(full))
	}
}

// Delete deletes the value v and reports whether the set had it, the
// JavaScript method delete.
func (s *Set[T]) Delete(v T) bool { return s.t.remove(v) }

// Clear deletes every value, the JavaScript method clear.
func (s *Set[T]) Clear() { s.t.clear() }

// ForEach calls f with each value, twice, and s, the JavaScript method
// forEach. It visits the values as Values does.
func (s *Set[T]) ForEach(f func(T, T, *Set[T])) {
	for v := range s.Values() {
		f(v, v, s)
	}
}

// Values returns an iterator over the values in insertion order, the
// lowering of for…of and the JavaScript methods values and keys. It is live,
// as Map.Entries is.
func (s *Set[T]) Values() iter.Seq[T] {
	return func(yield func(T) bool) {
		c := s.t.cursor()
		for e := c.next(); e != nil; e = c.next() {
			if !yield(e.key) {
				return
			}
		}
	}
}

// Entries returns an iterator over the values, each twice, as the
// JavaScript method entries gives [v, v]. It is live, as Values is.
func (s *Set[T]) Entries() iter.Seq2[T, T] {
	return func(yield func(T, T) bool) {
		for v := range s.Values() {
			if !yield(v, v) {
				return
			}
		}
	}
}

// Union returns a new set of the values of s and then those of o that s does
// not have, the JavaScript method union.
func (s *Set[T]) Union(o *Set[T]) *Set[T] {
	out := &Set[T]{t: s.t.clone()}
	for v := range o.Values() {
		out.add(v, "Set.prototype.union: Out of memory")
	}
	return out
}

// Intersection returns a new set of the values that s and o both have, in
// the order of s, or of o if it is smaller, the JavaScript method
// intersection.
func (s *Set[T]) Intersection(o *Set[T]) *Set[T] {
	a, b := s, o
	if a.t.size() > b.t.size() {
		a, b = b, a
	}
	out := NewSet[T]()
	for v := range a.Values() {
		if b.Has(v) {
			out.Add(v)
		}
	}
	return out
}

// Difference returns a new set of the values of s that o does not have, the
// JavaScript method difference.
func (s *Set[T]) Difference(o *Set[T]) *Set[T] {
	out := NewSet[T]()
	for v := range s.Values() {
		if !o.Has(v) {
			out.Add(v)
		}
	}
	return out
}

// SymmetricDifference returns a new set of the values of s that o does not
// have and then those of o that s does not have, the JavaScript method
// symmetricDifference.
func (s *Set[T]) SymmetricDifference(o *Set[T]) *Set[T] {
	out := &Set[T]{t: s.t.clone()}
	for v := range o.Values() {
		if s.Has(v) {
			out.Delete(v)
		} else {
			out.add(v, "Set.prototype.symmetricDifference: Out of memory")
		}
	}
	return out
}

// IsSubsetOf reports whether o has every value of s, the JavaScript method
// isSubsetOf.
func (s *Set[T]) IsSubsetOf(o *Set[T]) bool {
	if s.t.size() > o.t.size() {
		return false
	}
	for v := range s.Values() {
		if !o.Has(v) {
			return false
		}
	}
	return true
}

// IsSupersetOf reports whether s has every value of o, the JavaScript method
// isSupersetOf.
func (s *Set[T]) IsSupersetOf(o *Set[T]) bool { return o.IsSubsetOf(s) }

// IsDisjointFrom reports whether s and o have no value in common, the
// JavaScript method isDisjointFrom.
func (s *Set[T]) IsDisjointFrom(o *Set[T]) bool {
	a, b := s, o
	if a.t.size() > b.t.size() {
		a, b = b, a
	}
	for v := range a.Values() {
		if b.Has(v) {
			return false
		}
	}
	return true
}

// isNil reports whether s is nil: an absent set (undefined or null).
func (s *Set[T]) isNil() bool { return s == nil }

// jsKind, jsSize and jsEntries give the console functions the values of any
// Set instantiation (see collection).
func (s *Set[T]) jsKind() string { return "Set" }
func (s *Set[T]) jsSize() int    { return s.t.size() }

func (s *Set[T]) jsEntries(yield func(k, v any) bool) {
	for v := range s.Values() {
		if !yield(v, nil) {
			return
		}
	}
}
