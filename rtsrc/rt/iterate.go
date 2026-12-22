package rt

import "iter"

// Iterables. JavaScript's iterators of arrays, maps, sets and strings exist
// in generated code only as operands of what consumes them at once (for…of,
// a spread, Array.from, new Map and new Set; WSL-I-0006 decision C), so they
// are Go iterators: an iter.Seq of values, or, for entries, an iter.Seq2 of
// the two elements of each pair, so that no tuple is built. Each is live: a
// step reads the collection as it is then (Array.Values, Map.Entries), and
// nothing is read before the consumer asks for it.

// Mapped returns an iterator over the results of f for the values of seq,
// each converted when it is read: for values whose representation differs
// from that of the place they go to.
func Mapped[T, U any](seq iter.Seq[T], f func(T) U) iter.Seq[U] {
	return func(yield func(U) bool) {
		for v := range seq {
			if !yield(f(v)) {
				return
			}
		}
	}
}

// MappedPairs is Mapped for pairs.
func MappedPairs[K, V, L, W any](seq iter.Seq2[K, V], f func(K, V) (L, W)) iter.Seq2[L, W] {
	return func(yield func(L, W) bool) {
		for k, v := range seq {
			if !yield(f(k, v)) {
				return
			}
		}
	}
}

// Joined returns an iterator over the values that f makes of the pairs of
// seq: the entries [k, v] as tuples.
func Joined[K, V, T any](seq iter.Seq2[K, V], f func(K, V) T) iter.Seq[T] {
	return func(yield func(T) bool) {
		for k, v := range seq {
			if !yield(f(k, v)) {
				return
			}
		}
	}
}

// Parted returns an iterator over the pairs that f makes of the values of
// seq: the elements of tuples of two.
func Parted[T, K, V any](seq iter.Seq[T], f func(T) (K, V)) iter.Seq2[K, V] {
	return func(yield func(K, V) bool) {
		for v := range seq {
			if !yield(f(v)) {
				return
			}
		}
	}
}

// Collect returns the values of seq, read when it is called: the lowering of
// a spread element of anything but an array (see Array.Spread).
func Collect[T any](seq iter.Seq[T]) []T {
	var out []T
	for v := range seq {
		out = append(out, v)
	}
	return out
}

// ArrayFrom returns a new array of the results of f for each value of seq
// and its index, the JavaScript function Array.from(iterable, f). Each value
// is read after f has returned for the one before, so f sees, and may
// change, the collection that seq reads.
func ArrayFrom[T, U any](seq iter.Seq[T], f func(v T, i float64) U) *Array[U] {
	out := []U{}
	for v := range seq {
		out = append(out, f(v, float64(len(out))))
	}
	return &Array[U]{elems: out}
}

// ArrayFromPairs is ArrayFrom for pairs, whose two elements f takes one by
// one.
func ArrayFromPairs[K, V, U any](seq iter.Seq2[K, V], f func(k K, v V, i float64) U) *Array[U] {
	out := []U{}
	for k, v := range seq {
		out = append(out, f(k, v, float64(len(out))))
	}
	return &Array[U]{elems: out}
}

// maxArrayLength is the length of JavaScript's longest array.
const maxArrayLength = 1<<32 - 1

// ArrayFromLength returns a new array of the results of f for the indices
// below length, the lowering of Array.from({ length }, (_, i) => …). The
// length is truncated toward zero, and NaN and negative numbers are 0; one
// that is too long for an array throws JavaScript's RangeError. The array
// grows as f returns, since f may throw long before the end.
func ArrayFromLength[U any](length float64, f func(i float64) U) *Array[U] {
	n := toIntegerOrInfinity(length)
	if n > maxArrayLength {
		Throw(NewRangeError("Invalid array length"))
	}
	out := make([]U, 0, int(min(max(n, 0), 1<<16)))
	for i := 0.0; i < n; i++ {
		out = append(out, f(i))
	}
	return &Array[U]{elems: out}
}
