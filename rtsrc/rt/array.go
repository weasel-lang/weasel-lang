package rt

import (
	"iter"
	"math"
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

// isNil reports whether a is nil: an absent array (undefined or null).
func (a *Array[T]) isNil() bool { return a == nil }

// jsLen and jsElem give the console functions the elements of any Array
// instantiation (see arrayLike).
func (a *Array[T]) jsLen() int       { return len(a.elems) }
func (a *Array[T]) jsElem(i int) any { return a.elems[i] }
