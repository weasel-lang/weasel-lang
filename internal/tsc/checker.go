package tsc

import (
	"strconv"
	"strings"

	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/bundled"
	"github.com/microsoft/TypeScript/tsc/internal/checker"
	"github.com/microsoft/TypeScript/tsc/internal/jsnum"
)

// Checker answers type queries about a Program's syntax tree. It wraps tsc's
// checker so that no package outside this one depends on it.
//
// Queries take syntax tree nodes (*ast.Node from tsc/internal/ast) of the
// Program's own source files. A query that has no answer returns the zero
// Type, Symbol or Signature; test with IsZero.
type Checker struct {
	c *checker.Checker
}

// Type is a TypeScript type as the checker computed it. Types are interned by
// the checker, so two Types from the same Checker are == exactly when they are
// the same type. The zero Type means "no type".
type Type struct {
	t *checker.Type
}

// Symbol is a named declaration (variable, function, parameter, property, …).
// Symbols are == when they are the same symbol. The zero Symbol means "no
// symbol".
type Symbol struct {
	s *ast.Symbol
}

// Signature is a call signature of a function, method or arrow function.
// The zero Signature means "no signature".
type Signature struct {
	s *checker.Signature
}

// TypeAtLocation returns the type of node, narrowed by control flow at that
// point (Rule 0 of WSL-A-0003 relies on this).
//
// Inside an optional chain (a?.b.c), the checker gives the links before the
// last one (a?.b) a type with an "optional marker", an undefined that only
// says the chain may have stopped before them. TypeAtLocation leaves it out:
// such a link is evaluated only once the chain has gone on, so its value is
// never that undefined. The last link keeps the undefined that the chain's
// result has.
func (c *Checker) TypeAtLocation(node *ast.Node) Type {
	return Type{c.c.GetNonOptionalType(c.c.GetTypeAtLocation(node))}
}

// NonNullableType returns t without null and undefined, as TypeScript's
// NonNullable<T>: the type of the receiver of an optional chain (a in a?.b)
// where the chain goes on.
func (c *Checker) NonNullableType(t Type) Type {
	if t.IsZero() {
		return Type{}
	}
	return Type{c.c.GetNonNullableType(t.t)}
}

// SymbolAtLocation returns the symbol that node (usually an identifier)
// refers to or declares.
func (c *Checker) SymbolAtLocation(node *ast.Node) Symbol {
	return Symbol{c.c.GetSymbolAtLocation(node)}
}

// TypeOfSymbol returns the declared (not narrowed) type of a symbol.
func (c *Checker) TypeOfSymbol(s Symbol) Type {
	if s.IsZero() {
		return Type{}
	}
	return Type{c.c.GetTypeOfSymbol(s.s)}
}

// SignatureFromDeclaration returns the signature that a function-like
// declaration (function declaration, method, arrow function, function
// expression, …) declares.
func (c *Checker) SignatureFromDeclaration(decl *ast.Node) Signature {
	return Signature{c.c.GetSignatureFromDeclaration(decl)}
}

// ReturnTypeOfSignature returns a signature's return type, inferred if the
// source does not state one.
func (c *Checker) ReturnTypeOfSignature(sig Signature) Type {
	if sig.IsZero() {
		return Type{}
	}
	return Type{c.c.GetReturnTypeOfSignature(sig.s)}
}

// ResolvedSignature returns the signature that a call-like expression (call,
// new, tagged template, decorator, JSX element) resolves to, after overload
// resolution and generic inference.
func (c *Checker) ResolvedSignature(call *ast.Node) Signature {
	return Signature{c.c.GetResolvedSignature(call)}
}

// ContextualType returns the type that the context of an expression expects
// it to have, such as the declared type of the variable it initializes or the
// parameter type of the argument position it is in.
func (c *Checker) ContextualType(expr *ast.Node) Type {
	return Type{c.c.GetContextualType(expr, checker.ContextFlagsNone)}
}

// IsArrayType reports whether t is an array type: T[], Array<T> or
// readonly T[]. Tuples are not array types.
func (c *Checker) IsArrayType(t Type) bool {
	return !t.IsZero() && c.c.IsArrayType(t.t)
}

// ElementTypeOfArrayType returns T for an array type T[], or the zero Type if t
// is not an array type.
func (c *Checker) ElementTypeOfArrayType(t Type) Type {
	if t.IsZero() {
		return Type{}
	}
	return Type{c.c.GetElementTypeOfArrayType(t.t)}
}

// TypeArguments returns the type arguments of a generic type reference, such
// as [number] for Array<number>, or nil for a type that is not a type
// reference.
func (c *Checker) TypeArguments(t Type) []Type {
	if t.IsZero() || t.t.Flags()&checker.TypeFlagsObject == 0 || t.t.ObjectFlags()&checker.ObjectFlagsReference == 0 {
		return nil
	}
	return wrapTypes(c.c.GetTypeArguments(t.t))
}

// BaseTypeOfLiteralType returns the primitive type of a literal type, such as
// number for 1 or string for "a"; other types are returned unchanged.
func (c *Checker) BaseTypeOfLiteralType(t Type) Type {
	if t.IsZero() {
		return Type{}
	}
	return Type{c.c.GetBaseTypeOfLiteralType(t.t)}
}

// TypeToString renders t as tsc does in its messages, such as "number[]" or
// "string | undefined".
func (c *Checker) TypeToString(t Type) string {
	if t.IsZero() {
		return "<no type>"
	}
	return c.c.TypeToString(t.t)
}

// IsZero reports whether t is the zero Type ("no type").
func (t Type) IsZero() bool { return t.t == nil }

// Kind classifies t. See TypeKind.
func (t Type) Kind() TypeKind {
	if t.IsZero() {
		return KindInvalid
	}
	return kindOf(t.t.Flags())
}

// UnionMembers returns the member types of a union type, or nil if t is not a
// union. tsc normalizes unions: boolean is the union true | false, and the
// members of a union are flattened, so boolean | undefined has the three
// members true, false and undefined.
func (t Type) UnionMembers() []Type {
	if t.IsZero() || t.t.Flags()&checker.TypeFlagsUnion == 0 {
		return nil
	}
	return wrapTypes(t.t.Types())
}

// Symbol returns the symbol of a type that has one, such as the class or
// interface of an object type, or the zero Symbol.
func (t Type) Symbol() Symbol {
	if t.IsZero() {
		return Symbol{}
	}
	return Symbol{t.t.Symbol()}
}

// IsZero reports whether s is the zero Symbol ("no symbol").
func (s Symbol) IsZero() bool { return s.s == nil }

// Name returns the symbol's name as written in the source. Some symbols have
// internal names, such as "__function" for an anonymous function.
func (s Symbol) Name() string {
	if s.IsZero() {
		return ""
	}
	return s.s.Name()
}

// Declarations returns the nodes that declare the symbol: more than one for
// overloads, merged declarations and the like.
func (s Symbol) Declarations() []*ast.Node {
	if s.IsZero() {
		return nil
	}
	return s.s.Declarations()
}

// ValueDeclaration returns the declaration that gives the symbol its value,
// or nil if it has none (a type-only symbol).
func (s Symbol) ValueDeclaration() *ast.Node {
	if s.IsZero() {
		return nil
	}
	return s.s.ValueDeclaration()
}

// IsStandardLibrary reports whether s is declared by TypeScript's standard
// library, the lib.*.d.ts files bundled with the compiler, and nowhere else:
// every one of its declarations is in one of those files. A symbol that the
// program declares itself, or augments (as with declare global), is not;
// neither is one from another declaration file, such as @types/node.
func (s Symbol) IsStandardLibrary() bool {
	decls := s.Declarations()
	if len(decls) == 0 {
		return false
	}
	for _, d := range decls {
		f := ast.GetSourceFileOfNode(d)
		if f == nil || !isStandardLibraryFile(f.FileName().AsString()) {
			return false
		}
	}
	return true
}

// isStandardLibraryFile reports whether the file name is that of a lib file
// bundled with the compiler, from which Load builds every program.
func isStandardLibraryFile(name string) bool {
	return strings.HasPrefix(name, bundled.LibPath().AsString()+"/")
}

// IsZero reports whether sig is the zero Signature ("no signature").
func (sig Signature) IsZero() bool { return sig.s == nil }

// Declaration returns the declaration the signature comes from, or nil for a
// synthesized signature.
func (sig Signature) Declaration() *ast.Node {
	if sig.IsZero() {
		return nil
	}
	return sig.s.Declaration()
}

// Parameters returns the symbols of the signature's parameters, in order.
func (sig Signature) Parameters() []Symbol {
	if sig.IsZero() {
		return nil
	}
	params := sig.s.Parameters()
	out := make([]Symbol, len(params))
	for i, p := range params {
		out[i] = Symbol{p}
	}
	return out
}

// TypeOfParameter returns the type of the i-th parameter of sig as a caller
// sees it: for an optional parameter or one with a default value, the
// parameter's type with undefined added (b in (a: number, b = 2) => … has the
// type number | undefined here, but number inside the function). For a rest
// parameter it returns the type of one element, not the array type; use
// TypeOfSymbol of the parameter for that.
func (c *Checker) TypeOfParameter(sig Signature, i int) Type {
	if sig.IsZero() {
		return Type{}
	}
	return Type{c.c.GetTypeAtPosition(sig.s, i)}
}

// HasRestParameter reports whether the last parameter is a rest parameter.
func (sig Signature) HasRestParameter() bool {
	return !sig.IsZero() && sig.s.HasRestParameter()
}

func wrapTypes(ts []*checker.Type) []Type {
	if ts == nil {
		return nil
	}
	out := make([]Type, len(ts))
	for i, t := range ts {
		out[i] = Type{t}
	}
	return out
}

// CallSignatures returns the call signatures of t: one for a function type,
// several for an overloaded function, none for a type that cannot be called.
func (c *Checker) CallSignatures(t Type) []Signature {
	if t.IsZero() {
		return nil
	}
	return wrapSignatures(c.c.GetSignaturesOfType(t.t, checker.SignatureKindCall))
}

// ConstructSignatures returns the construct (new) signatures of t.
func (c *Checker) ConstructSignatures(t Type) []Signature {
	if t.IsZero() {
		return nil
	}
	return wrapSignatures(c.c.GetSignaturesOfType(t.t, checker.SignatureKindConstruct))
}

// Properties returns the symbols of t's properties, including inherited ones.
// A function type has none.
func (c *Checker) Properties(t Type) []Symbol {
	if t.IsZero() {
		return nil
	}
	props := c.c.GetPropertiesOfType(t.t)
	out := make([]Symbol, len(props))
	for i, p := range props {
		out[i] = Symbol{p}
	}
	return out
}

// HasIndexSignatures reports whether t has an index signature, such as
// [key: string]: V.
func (c *Checker) HasIndexSignatures(t Type) bool {
	return !t.IsZero() && len(c.c.GetIndexInfosOfType(t.t)) > 0
}

// IndexSignature is an index signature of an object type: [key: K]: V.
type IndexSignature struct {
	Key, Value Type
}

// IndexSignatures returns the index signatures of t, of a mapped type such as
// Record<string, V> too.
func (c *Checker) IndexSignatures(t Type) []IndexSignature {
	if t.IsZero() {
		return nil
	}
	infos := c.c.GetIndexInfosOfType(t.t)
	out := make([]IndexSignature, len(infos))
	for i, info := range infos {
		out[i] = IndexSignature{Key: Type{info.KeyType()}, Value: Type{info.ValueType()}}
	}
	return out
}

// SignatureToString renders sig in arrow style as tsc writes a function type,
// such as "(xs: number[]) => number".
func (c *Checker) SignatureToString(sig Signature) string {
	if sig.IsZero() {
		return "<no signature>"
	}
	return c.c.SignatureToStringEx(sig.s, nil, checker.TypeFormatFlagsWriteArrowStyleSignature, nil)
}

// HasTypeParameters reports whether sig is generic, such as
// <T>(value: T) => T.
func (sig Signature) HasTypeParameters() bool {
	return !sig.IsZero() && len(sig.s.TypeParameters()) > 0
}

// HasThisParameter reports whether sig declares a this parameter, such as
// (this: Window) => void.
func (sig Signature) HasThisParameter() bool {
	return !sig.IsZero() && sig.s.ThisParameter() != nil
}

// MinArgumentCount returns the number of arguments a call must pass: fewer
// than len(Parameters()) when there are optional or default parameters (or a
// rest parameter).
func (sig Signature) MinArgumentCount() int {
	if sig.IsZero() {
		return 0
	}
	return sig.s.MinArgumentCount()
}

func wrapSignatures(sigs []*checker.Signature) []Signature {
	if sigs == nil {
		return nil
	}
	out := make([]Signature, len(sigs))
	for i, s := range sigs {
		out[i] = Signature{s}
	}
	return out
}

// DeclaredTypeOfSymbol returns the type that a type symbol declares: the
// interface type of an interface, or the aliased type of a type alias.
func (c *Checker) DeclaredTypeOfSymbol(s Symbol) Type {
	if s.IsZero() {
		return Type{}
	}
	return Type{c.c.GetDeclaredTypeOfSymbol(s.s)}
}

// NonMissingTypeOfSymbol returns the declared type of a property, without
// the "missing" undefined that exactOptionalPropertyTypes adds to the type of
// an optional property: number for p?: number, but number | undefined for
// p?: number | undefined. For any other symbol it is TypeOfSymbol.
func (c *Checker) NonMissingTypeOfSymbol(s Symbol) Type {
	if s.IsZero() {
		return Type{}
	}
	return Type{c.c.GetNonMissingTypeOfSymbol(s.s)}
}

// ShorthandAssignmentValueSymbol returns the symbol of the variable that a
// shorthand property assignment ({ x }) reads, or the zero Symbol if n is
// not a shorthand property assignment. (SymbolAtLocation of its name gives
// the property.)
func (c *Checker) ShorthandAssignmentValueSymbol(n *ast.Node) Symbol {
	if n == nil || n.Kind != ast.KindShorthandPropertyAssignment {
		return Symbol{}
	}
	return Symbol{c.c.GetShorthandAssignmentValueSymbol(n)}
}

// TupleIndex returns the index of the element access n (t[i]) if it is a
// number literal that is a whole number, such as t[0].
func TupleIndex(n *ast.Node) (int, bool) {
	if n.Kind != ast.KindElementAccessExpression {
		return 0, false
	}
	i := ast.SkipParentheses(n.AsElementAccessExpression().ArgumentExpression)
	if i == nil || i.Kind != ast.KindNumericLiteral {
		return 0, false
	}
	v, err := strconv.Atoi(i.Text())
	return v, err == nil && v >= 0
}

// TupleElementType returns the declared type of the element of a tuple that
// the element access n (t[0]) refers to, or the zero Type if n's receiver,
// apart from null and undefined, is not a tuple type or its index is not a
// literal (see TupleIndex).
func (c *Checker) TupleElementType(n *ast.Node) Type {
	i, ok := TupleIndex(n)
	if !ok {
		return Type{}
	}
	elems := c.TupleElements(c.NonNullableType(c.TypeAtLocation(n.Expression())))
	if i >= len(elems) {
		return Type{}
	}
	return elems[i].Type
}

// IsTupleType reports whether t is a tuple type such as [number, string].
func (c *Checker) IsTupleType(t Type) bool {
	return !t.IsZero() && checker.IsTupleType(t.t)
}

// TupleElement is an element of a tuple type.
type TupleElement struct {
	// Type is the element's type; for a rest element (...T[]) it is T.
	Type Type
	// Optional reports an optional element ([A, B?]).
	Optional bool
	// Variable reports an element that stands for any number of elements:
	// a rest element ([A, ...B[]]) or a variadic one ([A, ...T]).
	Variable bool
}

// TupleElements returns the elements of the tuple type t, in order, or nil
// for any other type.
func (c *Checker) TupleElements(t Type) []TupleElement {
	if !c.IsTupleType(t) {
		return nil
	}
	flags := t.t.TargetTupleType().ElementFlags()
	args := c.TypeArguments(t)
	out := make([]TupleElement, len(flags))
	for i, f := range flags {
		out[i] = TupleElement{
			Type:     args[i],
			Optional: f&checker.ElementFlagsOptional != 0,
			Variable: f&checker.ElementFlagsVariable != 0,
		}
	}
	return out
}

// IsProperty reports whether s is a property (of an interface, a type
// literal or an object literal), not a method or an accessor.
func (s Symbol) IsProperty() bool {
	return !s.IsZero() && s.s.Flags()&ast.SymbolFlagsProperty != 0 && s.s.Flags()&(ast.SymbolFlagsMethod|ast.SymbolFlagsAccessor) == 0
}

// IsMethod reports whether s is a method (m(): T in an interface, type
// literal, object literal or class).
func (s Symbol) IsMethod() bool {
	return !s.IsZero() && s.s.Flags()&ast.SymbolFlagsMethod != 0
}

// IsOptional reports whether s is an optional property (p?: T).
func (s Symbol) IsOptional() bool {
	return !s.IsZero() && s.s.Flags()&ast.SymbolFlagsOptional != 0
}

// IsObjectShape reports whether s is the symbol of an interface, a type
// literal ({ x: number }, also a mapped type) or an object literal: the
// symbols of the object types that can be data shapes (WSL-A-0003).
//
// The type of an object rest element ({ a, ...rest } = o), the properties of
// o that the pattern does not take, has the rest variable as its symbol, and
// counts too.
func (s Symbol) IsObjectShape() bool {
	if s.IsZero() {
		return false
	}
	if d := s.s.ValueDeclaration(); s.s.Flags()&ast.SymbolFlagsVariable != 0 && d != nil && d.Kind == ast.KindBindingElement &&
		d.AsBindingElement().DotDotDotToken != nil && d.Parent.Kind == ast.KindObjectBindingPattern {
		return true
	}
	return s.s.Flags()&(ast.SymbolFlagsInterface|ast.SymbolFlagsTypeLiteral|ast.SymbolFlagsObjectLiteral) != 0 &&
		s.s.Flags()&ast.SymbolFlagsClass == 0
}

// IsLibraryRecord reports whether s is the symbol of the mapped type that
// the standard library's Record<K, V> stands for.
func (s Symbol) IsLibraryRecord() bool {
	for _, d := range s.Declarations() {
		if p := d.Parent; d.Kind == ast.KindMappedType && p != nil && p.Kind == ast.KindTypeAliasDeclaration && p.Name().Text() == "Record" {
			return s.IsStandardLibrary()
		}
	}
	return false
}

// IsInDeclarationFile reports whether any declaration of s is in a
// declaration file (.d.ts), such as the standard library or @types/node.
func (s Symbol) IsInDeclarationFile() bool {
	for _, d := range s.Declarations() {
		if f := ast.GetSourceFileOfNode(d); f != nil && f.IsDeclarationFile {
			return true
		}
	}
	return false
}

// IsReadonlySymbol reports whether s is a readonly property (readonly p: T,
// a property of a Readonly<T>, a getter without a setter, …), which
// TypeScript does not let the program assign.
func (c *Checker) IsReadonlySymbol(s Symbol) bool {
	return !s.IsZero() && c.c.IsReadonlySymbol(s.s)
}

// IsTypeAssignableTo reports whether a value of type source may be
// assigned where type target is expected, as tsc checks an assignment.
func (c *Checker) IsTypeAssignableTo(source, target Type) bool {
	return !source.IsZero() && !target.IsZero() && c.c.IsTypeAssignableTo(source.t, target.t)
}

// UndefinedType returns the type undefined.
func (c *Checker) UndefinedType() Type { return Type{c.c.GetUndefinedType()} }

// IsTruthy reports whether every value of the type t is truthy, and IsFalsy
// whether every one is falsy, for a type that is not a union: an object, a
// literal, null or undefined. Both are false for number, string and any type
// that says nothing about it.
func (t Type) IsTruthy() bool {
	switch t.Kind() {
	case KindObject, KindNonPrimitive:
		return true
	case KindNumberLiteral, KindStringLiteral, KindBooleanLiteral:
		return !t.IsFalsy()
	}
	return false
}

// IsFalsy is described at IsTruthy.
func (t Type) IsFalsy() bool {
	switch t.Kind() {
	case KindUndefined, KindNull, KindVoid:
		return true
	case KindNumberLiteral, KindStringLiteral, KindBooleanLiteral:
		switch v := t.t.AsLiteralType().Value().(type) {
		case string:
			return v == ""
		case bool:
			return !v
		case jsnum.Number:
			return v == 0 || v != v
		}
	}
	return false
}
