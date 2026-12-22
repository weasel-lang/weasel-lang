package rt

import (
	"iter"
	"math"
	"slices"
)

// Array is a JavaScript array with elements of type T: the representation of
// the TypeScript types T[], Array<T> and readonly T[].
//
// An Array is always used through a pointer, *Array[T], so that it is shared
// and mutated by reference with an identity, as JavaScript arrays are. Arrays
// are dense: an index write past the end, which would make a sparse array in
// JavaScript, traps.
type Array[T any] struct {
	elems []T
}

// NewArray returns a new array holding elems, the lowering of an array
// literal. The array takes ownership of the slice: a caller that passes
// s... must not use s afterwards.
func NewArray[T any](elems ...T) *Array[T] {
	return &Array[T]{elems: elems}
}

// Len returns the array's length, the JavaScript property length.
func (a *Array[T]) Len() float64 { return float64(len(a.elems)) }

// index converts a JavaScript index to a Go index. It reports false for an
// index that is negative, not an integer, NaN, or not below limit. -0 is
// index 0, as in JavaScript.
func index(i float64, limit int) (int, bool) {
	if !(i >= 0) || i >= float64(limit) || i != math.Trunc(i) {
		return 0, false
	}
	return int(i), true
}

// Get returns the element at index i, the JavaScript read a[i]. The result is
// empty (undefined) if i is out of range, negative, not an integer or NaN.
func (a *Array[T]) Get(i float64) Opt[T] {
	if n, ok := index(i, len(a.elems)); ok {
		return Some(a.elems[n])
	}
	return None[T]()
}

// Set stores v at index i, the JavaScript write a[i] = v. An index within the
// array replaces the element, and the index equal to the length appends.
// Every other index traps, because it would make a sparse array or, for an
// index that is not an array index, set an ordinary property.
func (a *Array[T]) Set(i float64, v T) {
	if n, ok := index(i, len(a.elems)); ok {
		a.elems[n] = v
		return
	}
	if i == float64(len(a.elems)) {
		a.elems = append(a.elems, v)
		return
	}
	Trapf("array index %s out of range for a write (length %d)", NumberToString(i), len(a.elems))
}

// Push appends vs, the JavaScript method push, and returns the new length.
func (a *Array[T]) Push(vs ...T) float64 {
	a.elems = append(a.elems, vs...)
	return float64(len(a.elems))
}

// Spread returns a copy of the elements, for the spread element ...a in an
// array literal or a call: the elements as they are when the spread is
// evaluated, which later changes to a do not affect.
func (a *Array[T]) Spread() []T { return slices.Clone(a.elems) }

// SpreadMap returns the elements of a converted by f, in order, for a spread
// whose elements are converted to the representation of the place they go
// to (number elements spread into an array of number | undefined).
func SpreadMap[T, U any](a *Array[T], f func(T) U) []U {
	out := make([]U, len(a.elems))
	for i, v := range a.elems {
		out[i] = f(v)
	}
	return out
}

// SpreadAny returns the elements of a as values of type any, for a spread
// into the arguments of console.log or console.error.
func SpreadAny[T any](a *Array[T]) []any {
	return SpreadMap(a, func(v T) any { return v })
}

// Concat returns the concatenation of parts, the elements of an array
// literal or of the arguments for a rest parameter that hold a spread
// element: each part is a spread (see Spread) or a run of other elements.
// It takes ownership of the parts: a single part is returned as it is.
func Concat[T any](parts ...[]T) []T {
	if len(parts) == 1 {
		return parts[0]
	}
	n := 0
	for _, p := range parts {
		n += len(p)
	}
	out := make([]T, 0, n)
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// Values returns an iterator over the elements, the lowering of for…of.
//
// As in JavaScript, the iterator reads the length again before each step: it
// visits elements pushed during the iteration, and stops early if the array
// gets shorter.
func (a *Array[T]) Values() iter.Seq[T] {
	return func(yield func(T) bool) {
		for i := 0; i < len(a.elems); i++ {
			if !yield(a.elems[i]) {
				return
			}
		}
	}
}

// Keys returns an iterator over the indices, the JavaScript method keys. It
// reads the length before each step, as Values does.
func (a *Array[T]) Keys() iter.Seq[float64] {
	return func(yield func(float64) bool) {
		for i := 0; i < len(a.elems); i++ {
			if !yield(float64(i)) {
				return
			}
		}
	}
}

// Entries returns an iterator over the indices and elements, the JavaScript
// method entries. It reads the length, and the element, at each step, as
// Values does.
func (a *Array[T]) Entries() iter.Seq2[float64, T] {
	return func(yield func(float64, T) bool) {
		for i := 0; i < len(a.elems); i++ {
			if !yield(float64(i), a.elems[i]) {
				return
			}
		}
	}
}

// Rest returns a new array of the elements from index k on, the rest
// element of an array pattern ([a, ...rest] = xs).
func (a *Array[T]) Rest(k int) *Array[T] {
	if k >= len(a.elems) {
		return &Array[T]{}
	}
	return &Array[T]{elems: slices.Clone(a.elems[k:])}
}

// Iter returns an iterator over a for an array pattern whose defaults or
// targets may change a, or call a function that does (see ArrayIter).
func (a *Array[T]) Iter() *ArrayIter[T] { return &ArrayIter[T]{a: a} }

// ArrayIter steps through an array as JavaScript's array iterator does,
// which array destructuring uses: each step reads the length again, and once
// a step has found the end, the iterator is done for good, even if the array
// grows afterwards.
type ArrayIter[T any] struct {
	a    *Array[T]
	i    int
	done bool
}

// Next returns the next element, or undefined (an empty Opt) once the
// iterator is done.
func (it *ArrayIter[T]) Next() Opt[T] {
	if it.done || it.i >= len(it.a.elems) {
		it.done = true
		return None[T]()
	}
	v := it.a.elems[it.i]
	it.i++
	return Some(v)
}

// Rest returns a new array of the elements the iterator has not yet
// returned, and finishes it: the rest element of an array pattern.
func (it *ArrayIter[T]) Rest() *Array[T] {
	out := &Array[T]{}
	for {
		v, ok := it.Next().Get()
		if !ok {
			return out
		}
		out.elems = append(out.elems, v)
	}
}

// isNil reports whether a is nil: an absent array (undefined or null).
func (a *Array[T]) isNil() bool { return a == nil }

// jsLen and jsElem give the console functions the elements of any Array
// instantiation (see arrayLike).
func (a *Array[T]) jsLen() int       { return len(a.elems) }
func (a *Array[T]) jsElem(i int) any { return a.elems[i] }
