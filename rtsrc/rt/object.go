package rt

import (
	"iter"
	"strings"
)

// Objects: the structs that generated code declares for data shapes and
// classes describe themselves to the console functions through
// generated methods (Object) and a table per struct (ObjectType), without
// reflection.
//
// An object's properties are listed in its property order, which in
// JavaScript is the order in which they were created: the order written in
// its object literal, with an optional property that was first assigned
// later appended. Where the compiler proves that every object of a struct
// has its properties in one order, the order is the ObjectType's; otherwise
// each object carries its own (an Order field, see OrderedObject).

// ObjectType describes the struct of an object for printing: the
// properties, and the order in which they are listed.
type ObjectType struct {
	// Name is the class name that util.inspect writes before the braces
	// (P { x: 1 }), or "" for a plain object ({ x: 1 }).
	Name string
	// Props are the properties, indexed as Object.JSProp indexes them.
	Props []Prop
	// Tuple reports the struct of a tuple type ([A, B]), which JavaScript
	// sees as an array: Props are its elements, without names, and it has
	// neither a name nor an order.
	Tuple bool
	// Order is the order of the properties when the objects do not carry
	// their own (Ordered is false): each rune is an index into Props. ""
	// means the order of Props.
	Order string
	// Ordered reports that each object carries its own property order: the
	// objects are OrderedObjects.
	Ordered bool
	// Accessors are the accessors of a class (its getters and setters,
	// in the order in which the class defines them), which util.inspect
	// lists with showHidden (%o) after the properties, as
	// [size]: [Getter/Setter]: they are properties of the class's
	// prototype.
	Accessors []Accessor
}

// Accessor describes an accessor of a class: a getter, a setter or both.
type Accessor struct {
	Name     string
	Get, Set bool
}

// Prop describes a property of an ObjectType.
type Prop struct {
	// Name is the property's name.
	Name string
	// Optional reports an optional property (p?: T), which is missing,
	// rather than present holding undefined, where its value is absent.
	Optional bool
	// Hidden reports a property that is not printed, such as a #private
	// field.
	Hidden bool
	// Nulls marks the depths of the property's value at which absent
	// values are null rather than undefined, as WithNulls does for a
	// console argument: bit 0 for the value itself, bit 1 for its
	// elements, and so on.
	Nulls uint64
}

// Object is implemented by the struct pointer of every data shape, tuple and
// class that a program may print.
type Object interface {
	// JSObject returns the description of the object's struct, or nil if
	// the pointer is nil (the absent value).
	JSObject() *ObjectType
	// JSProp returns the value of the property i of the ObjectType's
	// Props, in its Go representation (a float64, string, bool, Opt,
	// Nullish, *Array, Object, …).
	JSProp(i int) any
}

// SelfObject is implemented by the struct pointer of every class of a
// hierarchy (WSL-T-0035), which may point at the class's part of an object
// of a subclass, which Go embeds in the subclass's struct. The runtime prints
// the object as its own class, the most-derived one, and takes that as its
// identity.
type SelfObject interface {
	// JSSelf returns the object as an Object of its own class, or nil if
	// the pointer is nil (the absent value).
	JSSelf() Object
}

// OrderedObject is an Object that carries its own property order.
type OrderedObject interface {
	Object
	// JSOrder returns the indices of the object's properties (into the
	// ObjectType's Props) in property order.
	JSOrder() Order
}

// Order is the property order of an object: the index of each of its
// properties, in order, as a rune. Generated code sets it to a constant
// where an object literal creates the object, and adds a property's index
// where a missing optional property is first assigned.
type Order string

// Add appends the property index i to o, unless o already holds it:
// assigning a property that exists keeps its position.
func (o *Order) Add(i int) {
	if !strings.ContainsRune(string(*o), rune(i)) {
		*o += Order(rune(i))
	}
}

// AddMapped appends to o the properties of src, another object's order, in
// src's order, as Add does: to holds, for each property index i of src's
// object, the index of that property in o's object as the rune to[i], or
// U+FFFF for a property that o's object does not get. It lowers spreading
// an object whose order is its own into another object ({ ...a }, and the
// rest of a destructuring pattern).
func (o *Order) AddMapped(src Order, to string) {
	idx := []rune(to)
	for _, i := range src {
		if j := idx[i]; j != 0xFFFF {
			o.Add(int(j))
		}
	}
}

// KeyedObject is implemented by the struct pointer of every data shape whose
// objects a program may pass to Object.keys. The values of its properties
// need not be printable: only JSObject, JSHas and the order are used.
type KeyedObject interface {
	Object
	// JSHas reports whether the object has the property i of the
	// ObjectType's Props: false for a missing optional one.
	JSHas(i int) bool
}

// ObjectKeys returns the names of the properties that o has, in o's own
// property order, in a new array: the JavaScript function Object.keys.
func ObjectKeys(o KeyedObject) *Array[string] {
	t := o.JSObject()
	keys := make([]string, 0, len(t.Props))
	for i := range t.order(o) {
		if o.JSHas(i) {
			keys = append(keys, t.Props[i].Name)
		}
	}
	return &Array[string]{elems: keys}
}

// order returns an iterator over the indices of the properties of o, an
// object of t, in its property order. An optional property among them may be
// missing.
func (t *ObjectType) order(o Object) iter.Seq[int] {
	order := t.Order
	if t.Ordered {
		order = string(o.(OrderedObject).JSOrder())
	}
	return func(yield func(int) bool) {
		if order == "" && !t.Ordered {
			for i := range t.Props {
				if !yield(i) {
					return
				}
			}
			return
		}
		for _, r := range order {
			if !yield(int(r)) {
				return
			}
		}
	}
}

// jsObject is an object as a JavaScript value (see toJS): its properties
// are converted by toJS when they are read.
//
// The properties of a dictionary (o is a dictLike) are its own, and absent
// values in them are null at the depths in nulls, the dictionary being at
// depth depth.
type jsObject struct {
	o     Object
	t     *ObjectType
	nulls uint64
	depth int
}

// property is a property of a jsObject: its name and its JavaScript value.
type property struct {
	name  string
	value any
}

// props returns the properties of o that util.inspect and JSON.stringify
// list, in property order: not the hidden ones, nor the missing optional
// ones.
func (o jsObject) props() []property {
	if d, ok := o.o.(dictLike); ok {
		props := d.jsProps()
		for i := range props {
			props[i].value = toJS(props[i].value, o.nulls, o.depth+1)
		}
		return props
	}
	out := make([]property, 0, len(o.t.Props))
	for i := range o.t.order(o.o) {
		p := &o.t.Props[i]
		if p.Hidden {
			continue
		}
		v := toJS(o.o.JSProp(i), p.Nulls, 0)
		if _, missing := v.(UndefinedType); missing && p.Optional {
			continue
		}
		out = append(out, property{name: p.Name, value: v})
	}
	return out
}

// InstanceOf reports whether x, a caught value (Go any), is an object of
// the class whose Go type is T (a pointer to the class's struct): x
// instanceof C, where x has the type unknown.
func InstanceOf[T any](x any) bool {
	_, ok := x.(T)
	return ok
}

// Narrow returns x, a value of a union of object types (a Go interface
// holding the object) that the TypeScript checker has narrowed to T (a
// member's pointer type, or another union's interface type): the zero T
// (nil) for a nil x, else x as a T. The checker's narrowing proves that x
// is a T; if it is not (a narrowing that a call has invalidated, which
// the checker does not see), Narrow traps rather than go on with a wrong
// value.
func Narrow[T any](x any) T {
	if x == nil {
		var zero T
		return zero
	}
	v, ok := x.(T)
	if !ok {
		Trapf("a value narrowed by its type does not have that type")
	}
	return v
}
