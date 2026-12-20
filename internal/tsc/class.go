package tsc

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
)

// Classes (WSL-T-0034): the queries that the type mapping needs about a
// class declaration, without walking the syntax tree itself.

// MemberKind is the kind of a member of a class.
type MemberKind int

// The kinds of class member.
const (
	// MemberField is a field: a property declaration, or a parameter
	// property of the constructor (constructor(public x: number)).
	MemberField MemberKind = iota
	// MemberMethod is a method.
	MemberMethod
	// MemberGetter is a get accessor.
	MemberGetter
	// MemberSetter is a set accessor.
	MemberSetter
)

// ClassMember is a member of a class declaration, as ClassMembers lists it.
type ClassMember struct {
	Kind MemberKind
	// Name is the member's name as written: "x", or "#x" for a private
	// name.
	Name string
	// Symbol is the member's symbol.
	Symbol Symbol
	// Node is the declaration: a PropertyDeclaration, a Parameter (for a
	// parameter property), a MethodDeclaration, a GetAccessorDeclaration or
	// a SetAccessorDeclaration.
	Node *ast.Node
	// Static reports a static member.
	Static bool
	// Private reports a private name (#x), not TypeScript's private
	// modifier.
	Private bool
	// ParameterProperty reports a parameter property.
	ParameterProperty bool
	// Initializer reports a field with an initializer (x = e). A parameter
	// property has none: it is assigned from its parameter.
	Initializer bool
	// Abstract reports an abstract member, which has no body or
	// initializer.
	Abstract bool
}

// IsClass reports whether s is the symbol of a class.
func (s Symbol) IsClass() bool {
	return !s.IsZero() && s.s.Flags()&ast.SymbolFlagsClass != 0
}

// ClassDeclaration returns the class declaration of s, a class symbol, or
// nil if s is not the symbol of exactly one class declaration (a class
// merged with an interface or a namespace has more declarations).
func (s Symbol) ClassDeclaration() *ast.Node {
	if !s.IsClass() {
		return nil
	}
	decls := s.s.Declarations()
	if len(decls) != 1 || decls[0].Kind != ast.KindClassDeclaration {
		return nil
	}
	return decls[0]
}

// BaseClass returns the symbol of the class that the class declaration of s
// extends (class D extends B), and the expression that names it, or the
// zero Symbol and nil if it extends nothing. The symbol is that of the
// expression written in the extends clause; it may be a class of the
// library (Error) or not a class at all, which the caller checks.
func (c *Checker) BaseClass(s Symbol) (Symbol, *ast.Node) {
	decl := s.ClassDeclaration()
	if decl == nil {
		return Symbol{}, nil
	}
	elems := ast.GetExtendsHeritageClauseElements(decl)
	if len(elems) == 0 {
		return Symbol{}, nil
	}
	e := ast.GetHeritageClauseElementName(elems[0])
	return Symbol{c.c.GetSymbolAtLocation(e)}, e
}

// IsAbstractClass reports whether s is a class declared abstract.
func (s Symbol) IsAbstractClass() bool {
	decl := s.ClassDeclaration()
	return decl != nil && ast.HasAbstractModifier(decl)
}

// ClassMembers returns the members of the class declaration of s (see
// ClassDeclaration) in the order in which JavaScript defines them, as tsc
// emits a class for target ES2022 and later with useDefineForClassFields:
// the parameter properties of the constructor first, in parameter order
// (tsc declares them as fields before the others), then the members in
// source order. The constructor itself, index signatures, static blocks
// and semicolons are not members here. It returns nil if s is not a class
// declared once.
func (c *Checker) ClassMembers(s Symbol) []ClassMember {
	decl := s.ClassDeclaration()
	if decl == nil {
		return nil
	}
	var out []ClassMember
	for _, m := range decl.Members() {
		if m.Kind != ast.KindConstructor {
			continue
		}
		for _, p := range m.Parameters() {
			if ast.IsParameterPropertyDeclaration(p, m) && ast.IsIdentifier(p.Name()) {
				out = append(out, ClassMember{
					Kind:              MemberField,
					Name:              p.Name().Text(),
					Symbol:            Symbol{c.c.GetSymbolOfDeclaration(p)},
					Node:              p,
					ParameterProperty: true,
				})
			}
		}
	}
	for _, m := range decl.Members() {
		var kind MemberKind
		switch m.Kind {
		case ast.KindPropertyDeclaration:
			kind = MemberField
		case ast.KindMethodDeclaration:
			kind = MemberMethod
		case ast.KindGetAccessor:
			kind = MemberGetter
		case ast.KindSetAccessor:
			kind = MemberSetter
		default:
			continue
		}
		name := m.Name()
		if name == nil || !ast.IsIdentifier(name) && !ast.IsPrivateIdentifier(name) {
			continue
		}
		out = append(out, ClassMember{
			Kind:        kind,
			Name:        name.Text(),
			Symbol:      Symbol{c.c.GetSymbolOfDeclaration(m)},
			Node:        m,
			Static:      ast.HasStaticModifier(m),
			Private:     ast.IsPrivateIdentifier(name),
			Initializer: kind == MemberField && m.Initializer() != nil,
			Abstract:    ast.HasAbstractModifier(m),
		})
	}
	return out
}

// IsThisType reports whether t is the polymorphic this type of a class (the
// type of 'this' in its instance members), a type parameter whose
// constraint is the class's instance type (see BaseConstraintOfType).
func (t Type) IsThisType() bool {
	return !t.IsZero() && t.t.Flags()&checker.TypeFlagsTypeParameter != 0 && t.t.AsTypeParameter().IsThisType()
}

// BaseConstraintOfType returns the constraint of a type parameter, such as
// the class instance type of a class's this type (see IsThisType), or the
// zero Type if it has none.
func (c *Checker) BaseConstraintOfType(t Type) Type {
	if t.IsZero() {
		return Type{}
	}
	b := c.c.GetBaseConstraintOfType(t.t)
	if b == nil {
		return Type{}
	}
	return Type{b}
}

// UseDefineForClassFields reports whether the program's class fields have
// JavaScript's own semantics ([[Define]], useDefineForClassFields, the
// default for target ES2022 and later): a field is defined on the object,
// holding undefined if it has no initializer, before the constructor's
// body runs. weasel-ts lowers class fields so.
func (p *Program) UseDefineForClassFields() bool {
	return p.program.Options().GetUseDefineForClassFields()
}

// IsAccessor reports whether s is a getter or setter (or both).
func (s Symbol) IsAccessor() bool {
	return !s.IsZero() && s.s.Flags()&ast.SymbolFlagsAccessor != 0
}

// DeclarationSymbol returns the symbol that the declaration decl (a
// variable, parameter or function) declares, as SymbolAtLocation of its
// name does, except for a parameter property (constructor(public x:
// number)), which declares two: the property of the class, which its name
// gives, and the parameter, a variable of the constructor, which the
// references to x in the constructor refer to. DeclarationSymbol returns
// the parameter.
func (c *Checker) DeclarationSymbol(decl *ast.Node) Symbol {
	name := decl.Name()
	if decl.Kind == ast.KindParameter && ast.IsParameterPropertyDeclaration(decl, decl.Parent) && ast.IsIdentifier(name) {
		if locals := decl.Parent.Locals(); locals != nil {
			if s := locals.Get(name.Text()); s != nil {
				return Symbol{s}
			}
		}
	}
	return Symbol{c.c.GetSymbolAtLocation(name)}
}

// StaticFunctionName returns the name and length that JavaScript gives the
// function value that the object literal property prop holds, where they
// are known from the source alone: a method (m() {…}) and an arrow
// function written as the property's value (m: () => …) are named after
// the property, and a function declaration of the program (m: f, or the
// shorthand { f }) has its own name. The length is the number of
// parameters before the first one with a default value or a rest
// parameter (an optional parameter, x?: T, counts: JavaScript does not
// know it is optional). It reports false for any other value, whose
// function's name depends on how the value was made.
func (c *Checker) StaticFunctionName(prop *ast.Node) (name string, length int, ok bool) {
	if prop == nil || prop.Name() == nil || !ast.IsIdentifier(prop.Name()) {
		return "", 0, false
	}
	key := prop.Name().Text()
	var fn *ast.Node
	switch prop.Kind {
	case ast.KindMethodDeclaration:
		fn = prop
	case ast.KindPropertyAssignment:
		init := ast.SkipParentheses(prop.Initializer())
		switch {
		case init.Kind == ast.KindArrowFunction:
			fn = init
		case ast.IsIdentifier(init):
			fn = c.SymbolAtLocation(init).functionDeclaration()
			if fn != nil {
				key = fn.Name().Text()
			}
		}
	case ast.KindShorthandPropertyAssignment:
		fn = c.ShorthandAssignmentValueSymbol(prop).functionDeclaration()
	}
	if fn == nil {
		return "", 0, false
	}
	for _, p := range fn.Parameters() {
		if p.Initializer() != nil || p.AsParameterDeclaration().DotDotDotToken != nil {
			break
		}
		length++
	}
	return key, length, true
}

// functionDeclaration returns the function declaration (with a body, in a
// source file of the program) that s declares, if s is a function with
// exactly one.
func (s Symbol) functionDeclaration() *ast.Node {
	if s.IsZero() || s.s.Flags()&ast.SymbolFlagsFunction == 0 {
		return nil
	}
	decls := s.Declarations()
	if len(decls) != 1 || decls[0].Kind != ast.KindFunctionDeclaration || decls[0].Body() == nil || decls[0].Name() == nil {
		return nil
	}
	if f := ast.GetSourceFileOfNode(decls[0]); f == nil || f.IsDeclarationFile {
		return nil
	}
	return decls[0]
}
