package rt

import "math/bits"

// The storage of Map and Set (WSL-I-0006 decision B): the entries in
// insertion order, with a Go map from each key to its entry's index.
//
// Deleting an entry leaves a hole, so that the positions of the iterators
// stay valid. When more than half the entries are holes, the live entries
// move to a new generation, and the old one keeps which entries were holes
// and a pointer to the new one: an iterator still at a position in the old
// generation finds its position in the new one from them (cursor.follow).
// clear() starts a new generation too, at whose beginning the iterators go
// on, so that they visit what is added afterwards.

// entry is an entry of a Map, or of a Set, whose V is struct{} (which comes
// first, as Go pads a struct that ends in a field of size zero).
type entry[K comparable, V any] struct {
	val V
	key K
}

// generation is a list of entries that only grows, in which deleted entries
// become holes.
type generation[K comparable, V any] struct {
	entries []entry[K, V]
	// holes has bit i set if entry i was deleted; it may be shorter than
	// the entries need.
	holes  []uint64
	nholes int
	// next is the generation that replaced this one, whose entries are nil
	// then, and cleared reports that it did so without taking the entries.
	next    *generation[K, V]
	cleared bool
}

func (g *generation[K, V]) hole(i int) bool {
	return i>>6 < len(g.holes) && g.holes[i>>6]&(1<<(i&63)) != 0
}

// holesBefore returns the number of holes before index i.
func (g *generation[K, V]) holesBefore(i int) int {
	n := 0
	for w, b := range g.holes {
		if i < (w+1)<<6 {
			return n + bits.OnesCount64(b&(1<<(i&63)-1))
		}
		n += bits.OnesCount64(b)
	}
	return n
}

// table is an insertion-ordered hash table with JavaScript's SameValueZero
// comparison of keys: Go's ==, which compares float64s, strings, bools and
// pointers, and the values of a mixed union in a Go any, as JavaScript does,
// except that NaN equals itself.
type table[K comparable, V any] struct {
	gen   *generation[K, V]
	index map[K]int32
	// nan is the index of the entry whose key is NaN, plus one, or 0. A Go
	// map cannot find a NaN.
	nan int32
	// v8 follows the table that V8 would have.
	v8 v8Table
}

func newTable[K comparable, V any](n int) table[K, V] {
	return table[K, V]{
		gen:   &generation[K, V]{entries: make([]entry[K, V], 0, n)},
		index: make(map[K]int32, n),
	}
}

// size returns the number of entries.
func (t *table[K, V]) size() int { return len(t.gen.entries) - t.gen.nholes }

// find returns the entry of key k, or nil.
func (t *table[K, V]) find(k K) *entry[K, V] {
	if k != k {
		if t.nan == 0 {
			return nil
		}
		return &t.gen.entries[t.nan-1]
	}
	if i, ok := t.index[k]; ok {
		return &t.gen.entries[i]
	}
	return nil
}

func (t *table[K, V]) has(k K) bool { return t.find(k) != nil }

// put sets the value of key k: of its entry, which keeps its place and its
// key, or of a new one at the end. It reports false, having changed
// nothing, if the table is full (see v8Table).
func (t *table[K, V]) put(k K, v V) bool {
	if e := t.find(k); e != nil {
		e.val = v
		return true
	}
	if !t.v8.add(t.size()) {
		return false
	}
	i := int32(len(t.gen.entries))
	if k != k {
		t.nan = i + 1
	} else {
		k = positiveZero(k)
		t.index[k] = i
	}
	t.gen.entries = append(t.gen.entries, entry[K, V]{key: k, val: v})
	return true
}

// positiveZero returns k, or 0 if k is -0, as a float64 or in a Go any: a
// Map and a Set store the key -0 as 0.
func positiveZero[K comparable](k K) K {
	if f, ok := any(k).(float64); ok && f == 0 {
		return any(0.0).(K)
	}
	return k
}

// remove deletes the entry of key k and reports whether there was one.
func (t *table[K, V]) remove(k K) bool {
	var i int
	if k != k {
		if t.nan == 0 {
			return false
		}
		i, t.nan = int(t.nan-1), 0
	} else {
		n, ok := t.index[k]
		if !ok {
			return false
		}
		i = int(n)
		delete(t.index, k)
	}
	g := t.gen
	for len(g.holes) <= i>>6 {
		g.holes = append(g.holes, 0)
	}
	g.holes[i>>6] |= 1 << (i & 63)
	g.nholes++
	g.entries[i] = entry[K, V]{} // for the garbage collector
	t.v8.remove(t.size())
	if g.nholes > len(g.entries)/2 && len(g.entries) >= minCompact {
		t.compact()
	}
	return true
}

// minCompact is the least number of entries, holes included, that is worth
// compacting.
const minCompact = 16

// compact moves the live entries to a new generation.
func (t *table[K, V]) compact() {
	old := t.gen
	g := &generation[K, V]{entries: make([]entry[K, V], 0, t.size())}
	t.nan = 0
	for i, e := range old.entries {
		if old.hole(i) {
			continue
		}
		n := int32(len(g.entries))
		if e.key != e.key {
			t.nan = n + 1
		} else {
			t.index[e.key] = n
		}
		g.entries = append(g.entries, e)
	}
	old.entries, old.next = nil, g
	t.gen = g
}

// clear deletes every entry.
func (t *table[K, V]) clear() {
	old := t.gen
	*t = newTable[K, V](0)
	old.entries, old.holes, old.next, old.cleared = nil, nil, t.gen, true
}

// clone returns a copy of t, without the holes.
func (t *table[K, V]) clone() table[K, V] {
	c := newTable[K, V](t.size())
	cur := t.cursor()
	for e := cur.next(); e != nil; e = cur.next() {
		c.put(e.key, e.val)
	}
	c.v8 = t.v8 // V8 copies its table as it is
	return c
}

// cursor steps through the entries of a table as JavaScript's iterators of
// a Map and a Set do: in insertion order, including an entry that is added
// during the iteration, and leaving out one that is deleted before it is
// reached. Once it has found the end it is done for good. Every iteration
// over a Map or a Set is one.
type cursor[K comparable, V any] struct {
	gen *generation[K, V] // nil once done
	pos int
}

func (t *table[K, V]) cursor() cursor[K, V] { return cursor[K, V]{gen: t.gen} }

// next returns the next entry, or nil at the end. The entry is valid until
// the table changes.
func (c *cursor[K, V]) next() *entry[K, V] {
	if c.gen == nil {
		return nil
	}
	if c.gen.next != nil {
		c.follow()
	}
	for c.pos < len(c.gen.entries) {
		i := c.pos
		c.pos++
		if !c.gen.hole(i) {
			return &c.gen.entries[i]
		}
	}
	c.gen = nil
	return nil
}

// follow moves c to the table's current generation.
func (c *cursor[K, V]) follow() {
	for c.gen.next != nil {
		if c.gen.cleared {
			c.pos = 0
		} else {
			c.pos -= c.gen.holesBefore(c.pos)
		}
		c.gen = c.gen.next
	}
}

// v8Table follows the capacity that V8's table for a Map or a Set would
// have after the same operations, because V8's limit is on the capacity: a
// table of 2^24 entries or more throws a RangeError when it must grow. Deleted
// entries take up room in it until the table is rebuilt: when it is full
// and at least half of them are deleted, or when a deletion leaves less
// than a quarter of it in use.
type v8Table struct {
	capacity, used int32 // capacity 0 stands for the initial v8MinCapacity
}

const (
	v8MinCapacity = 4
	v8MaxCapacity = 1 << 24
)

// reserve gives an empty table the room for n entries that V8 allocates at
// once, which can be more than v8MaxCapacity.
func (v *v8Table) reserve(n int) {
	v.capacity = v8MinCapacity
	for int(v.capacity) < n {
		v.capacity *= 2
	}
}

// add accounts for a new entry in a table of live entries. It reports false
// if the table would have to grow beyond v8MaxCapacity.
func (v *v8Table) add(live int) bool {
	v.capacity = max(v.capacity, v8MinCapacity)
	if v.used == v.capacity {
		if deleted := int(v.used) - live; deleted < int(v.capacity/2) {
			if v.capacity >= v8MaxCapacity {
				return false
			}
			v.capacity *= 2
		}
		v.used = int32(live)
	}
	v.used++
	return true
}

// remove accounts for a deletion that leaves live entries.
func (v *v8Table) remove(live int) {
	if live < int(v.capacity/4) {
		v.capacity = max(v.capacity/2, v8MinCapacity)
		v.used = int32(live)
	}
}
