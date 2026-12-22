package rt

import (
	"slices"
	"testing"
)

// keyed is a KeyedObject with the properties in has.
type keyed struct {
	t     *ObjectType
	has   []bool
	order Order
}

func (o *keyed) JSObject() *ObjectType { return o.t }
func (o *keyed) JSProp(int) any        { panic("Object.keys read a property's value") }
func (o *keyed) JSHas(i int) bool      { return o.has[i] }
func (o *keyed) JSOrder() Order        { return o.order }

func TestObjectKeys(t *testing.T) {
	props := []Prop{{Name: "a"}, {Name: "b", Optional: true}, {Name: "c"}}
	all, some := []bool{true, true, true}, []bool{true, false, true}
	for _, c := range []struct {
		name string
		o    keyed
		want []string
	}{
		{"the fields' order", keyed{&ObjectType{Props: props}, all, ""}, []string{"a", "b", "c"}},
		{"a missing property", keyed{&ObjectType{Props: props}, some, ""}, []string{"a", "c"}},
		{"another fixed order", keyed{&ObjectType{Props: props, Order: "\x02\x01\x00"}, some, ""}, []string{"c", "a"}},
		{"the object's own order", keyed{&ObjectType{Props: props, Ordered: true}, all, "\x02\x00\x01"}, []string{"c", "a", "b"}},
		{"no properties", keyed{&ObjectType{Props: props[1:2], Ordered: true}, some[1:2], ""}, []string{}},
	} {
		if got := ObjectKeys(&c.o); !slices.Equal(got.elems, c.want) || got.elems == nil {
			t.Errorf("%s: got %q, want %q", c.name, got.elems, c.want)
		}
	}
}
