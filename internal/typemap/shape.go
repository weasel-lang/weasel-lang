package typemap

import (
	"fmt"
	"go/ast"
	"go/token"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/names"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
)

// Shape is the Go struct of a data shape (WSL-A-0003 rule 2, as amended by
// WSL-I-0005 decision A): one struct per structure. Every data shape with
// the same property names, the same optionality and the same
// representations is the same Shape, whatever its name and whether or not it
// is anonymous, so interface Point { x: number; y: number },
// type P = { x: number; y: number } and the type of { x: 1, y: 2 } are one
// struct, used as *S.
//
// A Shape belongs to the Mapper that made it; Reps of it compare equal by
// pointer. Its fields are in the order of the properties of the first type
// that was mapped to it (the first named declaration of the structure, if
// the lowering declares them first, see Mapper.DeclareShape).
type Shape struct {
	id     int // the index in Mapper.order, for keys
	hint   string
	named  bool // hint is the name of a declaration
	name   string
	fields []Field
	used   bool
	// recursive reports a shape that refers to itself (see
	// Mapper.recursive): it is a struct of its own, not shared with
	// other types of the same structure.
	recursive bool
	// ordered reports that each object of the shape carries its property
	// order (see SetOrdered).
	ordered bool
	// tuple reports the struct of a tuple type (see tuple.go).
	tuple bool
	// Decl is the declaration that names the shape (the syntax node of an
	// interface or type alias declaration, as DeclareShape was given it),
	// or nil. It is opaque here: this package does not depend on tsc's
	// syntax tree.
	Decl any
}

// Field is a property of a data shape: its Go struct field.
type Field struct {
	// Name is the TypeScript property name.
	Name string
	// GoName is the Go field name: Name escaped as names.Base does, unique
	// in the struct.
	GoName string
	// Rep is the field's representation. For an optional property p?: T it
	// is T's representation with undefined added (Rep.WithUndefined): an
	// empty rt.Opt, an absent rt.Nullish or a nil reference is a missing
	// property.
	Rep Rep
	// Optional reports an optional property (p?: T).
	Optional bool
	// Index is the field's index in the shape's fields.
	Index int
	// Hidden reports a field that printing leaves out: a private field (#x)
	// of a class.
	Hidden bool
	// Literal is the literal type of a data shape's property whose type is
	// a literal type or a union of literals of one primitive ("circle",
	// "a" | "b", 1, true), as tsc writes the values, sorted, or "". It is
	// part of the structure (see shapeKey): { kind: "circle"; r: number }
	// and { kind: string; r: number } are different structs, so that the
	// struct of an object says which member of a discriminated union it
	// is, and no value of the wider type can change the discriminant of an
	// object of the narrower one.
	Literal string
}

// Names that generated code gives the methods and the order field of a
// struct (see package rt's Object, OrderedObject and KeyedObject). No property's Go
// field name is one of them.
const (
	ObjectMethod = "JSObject"
	PropMethod   = "JSProp"
	OrderMethod  = "JSOrder"
	HasMethod    = "JSHas"
	OrderField   = "jsOrder"
)

// Fields returns the fields of s, in declaration order (a copy).
func (s *Shape) Fields() []Field { return slices.Clone(s.fields) }

// Field returns the field for the TypeScript property name.
func (s *Shape) Field(name string) (Field, bool) {
	for _, f := range s.fields {
		if f.Name == name {
			return f, true
		}
	}
	return Field{}, false
}

// GoName returns the Go type name of s: the name the Mapper's namer gave it
// (see Mapper.NameShapes), else its hint: the name of the declaration that
// names it, or a name synthesized from its property names (Obj_x_y).
func (s *Shape) GoName() string {
	if s.name != "" {
		return s.name
	}
	return s.hint
}

// Named reports whether s is named after a declaration (an interface or
// type alias), rather than synthesized.
func (s *Shape) Named() bool { return s.named }

// TypeName returns a new identifier for s's Go type name and records that
// generated code uses s (see Used).
func (s *Shape) TypeName() ast.Expr {
	s.used = true
	return ast.NewIdent(s.GoName())
}

// Used reports whether generated code refers to s's Go type: through
// TypeName, or Rep.GoType of a Struct of s.
func (s *Shape) Used() bool { return s.used }

// Recursive reports whether s refers to itself, directly or through other
// types (interface L { next: L | null }). Such a shape is a struct of its
// own, keyed by the type that declares it rather than by its structure (an
// exception to WSL-I-0005 decision A: telling two recursive structures
// apart needs a comparison of the cyclic graphs, which is not done yet), so
// two such declarations of the same structure are different structs.
func (s *Shape) Recursive() bool { return s != nil && s.recursive }

// Ordered reports whether each object of s carries its own property order
// (WSL-I-0005 decision B): the struct then has the field OrderField, an
// rt.Order.
func (s *Shape) Ordered() bool { return s.ordered }

// SetOrdered records that the objects of s carry their own property order.
// The lowering decides it for every shape before it lowers any code.
func (s *Shape) SetOrdered() { s.ordered = true }

// GoDecl returns the Go declaration of s's struct type,
// type S struct { X float64; Y rt.Opt[float64] }, with each field's type
// from Rep.GoType (which marks nested shapes used), and the order field
// (jsOrder rt.Order) last if s is Ordered.
func (s *Shape) GoDecl() *ast.GenDecl {
	st := &ast.StructType{Fields: &ast.FieldList{}}
	for _, f := range s.fields {
		st.Fields.List = append(st.Fields.List, &ast.Field{Names: []*ast.Ident{ast.NewIdent(f.GoName)}, Type: f.Rep.GoType()})
	}
	if s.ordered {
		st.Fields.List = append(st.Fields.List, &ast.Field{Names: []*ast.Ident{ast.NewIdent(OrderField)}, Type: &ast.SelectorExpr{X: ast.NewIdent(RuntimePackage), Sel: ast.NewIdent("Order")}})
	}
	return &ast.GenDecl{Tok: token.TYPE, Specs: []ast.Spec{&ast.TypeSpec{Name: ast.NewIdent(s.GoName()), Type: st}}}
}

// key returns the canonical key of a structure: its property names, in
// sorted order, each with its optionality, the key of its representation
// and its literal type, if any (see Field.Literal).
func shapeKey(fields []Field) string {
	sorted := slices.Clone(fields)
	slices.SortFunc(sorted, func(a, b Field) int { return strings.Compare(a.Name, b.Name) })
	var b strings.Builder
	b.WriteString("{")
	for i, f := range sorted {
		if i > 0 {
			b.WriteString(";")
		}
		fmt.Fprintf(&b, "%q", f.Name)
		if f.Optional {
			b.WriteString("?")
		}
		b.WriteString(":")
		f.Rep.key(&b)
		if f.Literal != "" {
			fmt.Fprintf(&b, "=%q", f.Literal)
		}
	}
	b.WriteString("}")
	return b.String()
}

// key writes a key of r that tells every two different representations
// apart, and every two of one Go type that an object may not be seen through
// both of (see alias.go): Describe, with a Struct written by its Shape's id
// (names may change until the shapes are named).
func (r Rep) key(b *strings.Builder) {
	switch r.kind {
	case KindStruct, KindTuple:
		fmt.Fprintf(b, "#%d", r.shape.id)
	case KindClass:
		fmt.Fprintf(b, "class#%d", r.class.id)
	case KindIface:
		fmt.Fprintf(b, "iface#%d", r.iface.id)
	case KindUnion:
		fmt.Fprintf(b, "union#%d", r.union.id)
	case KindArray, KindOpt, KindNullish:
		if r.readonly {
			b.WriteString("readonly ")
		}
		fmt.Fprintf(b, "%s[", r.kind)
		r.elem.key(b)
		b.WriteString("]")
	case KindMap, KindSet, KindDict:
		fmt.Fprintf(b, "%s[", r.kind)
		for i, e := range r.Elems() {
			if i > 0 {
				b.WriteString(",")
			}
			e.key(b)
		}
		b.WriteString("]")
	case KindMixed:
		b.WriteString("mixed(" + r.mixed.String() + ")")
		r.literalKey(b)
	case KindFunc:
		b.WriteString("func(")
		for i, p := range r.params {
			if i > 0 {
				b.WriteString(",")
			}
			if r.rest && i == len(r.params)-1 {
				b.WriteString("...")
			}
			p.key(b)
		}
		b.WriteString(")")
		r.result.key(b)
	default:
		b.WriteString(r.kind.String())
		r.literalKey(b)
	}
	if r.absent != KindInvalid {
		b.WriteString("(" + r.absent.String() + ")")
	}
}

func (r Rep) literalKey(b *strings.Builder) {
	if r.literal != nil {
		fmt.Fprintf(b, "=%q", r.literal)
	}
}

// synthesizedName returns the name of a shape that no declaration names:
// Obj followed by its first four property names, as in Obj_x_y.
func synthesizedName(fields []Field) string {
	var b strings.Builder
	b.WriteString("Obj")
	for i, f := range fields {
		if i == 4 {
			b.WriteString("_etc")
			break
		}
		b.WriteString("_" + f.Name)
	}
	return b.String()
}

// shape maps a data shape: an object type whose symbol is an interface, a
// type literal or an object literal declared by the program, with at least
// one property, only properties (no methods, accessors, call, construct or
// index signatures, which object rules out), each of a type with a representation. An optional
// property's type must not include undefined (p?: T | undefined): under
// exactOptionalPropertyTypes it could then be both missing and present
// holding undefined, which one Go field cannot tell apart.
func (m *Mapper) shape(t tsc.Type) result {
	sym := t.Symbol()
	switch {
	case sym.IsLibraryRecord():
		return m.unsupported(t, "a Record is supported only with the key type string, as a dictionary; write the properties out, as in '{ a: number; b: number }'")
	case !sym.IsObjectShape() || sym.IsInDeclarationFile():
		return m.unsupported(t, "")
	case len(m.c.CallSignatures(t)) > 0 || len(m.c.ConstructSignatures(t)) > 0:
		return m.unsupported(t, "object types with call or construct signatures are not supported yet")
	}
	props := m.c.Properties(t)
	if len(props) == 0 {
		return m.unsupported(t, "an object type without properties is not supported: '{}' also admits numbers, strings and booleans")
	}
	// A property's type may refer to t itself (see Mapper.recursive).
	building := &Shape{id: -1}
	m.building[t] = building
	defer delete(m.building, t)
	fields := make([]Field, 0, len(props))
	scope := names.NewScope(nil)
	for _, n := range []string{ObjectMethod, PropMethod, OrderMethod, HasMethod, OrderField} {
		scope.Reserve(n)
	}
	for _, p := range props {
		name := p.Name()
		switch {
		case p.IsMethod():
			return m.unsupported(t, fmt.Sprintf("methods ('%s') are not supported yet: a data shape has only properties", name))
		case !p.IsProperty():
			return m.unsupported(t, fmt.Sprintf("the member '%s' is not supported yet: a data shape has only properties", name))
		}
		pt := m.c.TypeOfSymbol(p)
		optional := p.IsOptional()
		if optional {
			pt = m.c.NonMissingTypeOfSymbol(p)
			if hasUndefinedMember(pt) {
				return m.unsupported(t, fmt.Sprintf("the optional property '%s?: %s' is not supported yet: an optional property may not have undefined in its type, as it could then be both missing and present holding undefined; write '%s?: %s'", name, m.c.TypeToString(pt), name, m.c.TypeToString(withoutUndefined(m.c, pt))))
			}
		}
		r := m.of(pt)
		if r.err != nil {
			return m.because(t, r.err)
		}
		rep := r.rep
		if optional {
			rep = rep.WithUndefined()
		}
		fields = append(fields, Field{Name: name, GoName: scope.Declare(name, false), Rep: rep, Optional: optional, Index: len(fields),
			Literal: rep.fieldLiteral()})
	}
	if building.recursive {
		building.fields, building.hint = fields, synthesizedName(fields)
		if m.namer != nil {
			building.name = m.namer(building.hint)
		}
		return result{rep: Rep{kind: KindStruct, shape: building}}
	}
	key := shapeKey(fields)
	if s, ok := m.shapes[key]; ok {
		return result{rep: Rep{kind: KindStruct, shape: s}}
	}
	s := &Shape{id: len(m.order), hint: synthesizedName(fields), fields: fields}
	if m.namer != nil {
		s.name = m.namer(s.hint)
	}
	m.shapes[key] = s
	m.order = append(m.order, s)
	return result{rep: Rep{kind: KindStruct, shape: s}}
}

// recursive returns s, the shape of a data shape type that is being mapped,
// for a reference to it from inside it, and makes s a recursive shape: it
// takes its place in the order of the shapes now, so that the shapes that
// refer to it can be keyed by its id, and it is never merged with another
// shape of the same structure (see Shape.Recursive).
func (m *Mapper) recursive(s *Shape) *Shape {
	if !s.recursive {
		s.recursive = true
		s.id = len(m.order)
		s.hint = "Obj"
		m.order = append(m.order, s)
	}
	return s
}

// hasUndefinedMember reports whether t is undefined or a union with
// undefined.
func hasUndefinedMember(t tsc.Type) bool {
	if t.Kind() == tsc.KindUndefined {
		return true
	}
	for _, m := range t.UnionMembers() {
		if m.Kind() == tsc.KindUndefined {
			return true
		}
	}
	return false
}

// withoutUndefined returns t without undefined, for messages.
func withoutUndefined(c *tsc.Checker, t tsc.Type) tsc.Type {
	members := t.UnionMembers()
	var rest []tsc.Type
	for _, m := range members {
		if m.Kind() != tsc.KindUndefined {
			rest = append(rest, m)
		}
	}
	if len(rest) == 1 {
		return rest[0]
	}
	return t
}

// DeclareShape maps t, the declared type of an interface or type alias
// named name, and if it is a data shape or a behavioural interface that no
// declaration names yet, or a tuple, names it name and records decl as its declaration. The lowering calls it for
// every interface and type alias in source order before it maps anything
// else, so that a struct is named after the first named declaration of its
// structure (WSL-I-0005 decision A). It returns the error of mapping t, if
// any.
func (m *Mapper) DeclareShape(t tsc.Type, name string, decl any) error {
	r := m.of(t)
	if r.err != nil {
		return r.err
	}
	if s := r.rep.shape; (r.rep.kind == KindStruct || r.rep.kind == KindTuple) && !s.named {
		s.hint, s.named, s.Decl = name, true, decl
		if m.namer != nil {
			s.name = m.namer(name)
		}
	}
	if i := r.rep.iface; r.rep.kind == KindIface && !i.named {
		i.hint, i.named, i.Decl = name, true, decl
		if m.namer != nil {
			i.name = m.namer(name)
		}
	}
	if u := r.rep.union; r.rep.kind == KindUnion && !u.named {
		u.hint, u.named, u.Decl = name, true, decl
		if m.namer != nil {
			u.name = m.namer(name)
		}
	}
	return nil
}

// NameShapes gives every shape mapped so far its Go name, namer(hint) in the
// order they were mapped, and names every shape mapped later with namer as
// it is mapped. namer must return a Go identifier that is unique in the
// generated package, such as names.Scope.Fresh of the package scope.
func (m *Mapper) NameShapes(namer func(hint string) string) {
	m.namer = namer
	// Classes first, so that a class keeps its own name where it can.
	for _, c := range m.classes {
		m.nameClass(c)
	}
	for _, i := range m.ifaces {
		i.name = namer(i.hint)
	}
	for _, u := range m.unionOrder {
		u.name = namer(u.hint)
	}
	for _, s := range m.order {
		s.name = namer(s.hint)
	}
	for _, c := range m.classes {
		m.nameStatics(c)
	}
}

// Shapes returns the shapes mapped so far, in the order they were mapped.
func (m *Mapper) Shapes() []*Shape { return slices.Clone(m.order) }

// IsTypeName reports whether name is the Go name of a type that the types
// mapped so far are represented by: a class, a behavioural interface, a union
// of object types or a data shape. It is meaningful once they have their
// names (see NameShapes), which nothing else in the generated package has.
func (m *Mapper) IsTypeName(name string) bool {
	return slices.ContainsFunc(m.classes, func(c *Class) bool { return c.GoName() == name }) ||
		slices.ContainsFunc(m.ifaces, func(i *Iface) bool { return i.GoName() == name }) ||
		slices.ContainsFunc(m.unionOrder, func(u *Union) bool { return u.GoName() == name }) ||
		slices.ContainsFunc(m.order, func(s *Shape) bool { return s.GoName() == name })
}
