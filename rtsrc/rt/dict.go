package rt

import (
	"iter"
	"math"
	"slices"
)

// Dict is a JavaScript object used as a dictionary, with values of type V:
// the representation of the TypeScript types Record<string, V> and
// { [key: string]: V }. It keeps its keys in the order of a JavaScript
// object's properties: the array indices ("0" to "4294967294", written as
// JavaScript writes the number) in ascending order, then the other keys in
// insertion order.
//
// A Dict is always used through a pointer, *Dict[V], so that it is shared
// and mutated by reference with an identity, as JavaScript objects are.
//
// A JavaScript object inherits the properties of Object.prototype, which a
// Dict has only where they cannot be told apart from its own: see Get, Has
// and Set.
type Dict[V any] struct {
	// The keys that are array indices: their values, and the indices in
	// ascending order, unless stale.
	ints  map[uint32]V
	order []uint32
	stale bool
	// The other keys: their entries in insertion order, the deleted ones
	// marked, and the index of each key.
	entries []dictEntry[V]
	index   map[string]int
}

type dictEntry[V any] struct {
	key     string
	val     V
	deleted bool
}

// NewDict returns a new, empty dictionary, the lowering of {}.
func NewDict[V any]() *Dict[V] { return &Dict[V]{} }

// DictOf returns a new dictionary with props defined in order, the lowering
// of { k: v, … }. A key that is repeated keeps its first place and its last
// value.
func DictOf[V any](props ...Entry[string, V]) *Dict[V] {
	d := &Dict[V]{}
	for _, p := range props {
		d.Define(p.Key, p.Value)
	}
	return d
}

// DictFrom returns a new dictionary with the pairs that seq yields defined
// in order, as DictOf does: the JavaScript function Object.fromEntries.
func DictFrom[V any](seq iter.Seq2[string, V]) *Dict[V] {
	d := &Dict[V]{}
	for k, v := range seq {
		d.Define(k, v)
	}
	return d
}

// arrayIndex returns the array index that the key k is, if it is one: the
// canonical decimal form of an integer from 0 to 2^32-2.
func arrayIndex(k string) (uint32, bool) {
	if len(k) == 0 || len(k) > 10 || k[0] == '0' && len(k) > 1 {
		return 0, false
	}
	var n uint64
	for i := 0; i < len(k); i++ {
		if k[i] < '0' || k[i] > '9' {
			return 0, false
		}
		n = n*10 + uint64(k[i]-'0')
	}
	return uint32(n), n < math.MaxUint32
}

// protoNames are the names of the properties of Object.prototype.
var protoNames = map[string]bool{
	"constructor": true, "__defineGetter__": true, "__defineSetter__": true,
	"hasOwnProperty": true, "__lookupGetter__": true, "__lookupSetter__": true,
	"isPrototypeOf": true, "propertyIsEnumerable": true, "toString": true,
	"valueOf": true, "__proto__": true, "toLocaleString": true,
}

// own returns the value of the property k, if the dictionary has it.
func (d *Dict[V]) own(k string) (v V, ok bool) {
	if n, isIndex := arrayIndex(k); isIndex {
		v, ok = d.ints[n]
		return v, ok
	}
	if i, ok := d.index[k]; ok {
		return d.entries[i].val, true
	}
	return v, false
}

// Get returns the value of the property k, the lowering of d[k]. The result
// is empty (undefined) if the dictionary has no such property.
//
// In JavaScript, reading a property that the object does not have, but
// Object.prototype has ("constructor", "toString", …), gives the inherited
// one, a value that the type of the read denies. Get gives undefined: a
// listed difference.
func (d *Dict[V]) Get(k string) Opt[V] {
	if v, ok := d.own(k); ok {
		return Some(v)
	}
	return None[V]()
}

// Has is the operator in: it reports whether the dictionary has the property
// k, or inherits it from Object.prototype.
func (d *Dict[V]) Has(k string) bool {
	_, ok := d.own(k)
	return ok || protoNames[k]
}

// Set sets the property k, the lowering of d[k] = v. A key that the
// dictionary has already keeps its place in the order.
//
// Assigning to the inherited property __proto__ sets the object's prototype
// in JavaScript, if the value is an object or null, and does nothing if it
// is another value. Set does nothing for the latter and throws a TypeError
// for the former (and for an absent value that may be null): a listed
// difference.
func (d *Dict[V]) Set(k string, v V) {
	if k == "__proto__" {
		if _, ok := d.index[k]; !ok {
			if _, mixed := any(&v).(*any); any(v) == nil && !mixed || isPrototype(v) {
				Throw(NewTypeError("Cannot set the prototype of a dictionary (the key is '__proto__')"))
			}
			return
		}
	}
	d.Define(k, v)
}

// isPrototype reports whether v, a value of any representation, is an object
// or may be null, which JavaScript accepts as a prototype. An empty Opt or a
// nil reference may be, as only its TypeScript type says if it is undefined.
func isPrototype(v any) bool {
	switch x := v.(type) {
	case float64, string, bool, UndefinedType:
		return false
	case optional:
		inner, ok := x.get()
		return !ok || isPrototype(inner)
	case nullishValue:
		return isPrototype(x.boxed())
	case nil:
		return false // undefined, in a mixed union
	}
	return true
}

// Define defines the property k with the value v, as an object literal does:
// it is Set, except that __proto__ is a key like any other.
func (d *Dict[V]) Define(k string, v V) {
	if n, ok := arrayIndex(k); ok {
		if _, had := d.ints[n]; !had {
			if d.ints == nil {
				d.ints = map[uint32]V{}
			}
			if !d.stale {
				if last := len(d.order) - 1; last >= 0 && d.order[last] > n {
					d.order, d.stale = nil, true
				} else {
					d.order = append(d.order, n)
				}
			}
		}
		d.ints[n] = v
		return
	}
	if i, ok := d.index[k]; ok {
		d.entries[i].val = v
		return
	}
	if d.index == nil {
		d.index = map[string]int{}
	}
	d.index[k] = len(d.entries)
	d.entries = append(d.entries, dictEntry[V]{key: k, val: v})
}

// Delete deletes the property k, if the dictionary has it, and returns true:
// the operator delete.
func (d *Dict[V]) Delete(k string) bool {
	if n, ok := arrayIndex(k); ok {
		if _, had := d.ints[n]; had {
			delete(d.ints, n)
			if last := len(d.order) - 1; !d.stale && d.order[last] == n {
				d.order = d.order[:last]
			} else {
				d.order, d.stale = nil, true
			}
		}
		return true
	}
	i, ok := d.index[k]
	if !ok {
		return true
	}
	delete(d.index, k)
	d.entries[i] = dictEntry[V]{deleted: true}
	if n := len(d.entries); n > 8 && len(d.index) < n/2 {
		d.entries = slices.DeleteFunc(d.entries, func(e dictEntry[V]) bool { return e.deleted })
		for i, e := range d.entries {
			d.index[e.key] = i
		}
	}
	return true
}

// indices returns the keys that are array indices in ascending order.
func (d *Dict[V]) indices() []uint32 {
	if d.stale {
		d.order = make([]uint32, 0, len(d.ints))
		for n := range d.ints {
			d.order = append(d.order, n)
		}
		slices.Sort(d.order)
		d.stale = false
	}
	return d.order
}

// Len returns the number of properties.
func (d *Dict[V]) Len() int { return len(d.ints) + len(d.index) }

// Keys returns the keys in property order, in a new slice.
func (d *Dict[V]) Keys() []string {
	keys := make([]string, 0, d.Len())
	for _, n := range d.indices() {
		keys = append(keys, NumberToString(float64(n)))
	}
	for i := range d.entries {
		if e := &d.entries[i]; !e.deleted {
			keys = append(keys, e.key)
		}
	}
	return keys
}

// Values returns the values in property order, in a new slice.
func (d *Dict[V]) Values() []V {
	vals := make([]V, 0, d.Len())
	for _, n := range d.indices() {
		vals = append(vals, d.ints[n])
	}
	for i := range d.entries {
		if e := &d.entries[i]; !e.deleted {
			vals = append(vals, e.val)
		}
	}
	return vals
}

// Pairs returns an iterator over the keys and values that the dictionary has
// when Pairs is called, in property order: the pairs of the array that the
// JavaScript function Object.entries(d) returns, which later changes to d do
// not affect.
func (d *Dict[V]) Pairs() iter.Seq2[string, V] {
	props := d.Entries()
	return func(yield func(string, V) bool) {
		for _, p := range props {
			if !yield(p.Key, p.Value) {
				return
			}
		}
	}
}

// Entries returns the properties in property order, in a new slice: the
// lowering of ...d in an object literal too. An absent dictionary has none.
func (d *Dict[V]) Entries() []Entry[string, V] {
	if d == nil {
		return nil
	}
	props := make([]Entry[string, V], 0, d.Len())
	for _, n := range d.indices() {
		props = append(props, Entry[string, V]{NumberToString(float64(n)), d.ints[n]})
	}
	for i := range d.entries {
		if e := &d.entries[i]; !e.deleted {
			props = append(props, Entry[string, V]{e.key, e.val})
		}
	}
	return props
}

// ForIn returns an iterator over the keys, the lowering of for…in. The keys
// are those that the dictionary has at the start: one that is added during
// the loop is not visited, and one that is deleted before it is reached is
// skipped, unless it has been added again (or Object.prototype has it: V8
// looks for it as the operator in does). An absent dictionary has none.
func (d *Dict[V]) ForIn() iter.Seq[string] {
	return func(yield func(string) bool) {
		if d == nil {
			return
		}
		for _, k := range d.Keys() {
			if d.Has(k) && !yield(k) {
				return
			}
		}
	}
}

// DictSpread returns the properties of d as those of a Dict of other values,
// which conv gives (see Entries).
func DictSpread[V, W any](d *Dict[V], conv func(V) W) []Entry[string, W] {
	props := d.Entries()
	out := make([]Entry[string, W], len(props))
	for i, p := range props {
		out[i] = Entry[string, W]{p.Key, conv(p.Value)}
	}
	return out
}

// isNil reports whether d is nil: an absent dictionary (undefined or null).
func (d *Dict[V]) isNil() bool { return d == nil }

// dictType is the ObjectType of every Dict, whose properties are its own
// (see dictLike).
var dictType = &ObjectType{}

// JSObject and JSProp make a Dict an Object for the console functions, which
// read its properties through jsProps instead.
func (d *Dict[V]) JSObject() *ObjectType {
	if d == nil {
		return nil
	}
	return dictType
}

func (d *Dict[V]) JSProp(int) any { panic("rt: a dictionary has no numbered properties") }

// dictLike is implemented by every *Dict instantiation.
type dictLike interface {
	Object
	isNil() bool
	jsProps() []property
}

// jsProps returns the properties, their values not yet converted by toJS.
func (d *Dict[V]) jsProps() []property {
	props := make([]property, 0, d.Len())
	for _, p := range d.Entries() {
		props = append(props, property{name: p.Key, value: p.Value})
	}
	return props
}

// In is k in d for a key that must be evaluated before d.
func In[V any](k string, d *Dict[V]) bool { return d.Has(k) }
