package rt

import "iter"

// Map is a JavaScript Map with keys of type K and values of type V: the
// representation of the TypeScript types Map<K, V> and ReadonlyMap<K, V>. It
// keeps its entries in insertion order and compares keys with SameValueZero
// (see table).
//
// A Map is always used through a pointer, *Map[K, V], so that it is shared
// and mutated by reference with an identity, as JavaScript maps are.
type Map[K comparable, V any] struct {
	t table[K, V]
}

// Entry is an entry of a new Map (see MapOf).
type Entry[K comparable, V any] struct {
	Key   K
	Value V
}

// NewMap returns a new, empty map, the lowering of new Map().
func NewMap[K comparable, V any]() *Map[K, V] {
	return &Map[K, V]{t: newTable[K, V](0)}
}

// MapOf returns a new map with entries set in order, the lowering of
// new Map([[k, v], …]).
func MapOf[K comparable, V any](entries ...Entry[K, V]) *Map[K, V] {
	m := &Map[K, V]{t: newTable[K, V](len(entries))}
	for _, e := range entries {
		m.Set(e.Key, e.Value)
	}
	return m
}

// MapFrom returns a new map with the entries of seq set in order, the
// lowering of new Map(iterable).
func MapFrom[K comparable, V any](seq iter.Seq2[K, V]) *Map[K, V] {
	m := NewMap[K, V]()
	for k, v := range seq {
		m.Set(k, v)
	}
	return m
}

// Size returns the number of entries, the JavaScript property size.
func (m *Map[K, V]) Size() float64 { return float64(m.t.size()) }

// Get returns the value of key k, the JavaScript method get. The result is
// empty (undefined) if the map has no such key.
func (m *Map[K, V]) Get(k K) Opt[V] {
	if e := m.t.find(k); e != nil {
		return Some(e.val)
	}
	return None[V]()
}

// Has reports whether the map has the key k, the JavaScript method has.
func (m *Map[K, V]) Has(k K) bool { return m.t.has(k) }

// Set sets the value of key k and returns m, the JavaScript method set. A
// key that the map has already keeps its place in the order. Set throws a
// RangeError if the map is full, as V8 does at 2^24 entries.
func (m *Map[K, V]) Set(k K, v V) *Map[K, V] {
	if !m.t.put(k, v) {
		Throw(NewRangeError("Map maximum size exceeded"))
	}
	return m
}

// Delete deletes the entry of key k and reports whether there was one, the
// JavaScript method delete.
func (m *Map[K, V]) Delete(k K) bool { return m.t.remove(k) }

// Clear deletes every entry, the JavaScript method clear.
func (m *Map[K, V]) Clear() { m.t.clear() }

// ForEach calls f with the value and the key of each entry and m, the
// JavaScript method forEach. It visits the entries as Entries does.
func (m *Map[K, V]) ForEach(f func(V, K, *Map[K, V])) {
	for k, v := range m.Entries() {
		f(v, k, m)
	}
}

// Entries returns an iterator over the entries in insertion order, the
// lowering of for…of and the JavaScript method entries.
//
// As in JavaScript, the iterator is live: it visits an entry added during
// the iteration, and does not visit one deleted before it is reached.
func (m *Map[K, V]) Entries() iter.Seq2[K, V] {
	return func(yield func(K, V) bool) {
		c := m.t.cursor()
		for e := c.next(); e != nil; e = c.next() {
			if !yield(e.key, e.val) {
				return
			}
		}
	}
}

// Keys returns an iterator over the keys, the JavaScript method keys (see
// Entries).
func (m *Map[K, V]) Keys() iter.Seq[K] {
	return func(yield func(K) bool) {
		for k := range m.Entries() {
			if !yield(k) {
				return
			}
		}
	}
}

// Values returns an iterator over the values, the JavaScript method values
// (see Entries).
func (m *Map[K, V]) Values() iter.Seq[V] {
	return func(yield func(V) bool) {
		for _, v := range m.Entries() {
			if !yield(v) {
				return
			}
		}
	}
}

// isNil reports whether m is nil: an absent map (undefined or null).
func (m *Map[K, V]) isNil() bool { return m == nil }

// jsKind, jsSize and jsEntries give the console functions the entries of any
// Map instantiation (see collection).
func (m *Map[K, V]) jsKind() string { return "Map" }
func (m *Map[K, V]) jsSize() int    { return m.t.size() }

func (m *Map[K, V]) jsEntries(yield func(k, v any) bool) {
	for k, v := range m.Entries() {
		if !yield(k, v) {
			return
		}
	}
}
