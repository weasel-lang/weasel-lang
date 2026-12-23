package typemap

import (
	"fmt"
	"go/ast"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
)

// Union is the Go interface of a union of object types (WSL-A-0003 rule 4,
// WSL-T-0038): a discriminated union of data shapes, a union of data shapes
// that the program tells apart with 'in', a union of classes that it tells
// apart with instanceof, or a mix of these. Its values are Go interface
// values (KindUnion) holding the object: the *S of a data shape, or for an
// object of a class its most-derived object (as a behavioural interface's
// values do), so that === is Go's == and a type assertion recovers the
// member.
//
// Its members are the distinct representations of the union's object
// types: a Struct per data shape (one per structure, WSL-I-0005 decision
// A, the literal types of its properties included) and a Class per class.
// Two TypeScript unions of the same members are one Union. A union whose
// object types all map to one representation is that representation, not a
// Union.
//
// The interface is sealed: it has an unexported marker method, which the
// lowering declares on each member's struct (a struct may belong to
// several unions, so each union has its own marker), and the getters
// through which the program reads the properties that all members have
// (the discriminant among them), declared on each member too. A union whose
// members are all members of another one (U2 ⊆ U1, a class counting as a
// member of a union that has one of its base classes) embeds that union's
// interface, so that a value of U2 is one of U1 in Go as it is. The
// lowering decides the Go names and writes the declarations.
type Union struct {
	id      int
	members []Rep
	hint    string
	named   bool
	name    string
	used    bool
	// Decl is the declaration that names the union (a type alias
	// declaration), or nil; opaque here.
	Decl any
}

// UnionRep returns the representation of the values of the union u.
func UnionRep(u *Union) Rep { return Rep{kind: KindUnion, union: u} }

// Union returns the union of a Union representation, or nil for other
// kinds.
func (r Rep) Union() *Union { return r.union }

// Members returns the representations of the union's members (a copy): a
// Struct or a Class each, that cannot be absent.
func (u *Union) Members() []Rep { return slices.Clone(u.members) }

// GoName returns the Go type name of the union's interface (see
// Mapper.NameShapes).
func (u *Union) GoName() string {
	if u.name != "" {
		return u.name
	}
	return u.hint
}

// Named reports whether u is named after a declaration (a type alias).
func (u *Union) Named() bool { return u.named }

// TypeName returns a new identifier for the Go type name and records that
// generated code uses it.
func (u *Union) TypeName() ast.Expr {
	u.used = true
	return ast.NewIdent(u.GoName())
}

// Used reports whether generated code refers to the Go type.
func (u *Union) Used() bool { return u.used }

// Covers reports whether a value of representation r (a Struct or a Class
// that cannot be absent) can be a value of u as it is: r is a member, or
// an object of a subclass of a member class.
func (u *Union) Covers(r Rep) bool {
	for _, m := range u.members {
		switch {
		case m.Equal(r):
			return true
		case m.kind == KindClass && r.kind == KindClass && r.class.Inherits(m.class):
			return true
		}
	}
	return false
}

// Includes reports whether every member of v is covered by u (see Covers):
// a value of v is one of u.
func (u *Union) Includes(v *Union) bool {
	for _, m := range v.members {
		if !u.Covers(m) {
			return false
		}
	}
	return true
}

// Classes returns the classes among the members.
func (u *Union) Classes() []*Class {
	var out []*Class
	for _, m := range u.members {
		if m.kind == KindClass {
			out = append(out, m.class)
		}
	}
	return out
}

// objectUnion maps the members of a union other than null and undefined,
// rest, if they are all object types that map to a data shape or a class:
// to their one representation, if they all map to the same one, else to a
// Union. It reports false, with no result, if some member is another kind
// of type (a primitive, an array, a function, an error, a behavioural
// interface), which leaves the union to the other rules of Mapper.union. A
// discriminated union whose discriminants cannot be told apart is not
// supported (see discriminants).
func (m *Mapper) objectUnion(t tsc.Type, rest []tsc.Type) (result, bool) {
	var reps []Rep
	for _, member := range rest {
		if member.Kind() != tsc.KindObject || IsErrorType(member) || m.c.IsArrayType(member) || m.c.IsTupleType(member) ||
			IsBehavioural(m.c, member) || len(m.c.CallSignatures(member)) > 0 {
			return result{}, false
		}
		r := m.of(member)
		if r.err != nil {
			return m.because(t, r.err), true
		}
		if r.rep.kind != KindStruct && r.rep.kind != KindClass {
			return result{}, false
		}
		if !slices.ContainsFunc(reps, r.rep.Equal) {
			reps = append(reps, r.rep)
		}
	}
	if len(reps) == 1 {
		return result{rep: reps[0]}, true
	}
	if why := m.discriminants(rest); why != "" {
		return m.unsupported(t, why), true
	}
	keys := make([]string, len(reps))
	for i, r := range reps {
		var b strings.Builder
		r.key(&b)
		keys[i] = b.String()
	}
	slices.Sort(keys)
	key := strings.Join(keys, "|")
	if u, ok := m.unions[key]; ok {
		return result{rep: UnionRep(u)}, true
	}
	u := &Union{id: len(m.unionOrder), members: reps, hint: unionHint(reps)}
	if m.namer != nil {
		u.name = m.namer(u.hint)
	}
	m.unions[key] = u
	m.unionOrder = append(m.unionOrder, u)
	return result{rep: UnionRep(u)}, true
}

// unionHint returns the name of a union that no declaration names: Union
// followed by the names of its first four members.
func unionHint(reps []Rep) string {
	var b strings.Builder
	b.WriteString("Union")
	for i, r := range reps {
		if i == 4 {
			b.WriteString("_etc")
			break
		}
		switch r.kind {
		case KindStruct:
			b.WriteString("_" + r.shape.GoName())
		case KindClass:
			b.WriteString("_" + r.class.GoName())
		}
	}
	return b.String()
}

// discriminants checks the discriminants of a union of object types
// (members, without null and undefined) and returns why the union cannot be
// represented, or "". A discriminant is a property that every member has
// and that has a literal type ("circle", 1, true, or a union of such) in
// at least one of them: TypeScript narrows the union by comparing it.
//
//   - The members must agree on its representation: a discriminant that is
//     a string in one member and a number in another would make its value a
//     mixed union.
//   - If some discriminant has a literal type in every member, the members
//     must be told apart by one: two members whose values overlap for every
//     such discriminant ({ kind: "a"; x: number } | { kind: "a"; y: string })
//     are not a discriminated union.
func (m *Mapper) discriminants(members []tsc.Type) string {
	if len(members) < 2 {
		return ""
	}
	type prop struct {
		name string
		reps []Rep
		lits [][]string // per member: the literal values, or nil if not literal
	}
	var props []*prop
	byName := map[string]*prop{}
	for i, member := range members {
		for _, p := range m.c.Properties(member) {
			name := p.Name()
			if !p.IsProperty() {
				continue
			}
			d := byName[name]
			if d == nil {
				if i > 0 {
					continue // not in an earlier member
				}
				d = &prop{name: name, reps: make([]Rep, len(members)), lits: make([][]string, len(members))}
				byName[name] = d
				props = append(props, d)
			}
			pt := m.c.TypeOfSymbol(p)
			if p.IsOptional() {
				pt = m.c.NonMissingTypeOfSymbol(p)
			}
			r := m.of(pt)
			if r.err == nil {
				d.reps[i] = r.rep
			}
			d.lits[i] = literalValues(m.c, pt)
		}
	}
	var all []*prop // the discriminants with a literal type in every member
	for _, d := range props {
		literal, everywhere, inAll := false, true, true
		for i := range members {
			if d.reps[i].IsZero() {
				inAll = false
				break
			}
			if d.lits[i] != nil {
				literal = true
			} else {
				everywhere = false
			}
		}
		if !inAll || !literal {
			continue
		}
		for i := 1; i < len(members); i++ {
			if !d.reps[i].Equal(d.reps[0]) {
				return fmt.Sprintf("its members disagree on the type of the discriminant '%s' ('%s' in '%s' and '%s' in '%s'); a discriminant must have one primitive type in every member", d.name,
					m.c.TypeToString(m.propertyType(members[0], d.name)), m.c.TypeToString(members[0]), m.c.TypeToString(m.propertyType(members[i], d.name)), m.c.TypeToString(members[i]))
			}
		}
		if everywhere {
			all = append(all, d)
		}
	}
	if len(all) == 0 {
		return ""
	}
	for i := range members {
		for j := i + 1; j < len(members); j++ {
			ri, _ := unwrap(m.of(members[i]))
			rj, _ := unwrap(m.of(members[j]))
			if ri.Equal(rj) {
				continue // one struct: told apart by the value only
			}
			separated := false
			for _, d := range all {
				if !overlap(d.lits[i], d.lits[j]) {
					separated = true
					break
				}
			}
			if !separated {
				d := all[0]
				return fmt.Sprintf("its members '%s' and '%s' have the same value %s of the discriminant '%s'; a discriminated union needs a different value of the discriminant in each member",
					m.c.TypeToString(members[i]), m.c.TypeToString(members[j]), firstCommon(d.lits[i], d.lits[j]), d.name)
			}
		}
	}
	return ""
}

// propertyType returns the type of the property name of t, for messages.
func (m *Mapper) propertyType(t tsc.Type, name string) tsc.Type {
	for _, p := range m.c.Properties(t) {
		if p.Name() == name {
			if p.IsOptional() {
				return m.c.NonMissingTypeOfSymbol(p)
			}
			return m.c.TypeOfSymbol(p)
		}
	}
	return tsc.Type{}
}

func overlap(a, b []string) bool {
	for _, x := range a {
		if slices.Contains(b, x) {
			return true
		}
	}
	return false
}

func firstCommon(a, b []string) string {
	for _, x := range a {
		if slices.Contains(b, x) {
			return x
		}
	}
	return ""
}

// literalValues returns the values of t as tsc writes them ("circle", 1,
// true), sorted, if t is a literal type or a union of literal types (with
// null and undefined left out), else nil. boolean, the union true | false,
// is not a literal type here: it admits every boolean.
func literalValues(c *tsc.Checker, t tsc.Type) []string {
	members := t.UnionMembers()
	if members == nil {
		members = []tsc.Type{t}
	}
	var out []string
	for _, member := range members {
		switch member.Kind() {
		case tsc.KindUndefined, tsc.KindNull:
		case tsc.KindStringLiteral, tsc.KindNumberLiteral, tsc.KindBooleanLiteral:
			if s := c.TypeToString(member); !slices.Contains(out, s) {
				out = append(out, s)
			}
		default:
			return nil
		}
	}
	if len(out) == 0 || slices.Contains(out, "true") && slices.Contains(out, "false") {
		return nil
	}
	slices.Sort(out)
	return out
}

// Unions returns the unions mapped so far, in the order they were mapped.
func (m *Mapper) Unions() []*Union { return slices.Clone(m.unionOrder) }

// UnionMember returns what the property or method name of every member
// of u is: a method, and the Func that its Func in every member class fits; or a
// property, and the representation of its value as a value of the union t
// (the union of its types in the members, with undefined added where it
// is optional in some), to which each member's field or getter converts.
// It returns why not, if the members disagree.
func (m *Mapper) UnionMember(u *Union, name string, t tsc.Type) (bool, Rep, string) {
	methods, props := 0, 0
	var fn Rep
	for _, mr := range u.Members() {
		switch mr.Kind() {
		case KindStruct:
			if _, ok := mr.Shape().Field(name); !ok {
				return false, Rep{}, fmt.Sprintf("a member has no property '%s'", name)
			}
			props++
		case KindClass:
			mem, ok := mr.Class().Member(name, false)
			if !ok {
				return false, Rep{}, fmt.Sprintf("the class '%s' has no member '%s'", mr.Class().Name(), name)
			}
			switch {
			case mem.Kind == tsc.MemberMethod:
				switch {
				case methods == 0 || fn.Fits(mem.Rep):
					fn = mem.Rep
				case !mem.Rep.Fits(fn):
					return false, Rep{}, fmt.Sprintf("the method '%s' has different signatures (in Go) in the member classes", name)
				}
				methods++
			case mem.IsAccessor() && !mem.HasGet:
				return false, Rep{}, fmt.Sprintf("the class '%s' has a setter but no getter for '%s'", mr.Class().Name(), name)
			default:
				props++
			}
		}
	}
	switch {
	case methods > 0 && props > 0:
		return false, Rep{}, fmt.Sprintf("'%s' is a method in some members and a property in others", name)
	case methods > 0:
		return true, fn, ""
	}
	var prop tsc.Symbol
	for _, p := range m.c.Properties(t) {
		if p.Name() == name {
			prop = p
		}
	}
	if prop.IsZero() {
		return false, Rep{}, fmt.Sprintf("it has no property '%s'", name)
	}
	pt := m.c.TypeOfSymbol(prop)
	optional := prop.IsOptional()
	if optional {
		pt = m.c.NonMissingTypeOfSymbol(prop)
	}
	rep, err := m.Of(pt)
	if err != nil {
		return false, Rep{}, fmt.Sprintf("the type of '%s' in the members together, '%s', is not supported yet", name, m.c.TypeToString(pt))
	}
	if optional {
		rep = rep.WithUndefined()
	}
	for _, mr := range u.Members() {
		from := MemberValueRep(mr, name)
		if _, ok := Convert(from, rep); !ok {
			return false, Rep{}, fmt.Sprintf("the members' properties '%s' have different types (in Go)", name)
		}
	}
	return false, rep, ""
}

// MemberValueRep returns the representation of the property name of an
// object of the member m: its field's, or its getter's.
func MemberValueRep(m Rep, name string) Rep {
	if s := m.Shape(); s != nil {
		f, _ := s.Field(name)
		return f.Rep
	}
	mem, _ := m.Class().Member(name, false)
	if mem.Kind == tsc.MemberField {
		return m.Class().Fields()[mem.Field].Rep
	}
	return mem.Rep
}
