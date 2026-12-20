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

// Class is the Go struct of a class declared by the program (WSL-A-0003
// Classes, WSL-T-0034): struct C, used as *C (KindClass), with a field per
// instance field (the parameter properties of the constructor included) and
// a Go method per method and per accessor. Unlike a data shape, a class is
// nominal: two classes with the same members are two structs, as instanceof
// tells their objects apart. A Class belongs to the Mapper that made it;
// Reps of it compare equal by pointer.
//
// The instance fields are in the order in which JavaScript defines them on
// a new object (see tsc.Checker.ClassMembers): the parameter properties
// first, then the property declarations in source order. That is the
// order in which Node.js prints them, so a class needs no property order of
// its own (WSL-I-0005 decision B): every property a class's object can
// have is a declared field, defined when the object is constructed.
//
// Static fields and methods are package-level variables and functions
// (WSL-I-0005 decision F), named after the class and the member (C_count).
type Class struct {
	id    int
	tsc   tsc.Symbol
	hint  string
	name  string
	ctor  string
	ctorH string
	used  bool
	// members are the class's members, in the order of ClassMembers, with
	// a getter and a setter of one name merged into one accessor member
	// (at the place of the first).
	members []Member
	// fields are the instance fields, in definition order.
	fields []Field
	// err is the reason the class has no representation, once its members
	// have been mapped; Reps handed out while they were being mapped (to
	// the class's own fields, say) point to it all the same.
	err *Unsupported
	// Decl is the class declaration (the syntax node), opaque here.
	Decl any
}

// Member is a member of a class: a field, a method or an accessor, static
// or not.
type Member struct {
	tsc.ClassMember
	// GoName is the Go name of an instance field or method in the struct, of
	// an accessor's getter method, or, for a static member, of the package-
	// level variable or function.
	GoName string
	// SetGoName is the Go name of the setter method of an accessor that has
	// a setter.
	SetGoName string
	// HasGet and HasSet report an accessor's getter and setter.
	HasGet, HasSet bool
	// Rep is the representation of a field, of the value of an accessor,
	// and the Func of a method.
	Rep Rep
	// Field is the index of an instance field in the class's fields.
	Field int
	hint  string
}

// IsAccessor reports whether m is an accessor (a getter, a setter or both).
func (m Member) IsAccessor() bool {
	return m.Kind == tsc.MemberGetter || m.Kind == tsc.MemberSetter
}

// SelfField is a name that no member of a class takes in its struct: it is
// kept for the field in which the virtual dispatch of WSL-T-0035 will hold
// the most-derived object.
const SelfField = "self"

// Name returns the class's name in TypeScript.
func (c *Class) Name() string { return c.tsc.Name() }

// Symbol returns the class's symbol.
func (c *Class) Symbol() tsc.Symbol { return c.tsc }

// GoName returns the Go type name of the class (see Mapper.NameShapes).
func (c *Class) GoName() string {
	if c.name != "" {
		return c.name
	}
	return c.hint
}

// ConstructorName returns the Go name of the function that constructs the
// class's objects (NewC).
func (c *Class) ConstructorName() string {
	if c.ctor != "" {
		return c.ctor
	}
	return c.ctorH
}

// TypeName returns a new identifier for the class's Go type name and
// records that generated code uses it.
func (c *Class) TypeName() ast.Expr {
	c.used = true
	return ast.NewIdent(c.GoName())
}

// Used reports whether generated code refers to the class's Go type.
func (c *Class) Used() bool { return c.used }

// Members returns the class's members (a copy), in definition order.
func (c *Class) Members() []Member { return slices.Clone(c.members) }

// Member returns the member named name (as written, "#x" for a private
// name) that is static or not.
func (c *Class) Member(name string, static bool) (Member, bool) {
	for _, m := range c.members {
		if m.Name == name && m.Static == static {
			return m, true
		}
	}
	return Member{}, false
}

// Fields returns the instance fields (a copy), in definition order. A
// private field (#x) is Hidden.
func (c *Class) Fields() []Field { return slices.Clone(c.fields) }

// GoDecl returns the Go declaration of the class's struct type, with a
// field per instance field.
func (c *Class) GoDecl() *ast.GenDecl {
	st := &ast.StructType{Fields: &ast.FieldList{}}
	for _, f := range c.fields {
		st.Fields.List = append(st.Fields.List, &ast.Field{Names: []*ast.Ident{ast.NewIdent(f.GoName)}, Type: f.Rep.GoType()})
	}
	return &ast.GenDecl{Tok: token.TYPE, Specs: []ast.Spec{&ast.TypeSpec{Name: ast.NewIdent(c.GoName()), Type: st}}}
}

// Class returns the class of a Class representation, or nil for other
// kinds.
func (r Rep) Class() *Class { return r.class }

// ClassRep returns *C, the representation of the objects of the class c.
func ClassRep(c *Class) Rep { return Rep{kind: KindClass, class: c} }

// class maps the instance type t of a class declared by the program.
func (m *Mapper) class(t tsc.Type) result {
	sym := t.Symbol()
	if c := m.classTypes[t]; c != nil {
		return classResult(c)
	}
	switch {
	case sym.ClassDeclaration() == nil || sym.IsInDeclarationFile():
		return m.unsupported(t, "")
	case len(m.c.TypeArguments(t)) > 0 || t != m.c.DeclaredTypeOfSymbol(sym):
		return m.unsupported(t, "generic classes are not supported yet")
	}
	c := &Class{id: len(m.classes), tsc: sym, hint: sym.Name(), ctorH: "New" + sym.Name()}
	m.classTypes[t] = c
	m.classes = append(m.classes, c)
	if m.namer != nil {
		m.nameClass(c)
	}
	scope := names.NewScope(nil)
	for _, n := range []string{ObjectMethod, PropMethod, OrderMethod, OrderField, SelfField} {
		scope.Reserve(n)
	}
	fail := func(member string, inner *Unsupported) result {
		r := m.because(t, inner)
		r.err.Reason = fmt.Sprintf("the type of its member '%s' is not supported yet", member)
		if inner.Reason != "" {
			r.err.Reason += ": " + inner.Reason
		}
		c.err = r.err
		return r
	}
	accessors := map[string]int{} // the index in members of an accessor, by name
	for _, cm := range m.c.ClassMembers(sym) {
		mem := Member{ClassMember: cm, Field: -1}
		var r result
		switch cm.Kind {
		case tsc.MemberField:
			r = m.of(m.c.TypeOfSymbol(cm.Symbol))
		case tsc.MemberMethod:
			r = m.signature(m.c.SignatureFromDeclaration(cm.Node))
		case tsc.MemberGetter:
			r = m.of(m.c.ReturnTypeOfSignature(m.c.SignatureFromDeclaration(cm.Node)))
		case tsc.MemberSetter:
			r = m.of(m.c.TypeOfParameter(m.c.SignatureFromDeclaration(cm.Node), 0))
		}
		if r.err != nil {
			return fail(cm.Name, r.err)
		}
		mem.Rep = r.rep
		if mem.IsAccessor() {
			key := cm.Name
			if cm.Static {
				key = "static " + key
			}
			if i, ok := accessors[key]; ok {
				prev := &c.members[i]
				if !prev.Rep.Equal(mem.Rep) {
					c.err = &Unsupported{Subject: m.c.TypeToString(t), Reason: fmt.Sprintf("the getter and the setter of '%s' have different types", cm.Name)}
					return result{err: c.err}
				}
				prev.HasGet = prev.HasGet || cm.Kind == tsc.MemberGetter
				prev.HasSet = prev.HasSet || cm.Kind == tsc.MemberSetter
				continue
			}
			accessors[key] = len(c.members)
			mem.HasGet, mem.HasSet = cm.Kind == tsc.MemberGetter, cm.Kind == tsc.MemberSetter
		}
		c.members = append(c.members, mem)
	}
	// Go names: the instance fields first, in definition order, then the
	// methods and accessors; the static members are named in the package
	// scope (see nameClass).
	base := func(name string) string { return strings.TrimPrefix(name, "#") }
	declare := func(mem *Member, prefix string) string {
		if mem.Private || prefix != "" {
			return scope.Fresh(prefix + base(mem.Name))
		}
		return scope.Declare(mem.Name, false)
	}
	for i := range c.members {
		mem := &c.members[i]
		if mem.Kind != tsc.MemberField || mem.Static {
			continue
		}
		mem.GoName = declare(mem, "")
		mem.Field = len(c.fields)
		c.fields = append(c.fields, Field{Name: mem.Name, GoName: mem.GoName, Rep: mem.Rep, Index: len(c.fields), Hidden: mem.Private})
	}
	for i := range c.members {
		mem := &c.members[i]
		switch {
		case mem.Static:
			mem.hint = c.hint + "_" + base(mem.Name)
			mem.GoName = mem.hint
		case mem.Kind == tsc.MemberMethod:
			mem.GoName = declare(mem, "")
		case mem.IsAccessor():
			if mem.HasGet {
				mem.GoName = declare(mem, "get_")
			}
			if mem.HasSet {
				mem.SetGoName = declare(mem, "set_")
			}
		}
	}
	if m.namer != nil {
		m.nameStatics(c)
	}
	return classResult(c)
}

func classResult(c *Class) result {
	if c.err != nil {
		return result{err: c.err}
	}
	return result{rep: Rep{kind: KindClass, class: c}}
}

// nameClass gives the class c and its constructor their Go names with the
// Mapper's namer.
func (m *Mapper) nameClass(c *Class) {
	c.name = m.namer(c.hint)
	c.ctor = m.namer(c.ctorH)
}

// nameStatics gives the static members of c their Go names with the
// Mapper's namer.
func (m *Mapper) nameStatics(c *Class) {
	for i := range c.members {
		if mem := &c.members[i]; mem.Static {
			mem.GoName = m.namer(mem.hint)
		}
	}
}

// Classes returns the classes mapped so far, in the order they were mapped.
func (m *Mapper) Classes() []*Class { return slices.Clone(m.classes) }
