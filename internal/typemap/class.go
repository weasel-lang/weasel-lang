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
	// base is the class that this one extends, or nil (WSL-T-0035).
	base *Class
	// abstract reports an abstract class.
	abstract bool
	// own is the index in fields of the first field that the class itself
	// declares: the fields before it are its base's.
	own int
	// scope holds the Go names of the members of the class and of its
	// bases, which a subclass's names must not take (see layout).
	scope *names.Scope
	// laidOut reports that the fields and the Go names of the members are
	// decided (see layout); pending holds the subclasses that wait for it.
	laidOut bool
	pending []*Class
	// cast is the Go name of the function that converts the most-derived
	// object of a hierarchy to this class (see SetCastName); castUsed
	// records that generated code calls it.
	cast     string
	castUsed bool
	// errorBase is "Error", "TypeError" or "RangeError" for a class that
	// extends that class of the standard library (WSL-T-0036), "" for any
	// other; see ErrorBase.
	errorBase string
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
	// Owner is the class that declares the member: the class itself, or
	// for an inherited member (see Class.Member) one of its bases.
	Owner *Class
	// Overrides reports an instance member that redeclares a member of a
	// base class: a method or accessor that overrides it, or a field that
	// defines it again. It has the Go names of the member it overrides.
	Overrides bool
	hint      string
}

// IsAccessor reports whether m is an accessor (a getter, a setter or both).
func (m Member) IsAccessor() bool {
	return m.Kind == tsc.MemberGetter || m.Kind == tsc.MemberSetter
}

// SelfField is a name that no member of a class takes in its struct: the
// field of the root class of a hierarchy in which the virtual dispatch of
// WSL-T-0035 holds the most-derived object.
const SelfField = "self"

// SelfMethod is the method of the classes of a hierarchy that returns the
// most-derived object (rt.SelfObject), which no member takes either.
const SelfMethod = "JSSelf"

// ErrorField is the name of the field of rt.Error that the root of a
// hierarchy of subclasses of Error embeds (see Class.ErrorBase), which no
// member takes.
const ErrorField = "Error"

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

// Members returns the members that the class itself declares (a copy), in
// definition order, overrides included.
func (c *Class) Members() []Member { return slices.Clone(c.members) }

// Member returns the member named name (as written, "#x" for a private
// name) that is static or not: the class's own, or else the one it
// inherits from the nearest base that declares it. A private name is never
// inherited: each class's #x is its own.
func (c *Class) Member(name string, static bool) (Member, bool) {
	for k := c; k != nil; k = k.base {
		for _, m := range k.members {
			if m.Name == name && m.Static == static && (k == c || !m.Private) {
				return m, true
			}
		}
	}
	return Member{}, false
}

// OwnMember returns the member named name that the class itself declares,
// static or not.
func (c *Class) OwnMember(name string, static bool) (Member, bool) {
	for _, m := range c.members {
		if m.Name == name && m.Static == static {
			return m, true
		}
	}
	return Member{}, false
}

// Base returns the class that c extends, or nil: nil also for a class
// that extends Error, TypeError or RangeError (see ErrorBase).
func (c *Class) Base() *Class { return c.base }

// ErrorBase returns "Error", "TypeError" or "RangeError" if c is a subclass
// of that class of the standard library, directly or through classes of the
// program, else "". The root of such a class's hierarchy embeds rt.Error
// (ErrorField), and a value of the class is an error: it may be thrown, and
// flows into a slot of type Error as the rt.Error inside it (ErrorUpcast).
func (c *Class) ErrorBase() string { return c.Root().errorBase }

// IsError reports whether c is a subclass of Error, TypeError or RangeError
// (see ErrorBase).
func (c *Class) IsError() bool { return c.ErrorBase() != "" }

// Abstract reports whether c is an abstract class.
func (c *Class) Abstract() bool { return c.abstract }

// Inherits reports whether c is a or a subclass of a, directly or not.
func (c *Class) Inherits(a *Class) bool {
	for k := c; k != nil; k = k.base {
		if k == a {
			return true
		}
	}
	return false
}

// Root returns the class at the top of c's chain of bases: c itself if it
// extends nothing.
func (c *Class) Root() *Class {
	k := c
	for k.base != nil {
		k = k.base
	}
	return k
}

// OwnFields returns the instance fields that the class itself adds to its
// base's (a copy): the fields its struct declares besides the embedded
// base.
func (c *Class) OwnFields() []Field { return slices.Clone(c.fields[c.own:]) }

// SetCastName sets the Go name of the function that converts the
// most-derived object of the class's hierarchy, held in Go any, to this
// class (*C), or returns nil if it is not one: func asC(o any) *C. Lowering
// declares it where it is used (CastUsed); Downcast calls it.
func (c *Class) SetCastName(name string) { c.cast = name }

// CastName returns the name SetCastName set, and records that generated
// code calls the function.
func (c *Class) CastName() string {
	c.castUsed = true
	return c.cast
}

// CastUsed reports whether generated code calls the function of
// SetCastName.
func (c *Class) CastUsed() bool { return c.castUsed }

// Fields returns the instance fields (a copy), in definition order. A
// private field (#x) is Hidden.
func (c *Class) Fields() []Field { return slices.Clone(c.fields) }

// GoDecl returns the Go declaration of the class's struct type: its base's
// struct embedded, if it has a base, then a field per instance field that
// the class adds.
func (c *Class) GoDecl() *ast.GenDecl {
	st := &ast.StructType{Fields: &ast.FieldList{}}
	if c.base != nil {
		st.Fields.List = append(st.Fields.List, &ast.Field{Type: c.base.TypeName()})
	}
	if c.errorBase != "" {
		st.Fields.List = append(st.Fields.List, &ast.Field{Type: &ast.SelectorExpr{X: ast.NewIdent(RuntimePackage), Sel: ast.NewIdent(ErrorField)}})
	}
	for _, f := range c.fields[c.own:] {
		st.Fields.List = append(st.Fields.List, &ast.Field{Names: []*ast.Ident{ast.NewIdent(f.GoName)}, Type: f.Rep.GoType()})
	}
	keepIdentity(st)
	return &ast.GenDecl{Tok: token.TYPE, Specs: []ast.Spec{&ast.TypeSpec{Name: ast.NewIdent(c.GoName()), Type: st}}}
}

// keepIdentity gives the struct st of objects without fields a blank one:
// Go may give two variables of size zero the same address, and an object's
// address is its identity (for === and as a key of a Map or a Set).
func keepIdentity(st *ast.StructType) {
	if len(st.Fields.List) == 0 {
		st.Fields.List = []*ast.Field{{Names: []*ast.Ident{ast.NewIdent("_")}, Type: ast.NewIdent("byte")}}
	}
}

// Class returns the class of a Class representation, or nil for other
// kinds.
func (r Rep) Class() *Class { return r.class }

// ClassRep returns *C, the representation of the objects of the class c.
func ClassRep(c *Class) Rep { return Rep{kind: KindClass, class: c} }

// class maps the instance type t of a class declared by the program.
//
// A class that extends another (WSL-T-0035) maps its base first. Its
// members are its own; its fields are its base's followed by those it adds,
// and the Go names of its members come from a scope nested in its base's
// (see layout), so that an override gets the name of the member it
// overrides and no other member takes a name of the base's. A class whose
// base is still being mapped (the base refers to it, as a field of type
// D[] in B does) is laid out when its base is.
func (m *Mapper) class(t tsc.Type) result {
	sym := t.Symbol()
	if c := m.classTypes[t]; c != nil {
		return classResult(c)
	}
	dt := m.c.DeclaredTypeOfSymbol(sym)
	switch {
	case sym.ClassDeclaration() == nil || sym.IsInDeclarationFile():
		return m.unsupported(t, "")
	case len(m.c.TypeArguments(dt)) > 0:
		return m.unsupported(t, "generic classes are not supported yet")
	case t != dt:
		// The class instantiated with a this type (the type of 'super' in
		// a subclass's members, B<this>), which is the class.
		return m.of(dt)
	}
	c := &Class{id: len(m.classes), tsc: sym, hint: sym.Name(), ctorH: "New" + sym.Name(), abstract: sym.IsAbstractClass()}
	m.classTypes[t] = c
	m.classes = append(m.classes, c)
	if m.namer != nil {
		m.nameClass(c)
	}
	fail := func(err *Unsupported) result {
		m.failClass(c, err)
		return result{err: err}
	}
	if bs, _ := m.c.BaseClass(sym); !bs.IsZero() {
		if name, ok := ErrorName(bs); ok {
			c.errorBase = name
		} else if !bs.IsClass() || bs.ClassDeclaration() == nil || bs.IsInDeclarationFile() {
			return fail(&Unsupported{Subject: m.c.TypeToString(t), Reason: fmt.Sprintf("extending '%s' is not supported yet: a class can extend only a class that the program declares", bs.Name())})
		}
		if c.errorBase == "" {
			r := m.of(m.c.DeclaredTypeOfSymbol(bs))
			if r.err != nil {
				u := m.because(t, r.err).err
				u.Reason = fmt.Sprintf("its base class '%s' is not supported", bs.Name())
				if r.err.Reason != "" {
					u.Reason += ": " + r.err.Reason
				}
				return fail(u)
			}
			c.base = r.rep.Class()
		}
	}
	accessors := map[string]int{} // the index in members of an accessor, by name
	for _, cm := range m.c.ClassMembers(sym) {
		mem := Member{ClassMember: cm, Field: -1, Owner: c}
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
			u := m.because(t, r.err).err
			u.Reason = fmt.Sprintf("the type of its member '%s' is not supported yet", cm.Name)
			if r.err.Reason != "" {
				u.Reason += ": " + r.err.Reason
			}
			return fail(u)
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
					return fail(&Unsupported{Subject: m.c.TypeToString(t), Reason: fmt.Sprintf("the getter and the setter of '%s' have different types", cm.Name)})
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
	if c.err == nil {
		m.layout(c)
	}
	return classResult(c)
}

// failClass records err as the reason the class c has no representation,
// and the classes that wait for c to be laid out (see layout) as having
// none either.
func (m *Mapper) failClass(c *Class, err *Unsupported) {
	if c.err != nil {
		return
	}
	c.err = err
	for _, d := range c.pending {
		m.failClass(d, &Unsupported{Subject: d.Name(), Reason: fmt.Sprintf("its base class '%s' is not supported", c.Name())})
	}
	c.pending = nil
}

// layout decides the fields of the class c, whose members are mapped, and
// the Go names of its members, once its base is laid out (else c waits for
// it), and then lays out the subclasses that wait for c.
//
// The Go names live in a names.Scope nested in the base's: the fixed names
// of generated code (JSObject, self, …) are reserved in the scope of the
// root of the hierarchy, and each subclass reserves its base's type name,
// the name of the field that embeds the base. An instance member that
// redeclares a member of a base (not a private name, which is the class's
// own) takes that member's Go names, and must be of the same kind (field,
// method or accessor, with the same getter and setter) and representation:
// Go's method of the same name must have the same signature for the
// hierarchy's interface, and a field is stored once. Any other member
// gets a name that no member of a base has.
func (m *Mapper) layout(c *Class) {
	if b := c.base; b != nil && !b.laidOut {
		if b.err != nil {
			m.failClass(c, &Unsupported{Subject: c.Name(), Reason: fmt.Sprintf("its base class '%s' is not supported", b.Name())})
			return
		}
		b.pending = append(b.pending, c)
		return
	}
	var scope *names.Scope
	if c.base == nil {
		scope = names.NewScope(nil)
		for _, n := range []string{ObjectMethod, PropMethod, OrderMethod, OrderField, SelfField, SelfMethod} {
			scope.Reserve(n)
		}
		if c.errorBase != "" {
			scope.Reserve(ErrorField)
		}
	} else {
		scope = names.NewScope(c.base.scope)
		scope.Reserve(names.Base(c.base.GoName(), false))
		c.fields = slices.Clone(c.base.fields)
	}
	c.scope = scope
	c.own = len(c.fields)
	for i := range c.members {
		mem := &c.members[i]
		if mem.Static || mem.Private || c.base == nil {
			continue
		}
		bm, ok := c.base.Member(mem.Name, false)
		if !ok {
			continue
		}
		if why := overrideProblem(*mem, bm); why != "" {
			m.failClass(c, &Unsupported{Subject: c.Name(), Reason: why})
			return
		}
		mem.GoName, mem.SetGoName, mem.Field, mem.Overrides = bm.GoName, bm.SetGoName, bm.Field, true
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
		if mem.Kind != tsc.MemberField || mem.Static || mem.Overrides {
			continue
		}
		mem.GoName = declare(mem, "")
		mem.Field = len(c.fields)
		c.fields = append(c.fields, Field{Name: mem.Name, GoName: mem.GoName, Rep: mem.Rep, Index: len(c.fields), Hidden: mem.Private})
	}
	for i := range c.members {
		mem := &c.members[i]
		switch {
		case mem.Overrides:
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
	c.laidOut = true
	pending := c.pending
	c.pending = nil
	for _, d := range pending {
		m.layout(d)
	}
}

// overrideProblem returns why the instance member mem cannot redeclare the
// member bm of a base class, or "".
func overrideProblem(mem, bm Member) string {
	kind := func(m Member) string {
		switch {
		case m.Kind == tsc.MemberField:
			return "a field"
		case m.Kind == tsc.MemberMethod:
			return "a method"
		case m.HasGet && m.HasSet:
			return "an accessor with a getter and a setter"
		case m.HasGet:
			return "an accessor with a getter only"
		}
		return "an accessor with a setter only"
	}
	base := bm.Owner.Name()
	switch {
	case mem.Kind == tsc.MemberField && bm.Kind == tsc.MemberField && !mem.Initializer:
		return fmt.Sprintf("its field '%s' redeclares the field of '%s' without an initializer: JavaScript defines the field again, as undefined, when super(…) returns. Give it an initializer, or leave the redeclaration out", mem.Name, base)
	case kind(mem) != kind(bm):
		return fmt.Sprintf("its member '%s' is %s where it overrides %s of '%s', which is not supported: declare it as '%s' does", mem.Name, kind(mem), kind(bm), base, base)
	case mem.Kind == tsc.MemberMethod && !mem.Rep.Fits(bm.Rep):
		return fmt.Sprintf("its method '%s' overrides the method of '%s' with a different signature (in Go), which is not supported: give it the same parameter and result types, those of arrays included", mem.Name, base)
	case mem.Kind != tsc.MemberMethod && !mem.Rep.Equal(bm.Rep):
		return fmt.Sprintf("its member '%s' redeclares the member of '%s' with a different type (in Go), which is not supported: give it the same type, that of an array included", mem.Name, base)
	}
	return ""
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

// NameTaken reports whether the Go name goName is taken among the method
// and field names of c's struct: by a member of c or of one of its bases,
// by a name generated code gives (self, JSObject, …), or by ReserveName.
func (c *Class) NameTaken(goName string) bool { return c.scope != nil && c.scope.Taken(goName) }

// ReserveName takes the Go name goName among the names of c's struct, for
// a method that the lowering adds to it (the getter or setter through which
// a behavioural interface reaches a field, WSL-T-0037), so that no
// subclass mapped later takes it.
func (c *Class) ReserveName(goName string) {
	if c.scope != nil {
		c.scope.Reserve(goName)
	}
}
