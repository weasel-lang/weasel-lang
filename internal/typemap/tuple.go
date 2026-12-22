package typemap

import (
	"strconv"
	"strings"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
)

// Tuples (WSL-A-0003, WSL-T-0045): a tuple type of a fixed number of
// elements is a Go struct used as *S, as a data shape is, with the fields
// V0, V1, … for its elements. There is one struct per structure: the
// element types' representations, with their literal types and the members
// of mixed unions, which are part of the structure for the reason they are
// part of a data shape's (see Field.Literal): a tuple can be written through
// a wider type, so ["a" | "b", number] and [string, number] are different
// structs. Labels and readonly are not part of it: they change nothing at
// run time.

// TupleFieldPrefix is the prefix of the Go field names of a tuple's
// elements: V0, V1, ….
const TupleFieldPrefix = "V"

// IsTuple reports whether s is the struct of a tuple type: its fields are
// the elements, named "0", "1", ….
func (s *Shape) IsTuple() bool { return s != nil && s.tuple }

// rep returns the representation *S of s.
func (s *Shape) rep() Rep {
	if s.tuple {
		return Rep{kind: KindTuple, shape: s}
	}
	return Rep{kind: KindStruct, shape: s}
}

// TupleOf returns the representation of a tuple of elements of the
// representations elems (whose types are not literal types): the same
// struct as the tuple type with these elements.
func (m *Mapper) TupleOf(elems ...Rep) Rep {
	fields := make([]Field, len(elems))
	for i, e := range elems {
		fields[i] = tupleField(i, e, "")
	}
	return m.tupleShape(fields).rep()
}

func tupleField(i int, rep Rep, literal string) Field {
	return Field{Name: strconv.Itoa(i), GoName: TupleFieldPrefix + strconv.Itoa(i), Rep: rep, Index: i, Literal: literal}
}

// tuple maps a tuple type (see above). Optional and rest elements, and the
// empty tuple, whose struct would have no identity (Go may give two
// variables of size zero one address), are not supported.
func (m *Mapper) tuple(t tsc.Type) result {
	elems := m.c.TupleElements(t)
	if len(elems) == 0 {
		return m.unsupported(t, "an empty tuple is not supported")
	}
	for _, e := range elems {
		switch {
		case e.Variable:
			return m.unsupported(t, "rest elements in tuple types are not supported yet: a tuple has a fixed number of elements; use an array, or an object with an array property")
		case e.Optional:
			return m.unsupported(t, "optional elements in tuple types are not supported yet: a tuple has a fixed number of elements; write 'T | undefined' for an element that may be undefined")
		}
	}
	// An element's type may refer to t itself (see Mapper.recursive).
	building := &Shape{id: -1, tuple: true}
	m.building[t] = building
	defer delete(m.building, t)
	fields := make([]Field, len(elems))
	for i, e := range elems {
		r := m.of(e.Type)
		if r.err != nil {
			return m.because(t, r.err)
		}
		fields[i] = tupleField(i, r.rep, strings.Join(literalValues(m.c, e.Type), " | "))
	}
	if building.recursive {
		building.fields, building.hint = fields, tupleName(fields)
		if m.namer != nil {
			building.name = m.namer(building.hint)
		}
		return result{rep: building.rep()}
	}
	return result{rep: m.tupleShape(fields).rep()}
}

// tupleShape returns the struct of the tuple with the elements fields,
// making it if there is none yet.
func (m *Mapper) tupleShape(fields []Field) *Shape {
	key := "tuple" + shapeKey(fields)
	if s, ok := m.shapes[key]; ok {
		return s
	}
	s := &Shape{id: len(m.order), hint: tupleName(fields), fields: fields, tuple: true}
	if m.namer != nil {
		s.name = m.namer(s.hint)
	}
	m.shapes[key] = s
	m.order = append(m.order, s)
	return s
}

// tupleUnion maps a union of tuple types that are all one struct, such as
// [number, string] | readonly [number, string]. It reports false for any
// other union.
func (m *Mapper) tupleUnion(ts []tsc.Type) (result, bool) {
	var first Rep
	for i, t := range ts {
		if !m.c.IsTupleType(t) {
			return result{}, false
		}
		r := m.of(t)
		if r.err != nil || i > 0 && !r.rep.Equal(first) {
			return result{}, false
		}
		first = r.rep
	}
	return result{rep: first}, true
}

// tupleName returns the name of a tuple's struct that no declaration
// names: Tuple followed by a name for each of its first four elements, as
// in Tuple_string_number.
func tupleName(fields []Field) string {
	var b strings.Builder
	b.WriteString("Tuple")
	for i, f := range fields {
		if i == 4 {
			b.WriteString("_etc")
			break
		}
		b.WriteString("_" + elementName(f.Rep))
	}
	return b.String()
}

// elementName returns a short name for the representation r of a tuple's
// element, for tupleName.
func elementName(r Rep) string {
	switch r.kind {
	case KindFloat64:
		return "number"
	case KindBool:
		return "boolean"
	case KindArray:
		return elementName(r.Elem()) + "Array"
	case KindOpt, KindNullish:
		return elementName(r.Elem())
	case KindTuple:
		return "Tuple"
	case KindMap:
		return "Map"
	case KindSet:
		return "Set"
	case KindDict:
		return "Dict"
	case KindStruct:
		return r.shape.hint
	case KindClass:
		return r.class.hint
	case KindIface:
		return r.iface.hint
	case KindUnion:
		return r.union.hint
	}
	return r.kind.String()
}
