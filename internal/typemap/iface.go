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

// Iface is the Go interface of a behavioural interface (WSL-A-0003 rule 1,
// WSL-T-0037): an interface, a type alias of an object type or an object
// type literal that declares at least one method signature (m(): T), and
// the type of an object literal with a method (o = { m() { … } }). Its
// values are Go interface values (KindIface) holding the object: an object
// of a class (always its most-derived object, so that calls dispatch and
// === compares identities), or the struct that the lowering synthesizes
// for an object literal.
//
// The Go interface has a method per method signature, with the
// signature's Func, and a getter (get_x() T) per data property, and a
// setter (set_x(v T)) unless the property is readonly. A function-typed
// property (f: () => T) is a data property: its getter returns the
// function. An optional property's getter returns its type with undefined
// added (Rep.WithUndefined), as a data shape's field holds it. The Go
// names avoid the names generated code gives other methods (JSObject, …),
// as a class's members do, so that a class's method or accessor of the
// same name has the same Go name where nothing else in the class takes it.
//
// An Iface is nominal, one per declaring symbol: two interfaces with the
// same members are two Go interfaces, which Go lets a value of one be
// assigned to the other (Iface.Implements). It belongs to the Mapper that
// made it; Reps of it compare equal by pointer.
type Iface struct {
	id    int
	sym   tsc.Symbol
	t     tsc.Type
	hint  string
	named bool
	name  string
	used  bool
	// members are the interface's members, in the checker's order
	// (Checker.Properties: its own, then those it inherits).
	members []IfaceMember
	// err is the reason the interface has no representation, once its
	// members have been mapped (see Class.err).
	err *Unsupported
	// Decl is the declaration that names the interface (an interface or
	// type alias declaration), or nil; opaque here.
	Decl any
}

// IfaceMember is a member of a behavioural interface: a method signature
// or a data property.
type IfaceMember struct {
	// Name is the TypeScript name.
	Name string
	// Method reports a method signature (m(): T); otherwise the member is a
	// data property, a function-typed one (f: () => T) included.
	Method bool
	// Rep is a method's Func, or a data property's value: with undefined
	// added for an optional property (p?: T).
	Rep Rep
	// Optional reports an optional data property.
	Optional bool
	// Readonly reports a readonly data property, which has no setter.
	Readonly bool
	// GoName is the Go name of a method, or of a data property's getter.
	GoName string
	// SetGoName is the Go name of a data property's setter, or "" for a
	// readonly one.
	SetGoName string
}

// GetterRep returns the Func of a data property's getter, func() T.
func (m IfaceMember) GetterRep() Rep { return FuncOf(nil, m.Rep) }

// SetterRep returns the Func of a data property's setter, func(v T).
func (m IfaceMember) SetterRep() Rep { return FuncOf([]Rep{m.Rep}, Void) }

// IfaceRep returns the representation of the values of the interface i.
func IfaceRep(i *Iface) Rep { return Rep{kind: KindIface, iface: i} }

// Iface returns the interface of an Iface representation, or nil for other
// kinds.
func (r Rep) Iface() *Iface { return r.iface }

// Name returns the interface's name in TypeScript, or "" for an anonymous
// object type.
func (i *Iface) Name() string {
	if i.named {
		return i.hint
	}
	return ""
}

// Type returns the TypeScript type the interface was mapped from.
func (i *Iface) Type() tsc.Type { return i.t }

// GoName returns the Go type name of the interface (see Mapper.NameShapes).
func (i *Iface) GoName() string {
	if i.name != "" {
		return i.name
	}
	return i.hint
}

// Named reports whether i is named after a declaration.
func (i *Iface) Named() bool { return i.named }

// TypeName returns a new identifier for the Go type name and records that
// generated code uses it.
func (i *Iface) TypeName() ast.Expr {
	i.used = true
	return ast.NewIdent(i.GoName())
}

// Used reports whether generated code refers to the Go type.
func (i *Iface) Used() bool { return i.used }

// Members returns the members (a copy).
func (i *Iface) Members() []IfaceMember { return slices.Clone(i.members) }

// Member returns the member named name.
func (i *Iface) Member(name string) (IfaceMember, bool) {
	for _, m := range i.members {
		if m.Name == name {
			return m, true
		}
	}
	return IfaceMember{}, false
}

// Implements reports whether the Go method set of i includes that of j,
// so that a value of i is one of j in Go as it is (an implicit conversion):
// every member of j is a member of i of the same kind, with the same Go
// names and type, and with a setter where j's has one. What i's member gives
// must fit j's (Rep.Fits), and for a property that can be assigned be the
// same.
func (i *Iface) Implements(j *Iface) bool {
	for _, jm := range j.members {
		im, ok := i.Member(jm.Name)
		if !ok || im.Method != jm.Method || im.GoName != jm.GoName || !im.Rep.Fits(jm.Rep) ||
			jm.SetGoName != "" && (im.SetGoName != jm.SetGoName || !im.Rep.Equal(jm.Rep)) {
			return false
		}
	}
	return true
}

// GoDecl returns the Go declaration of the interface type:
// type I interface { m(float64) float64; get_x() float64; set_x(float64) }.
func (i *Iface) GoDecl() *ast.GenDecl {
	it := &ast.InterfaceType{Methods: &ast.FieldList{}}
	add := func(name string, f Rep) {
		it.Methods.List = append(it.Methods.List, &ast.Field{Names: []*ast.Ident{ast.NewIdent(name)}, Type: f.GoType()})
	}
	for _, m := range i.members {
		if m.Method {
			add(m.GoName, m.Rep)
			continue
		}
		add(m.GoName, m.GetterRep())
		if m.SetGoName != "" {
			add(m.SetGoName, m.SetterRep())
		}
	}
	return &ast.GenDecl{Tok: token.TYPE, Specs: []ast.Spec{&ast.TypeSpec{Name: ast.NewIdent(i.GoName()), Type: it}}}
}

// IsBehavioural reports whether t is a behavioural interface (see Iface):
// an object type whose symbol is an interface, a type literal or an object
// literal of the program, which declares a method.
func IsBehavioural(c *tsc.Checker, t tsc.Type) bool {
	sym := t.Symbol()
	if t.Kind() != tsc.KindObject || !sym.IsObjectShape() || sym.IsInDeclarationFile() || c.IsArrayType(t) || c.IsTupleType(t) {
		return false
	}
	for _, p := range c.Properties(t) {
		if p.IsMethod() {
			return true
		}
	}
	return false
}

// iface maps a behavioural interface (see Iface). The Iface is registered
// before its members are mapped, so that a member may refer to the
// interface itself (a method returning it).
func (m *Mapper) iface(t tsc.Type) result {
	sym := t.Symbol()
	if i := m.ifaceSyms[sym]; i != nil {
		m.ifaceTypes[t] = i
		return ifaceResult(i)
	}
	switch {
	case len(m.c.TypeArguments(t)) > 0:
		return m.unsupported(t, "generic interfaces are not supported yet")
	case len(m.c.CallSignatures(t)) > 0 || len(m.c.ConstructSignatures(t)) > 0:
		return m.unsupported(t, "object types with call or construct signatures are not supported yet")
	}
	props := m.c.Properties(t)
	i := &Iface{id: len(m.ifaces), sym: sym, t: t}
	m.ifaceSyms[sym], m.ifaceTypes[t] = i, i
	m.ifaces = append(m.ifaces, i)
	fail := func(reason string) result {
		i.err = &Unsupported{Subject: m.c.TypeToString(t), Reason: reason}
		return result{err: i.err}
	}
	for _, p := range props {
		name := p.Name()
		switch {
		case strings.HasPrefix(name, "__@") || strings.HasPrefix(name, "#"):
			return fail(fmt.Sprintf("the member '%s' is not supported yet", name))
		case p.IsMethod():
			if p.IsOptional() {
				return fail(fmt.Sprintf("optional methods ('%s?(): …') are not supported yet: declare the method as required, or a property holding a function, '%s?: (…) => …'", name, name))
			}
			sigs := m.c.CallSignatures(m.c.TypeOfSymbol(p))
			if len(sigs) != 1 {
				return fail(fmt.Sprintf("the method '%s' has overloads, which are not supported yet", name))
			}
			r := m.signature(sigs[0])
			if r.err != nil {
				u := m.because(t, r.err).err
				u.Reason = fmt.Sprintf("the type of its member '%s' is not supported yet", name)
				if r.err.Reason != "" {
					u.Reason += ": " + r.err.Reason
				}
				i.err = u
				return result{err: u}
			}
			i.members = append(i.members, IfaceMember{Name: name, Method: true, Rep: r.rep})
		case p.IsProperty():
			pt := m.c.TypeOfSymbol(p)
			optional := p.IsOptional()
			if optional {
				pt = m.c.NonMissingTypeOfSymbol(p)
				if hasUndefinedMember(pt) {
					return fail(fmt.Sprintf("the optional property '%s?: %s' is not supported yet: an optional property may not have undefined in its type, as it could then be both missing and present holding undefined; write '%s?: %s'", name, m.c.TypeToString(pt), name, m.c.TypeToString(withoutUndefined(m.c, pt))))
				}
			}
			r := m.of(pt)
			if r.err != nil {
				u := m.because(t, r.err).err
				u.Reason = fmt.Sprintf("the type of its member '%s' is not supported yet", name)
				if r.err.Reason != "" {
					u.Reason += ": " + r.err.Reason
				}
				i.err = u
				return result{err: u}
			}
			rep := r.rep
			if optional {
				rep = rep.WithUndefined()
			}
			i.members = append(i.members, IfaceMember{Name: name, Rep: rep, Optional: optional, Readonly: m.c.IsReadonlySymbol(p)})
		default:
			return fail(fmt.Sprintf("the member '%s' is not supported yet: a behavioural interface has methods and properties", name))
		}
	}
	// Go names: the methods first, then the getters and setters, in a
	// scope that avoids the names generated code gives other methods, as
	// a class's does (see Mapper.layout).
	scope := names.NewScope(nil)
	for _, n := range []string{ObjectMethod, PropMethod, OrderMethod, OrderField, SelfField, SelfMethod, ErrorField} {
		scope.Reserve(n)
	}
	for k := range i.members {
		if mem := &i.members[k]; mem.Method {
			mem.GoName = scope.Declare(mem.Name, false)
		}
	}
	for k := range i.members {
		if mem := &i.members[k]; !mem.Method {
			mem.GoName = scope.Fresh("get_" + mem.Name)
			if !mem.Readonly {
				mem.SetGoName = scope.Fresh("set_" + mem.Name)
			}
		}
	}
	var hint strings.Builder
	hint.WriteString("Iface")
	for k, mem := range i.members {
		if k == 4 {
			hint.WriteString("_etc")
			break
		}
		hint.WriteString("_" + mem.Name)
	}
	i.hint = hint.String()
	if m.namer != nil {
		i.name = m.namer(i.hint)
	}
	return ifaceResult(i)
}

func ifaceResult(i *Iface) result {
	if i.err != nil {
		return result{err: i.err}
	}
	return result{rep: IfaceRep(i)}
}

// Ifaces returns the behavioural interfaces mapped so far, in the order
// they were mapped.
func (m *Mapper) Ifaces() []*Iface { return slices.Clone(m.ifaces) }
