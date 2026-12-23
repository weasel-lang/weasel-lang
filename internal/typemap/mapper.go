package typemap

import (
	"fmt"
	"slices"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
)

// Unsupported is the error for a type that has no Go representation yet.
// Diagnostic turns it into a WSL2001 diagnostic at a use site.
type Unsupported struct {
	// Subject is what was being mapped, as tsc writes it: a type such as
	// "WeakMap<object, number>[]", or for SignatureOf a signature such as
	// "(x?: number) => void".
	Subject string
	// IsSignature reports whether Subject is a signature rather than a type.
	IsSignature bool
	// Part is the type within Subject that has no representation, such as
	// "WeakMap<object, number>", or "" if that is Subject itself.
	Part string
	// Reason says why, when there is more to say than "not supported yet",
	// such as "optional parameters are not supported yet". It may be "".
	Reason string
}

// Error returns the diagnostic message, such as
// "Type 'WeakMap<object, number>[]' is not supported yet because of
// 'WeakMap<object, number>'.".
func (u *Unsupported) Error() string {
	what := "Type"
	if u.IsSignature {
		what = "Function signature"
	}
	msg := fmt.Sprintf("%s '%s' is not supported yet", what, u.Subject)
	if u.Part != "" {
		msg += fmt.Sprintf(" because of '%s'", u.Part)
	}
	if u.Reason != "" {
		msg += ": " + u.Reason
	}
	return msg + "."
}

// Diagnostic returns the WSL2001 diagnostic for u at the use site at.
func (u *Unsupported) Diagnostic(at tsc.Position) diag.Diagnostic {
	return diag.UnsupportedType.At(at.File, at.Line, at.Col, "%s", u.Error())
}

// Mapper maps the types of one checker to their Go representations. Results
// are cached per type. A Mapper is not safe for concurrent use, like the
// Checker it wraps.
type Mapper struct {
	c     *tsc.Checker
	cache map[tsc.Type]result
	// pending holds the types being mapped, to detect recursive types, each
	// with the number of named types (see named) when its mapping started.
	pending map[tsc.Type]int
	// shapes maps the key of each structure (see shapeKey) to its Shape;
	// order lists them in the order they were mapped.
	shapes map[string]*Shape
	order  []*Shape
	// building holds the shape of each data shape type being mapped, for
	// the references to it from its own properties (a recursive shape).
	building map[tsc.Type]*Shape
	// classTypes maps the instance type of each class mapped so far to its
	// Class; classes lists them in the order they were mapped.
	classTypes map[tsc.Type]*Class
	classes    []*Class
	// ifaceSyms maps the symbol of each behavioural interface mapped so
	// far to its Iface, and ifaceTypes each of its types (an object
	// literal's fresh and regular types share a symbol); ifaces lists
	// them in the order they were mapped.
	ifaceSyms  map[tsc.Symbol]*Iface
	ifaceTypes map[tsc.Type]*Iface
	ifaces     []*Iface
	// unions maps the key of each union of object types (its members'
	// keys) to its Union; unionOrder lists them in the order they were
	// mapped.
	unions     map[string]*Union
	unionOrder []*Union
	// namer names the shapes, once NameShapes has been called.
	namer func(string) string
}

type result struct {
	rep Rep
	err *Unsupported
}

// New returns a Mapper for the types of c.
func New(c *tsc.Checker) *Mapper {
	return &Mapper{c: c, cache: map[tsc.Type]result{}, pending: map[tsc.Type]int{}, shapes: map[string]*Shape{}, building: map[tsc.Type]*Shape{}, classTypes: map[tsc.Type]*Class{},
		ifaceSyms: map[tsc.Symbol]*Iface{}, ifaceTypes: map[tsc.Type]*Iface{}, unions: map[string]*Union{}}
}

// Of returns the representation of a stored value of type t: a variable,
// parameter, array element or function result. The result is Float64, Bool,
// String, an Array, an Opt or a Func. For a type outside the slice, Of
// returns an *Unsupported error; it never panics.
func (m *Mapper) Of(t tsc.Type) (Rep, error) {
	return unwrap(m.of(t))
}

// Result returns the representation of a function's return type t: Void for
// void and for never (a function that never returns, as one that always
// throws, has no result either), else as Of.
func (m *Mapper) Result(t tsc.Type) (Rep, error) {
	if k := t.Kind(); k == tsc.KindVoid || k == tsc.KindNever {
		return Void, nil
	}
	return m.Of(t)
}

// ValueOf returns the representation of the type t of an expression, such as
// the narrowed type of a reference (Rule 0) or the type of an assigned value:
// Undefined for the type undefined, Null for null, NullOrUndefined for
// null | undefined, Unknown for unknown (a catch binding that is not
// narrowed), else as Of. Use it with Convert, not to declare anything: the
// first three have no Go type, and unknown is supported only as the type of
// a catch binding.
func (m *Mapper) ValueOf(t tsc.Type) (Rep, error) {
	switch t.Kind() {
	case tsc.KindUnknown:
		return Unknown, nil
	case tsc.KindUndefined:
		return Undefined, nil
	case tsc.KindNull:
		return Null, nil
	case tsc.KindUnion:
		absent := 0
		members := t.UnionMembers()
		for _, member := range members {
			if k := member.Kind(); k == tsc.KindUndefined || k == tsc.KindNull {
				absent++
			}
		}
		if absent == 2 && len(members) == 2 {
			return NullOrUndefined, nil
		}
	}
	return m.Of(t)
}

// At maps t as Of does and, if t is not supported, returns the WSL2001
// diagnostic at the use site at instead of the error.
func (m *Mapper) At(t tsc.Type, at tsc.Position) (Rep, *diag.Diagnostic) {
	rep, err := m.Of(t)
	if err != nil {
		d := err.(*Unsupported).Diagnostic(at)
		return Rep{}, &d
	}
	return rep, nil
}

// SignatureOf returns the Func representation of a call signature, such as
// the signature of a function declaration (Checker.SignatureFromDeclaration),
// whose return type the checker infers if the source does not state it.
// An optional parameter, or one with a default value, has the
// representation of its type with undefined added, as a caller sees it
// (b?: number and b = 2 are both rt.Opt[float64]); a rest parameter
// (...xs: T[]) is the trailing *rt.Array[T] of a Func that HasRest. Generic
// signatures and this parameters are not supported yet.
func (m *Mapper) SignatureOf(sig tsc.Signature) (Rep, error) {
	return unwrap(m.signature(sig))
}

func unwrap(r result) (Rep, error) {
	if r.err != nil {
		return Rep{}, r.err
	}
	return r.rep, nil
}

// of maps t, using and filling the cache.
func (m *Mapper) of(t tsc.Type) result {
	if r, ok := m.cache[t]; ok {
		return r
	}
	if c := m.classTypes[t]; c != nil {
		// A class, also one whose members are being mapped and refer to
		// it (class Node { next: Node | null }).
		return classResult(c)
	}
	if i := m.ifaceTypes[t]; i != nil {
		// A behavioural interface, also one whose members are being
		// mapped and refer to it (interface B { add(x: number): B }).
		return ifaceResult(i)
	}
	if t.IsThisType() {
		// The type of 'this' in a class's instance members: the class,
		// which may be being mapped (a method returning this).
		return m.of(m.c.BaseConstraintOfType(t))
	}
	if s := m.building[t]; s != nil {
		// A data shape that refers to itself, as interface L { next: L |
		// null } does, directly or through other types.
		return result{rep: m.recursive(s).rep()}
	}
	named, pending := m.pending[t]
	if pending && t.Kind() != tsc.KindUnion && m.named() == named {
		// A recursive type such as type A = A[] or type F = (f: F) => void.
		// It is not cached: the outer call reports it with its own subject.
		//
		// A union is mapped again instead: it can only refer to itself
		// through one of its members, an object type, which this guards
		// (tsc flattens unions), and a data shape that refers to itself
		// through the union, as interface L { next: L | null } does, is
		// supported (see building), whichever is mapped first: the union
		// (from an object literal of type { next: L | null }) or L.
		//
		// So is any type that refers to itself through a data shape, a
		// class or an interface whose mapping has started since its own,
		// as Record<string, T> does in interface T { kids: Record<string, T> }.
		return result{err: &Unsupported{Subject: m.c.TypeToString(t), Reason: "recursive types are not supported yet"}}
	}
	m.pending[t] = m.named()
	r := m.compute(t)
	if delete(m.pending, t); pending {
		m.pending[t] = named
	}
	m.cache[t] = r
	return r
}

// named returns the number of data shapes being mapped and of classes and
// interfaces mapped so far: the types that may refer to themselves.
func (m *Mapper) named() int { return len(m.building) + len(m.classTypes) + len(m.ifaceTypes) }

// unsupported returns the result for t, which has no representation.
func (m *Mapper) unsupported(t tsc.Type, reason string) result {
	return result{err: &Unsupported{Subject: m.c.TypeToString(t), Reason: reason}}
}

// because returns the result for t, which has no representation because its
// part does not (inner is the part's error).
func (m *Mapper) because(t tsc.Type, inner *Unsupported) result {
	part := inner.Subject
	if inner.Part != "" {
		part = inner.Part
	}
	subject := m.c.TypeToString(t)
	if part == subject {
		part = ""
	}
	return result{err: &Unsupported{Subject: subject, Part: part, Reason: inner.Reason}}
}

func (m *Mapper) compute(t tsc.Type) result {
	switch t.Kind() {
	case tsc.KindNumber, tsc.KindNumberLiteral:
		return result{rep: Float64.withLiterals(m.c, []tsc.Type{t})}
	case tsc.KindBoolean, tsc.KindBooleanLiteral:
		return result{rep: Bool.withLiterals(m.c, []tsc.Type{t})}
	case tsc.KindString, tsc.KindStringLiteral, tsc.KindTemplateLiteral:
		return result{rep: String.withLiterals(m.c, []tsc.Type{t})}
	case tsc.KindUnion:
		return m.union(t)
	case tsc.KindObject:
		return m.object(t)
	case tsc.KindVoid:
		return m.unsupported(t, "'void' is supported only as the return type of a function")
	case tsc.KindUndefined:
		return m.unsupported(t, "'undefined' is supported only in a union 'T | undefined'")
	case tsc.KindNull:
		return m.unsupported(t, "'null' is supported only in a union 'T | null'")
	case tsc.KindUnknown:
		return m.unsupported(t, "'unknown' is supported only as the type of a catch binding")
	}
	return m.unsupported(t, "")
}

// union maps T | undefined, T | null, T | null | undefined, unions of
// literals of one primitive, unions of errors, unions of tuple types that are
// one struct (see tupleUnion), unions of object types (see objectUnion) and mixed unions of primitives (Mixed, which holds null and
// undefined itself; see mixedMembers). tsc flattens unions, so boolean | undefined
// arrives as true | false | undefined and "a" | "b" | undefined as three
// members.
func (m *Mapper) union(t tsc.Type) result {
	var (
		hasUndefined, hasNull bool
		rest                  []tsc.Type
	)
	for _, member := range t.UnionMembers() {
		switch member.Kind() {
		case tsc.KindUndefined:
			hasUndefined = true
		case tsc.KindNull:
			hasNull = true
		default:
			rest = append(rest, member)
		}
	}

	var base result
	switch {
	case len(rest) == 0:
		return m.unsupported(t, "")
	case len(rest) == 1:
		base = m.of(rest[0])
	case m.allErrors(rest):
		// TypeError | RangeError, as the type of c ? new TypeError(…) :
		// new RangeError(…), or NotFound | TypeError with a subclass of
		// Error, which flows in as the rt.Error inside it.
		base = result{rep: m.errorUnion(rest)}
	default:
		if r, ok := m.tupleUnion(rest); ok {
			base = r
			break
		}
		if r, ok := m.objectUnion(t, rest); ok {
			if r.err != nil {
				return r
			}
			base = r
			break
		}
		prim, ok := primitiveOfAll(rest)
		if members, mixed := mixedMembers(rest); !ok && mixed {
			// A mixed union of primitives holds its absent values itself.
			if hasUndefined {
				members |= MixedUndefined
			}
			if hasNull {
				members |= MixedNull
			}
			return result{rep: MixedOf(members).withLiterals(m.c, rest)}
		}
		if !ok {
			return m.unsupported(t, unionReason(m.c, rest))
		}
		base = result{rep: prim.withLiterals(m.c, rest)}
	}
	if base.err != nil {
		return m.because(t, base.err)
	}
	switch {
	case hasNull && hasUndefined:
		return result{rep: NullishOf(base.rep)}
	case hasNull && base.rep.IsReference():
		return result{rep: base.rep.OrAbsent(Null)}
	case hasNull:
		return result{rep: NullOptOf(base.rep)}
	case hasUndefined && base.rep.IsReference():
		return result{rep: base.rep.OrAbsent(Undefined)}
	case hasUndefined:
		return result{rep: OptOf(base.rep)}
	}
	return base
}

// primitiveOfAll returns the primitive representation shared by every type
// in ts, if they all have the same primitive: numbers and numeric literals,
// strings, string literals and template literals, or booleans and boolean
// literals.
func primitiveOfAll(ts []tsc.Type) (Rep, bool) {
	var rep Rep
	for _, t := range ts {
		var r Rep
		switch t.Kind() {
		case tsc.KindNumber, tsc.KindNumberLiteral:
			r = Float64
		case tsc.KindString, tsc.KindStringLiteral, tsc.KindTemplateLiteral:
			r = String
		case tsc.KindBoolean, tsc.KindBooleanLiteral:
			r = Bool
		default:
			return Rep{}, false
		}
		if !rep.IsZero() && !rep.Equal(r) {
			return Rep{}, false
		}
		rep = r
	}
	return rep, true
}

// unionReason says why a union whose members other than null and undefined
// are ts has no representation.
func unionReason(c *tsc.Checker, ts []tsc.Type) string {
	prims := 0
	for _, t := range ts {
		if _, ok := primitiveOfAll([]tsc.Type{t}); ok {
			prims++
		}
	}
	for _, t := range ts {
		if c.IsTupleType(t) {
			return "a union of tuple types with different elements, or of a tuple type with other types, is not supported yet; only 'T | undefined', 'T | null' and 'T | null | undefined' of a tuple type are"
		}
	}
	if prims > 0 && prims < len(ts) {
		return "a union of primitive types with object types, arrays or functions is not supported yet; only unions of numbers, strings and booleans (and their literal types) may mix types"
	}
	return "unions other than 'T | undefined', 'T | null' and 'T | null | undefined', unions of numbers, strings and booleans (and their literal types), unions of error types, and unions of data shapes and classes, are not supported yet"
}

// mixedMembers returns the members of a mixed union of primitives whose
// members other than null and undefined are ts: numbers, strings and
// booleans and their literal types, of at least two of these three. It
// reports false for any other types.
func mixedMembers(ts []tsc.Type) (MixedMembers, bool) {
	var s MixedMembers
	for _, t := range ts {
		switch t.Kind() {
		case tsc.KindNumber, tsc.KindNumberLiteral:
			s |= MixedNumber
		case tsc.KindString, tsc.KindStringLiteral, tsc.KindTemplateLiteral:
			s |= MixedString
		case tsc.KindBoolean, tsc.KindBooleanLiteral:
			s |= MixedBoolean
		default:
			return 0, false
		}
	}
	return s, s != MixedNumber && s != MixedString && s != MixedBoolean
}

// object maps arrays, tuples (see tuple), maps and sets (see collection), function types, the error types of ErrorName, the
// program's classes, behavioural interfaces (see iface), dictionaries (see dict) and data shapes
// (see shape); every other object type (WeakMap, Date, …) is not supported
// yet.
func (m *Mapper) object(t tsc.Type) result {
	if IsErrorType(t) {
		return result{rep: m.errorUnion([]tsc.Type{t})}
	}
	if sym := t.Symbol(); sym.IsClass() && !sym.IsInDeclarationFile() {
		if len(m.c.ConstructSignatures(t)) > 0 {
			return m.unsupported(t, "a class can be used as a value only in 'new', 'instanceof' and to reach its static members")
		}
		return m.class(t)
	}
	if m.c.IsArrayType(t) {
		elem := m.of(m.c.ElementTypeOfArrayType(t))
		if elem.err != nil {
			return m.because(t, elem.err)
		}
		if t.Symbol().Name() == "ReadonlyArray" {
			return result{rep: ReadonlyArrayOf(elem.rep)}
		}
		return result{rep: ArrayOf(elem.rep)}
	}
	if m.c.IsTupleType(t) {
		return m.tuple(t)
	}
	if name, ok := CollectionName(t.Symbol()); ok {
		return m.collection(t, name)
	}
	if t.Symbol().IsObjectShape() && m.c.HasIndexSignatures(t) {
		return m.dict(t)
	}
	if IsBehavioural(m.c, t) {
		return m.iface(t)
	}
	calls := m.c.CallSignatures(t)
	if len(calls) == 0 && len(m.c.ConstructSignatures(t)) == 0 && !m.c.HasIndexSignatures(t) && t.Symbol().IsObjectShape() {
		return m.shape(t)
	}
	if len(calls) == 0 || len(m.c.ConstructSignatures(t)) > 0 || len(m.c.Properties(t)) > 0 || m.c.HasIndexSignatures(t) {
		return m.unsupported(t, "")
	}
	if len(calls) > 1 {
		return m.unsupported(t, "overloaded function types are not supported yet")
	}
	r := m.signature(calls[0])
	if r.err != nil {
		// Report the function type rather than its signature.
		u := *r.err
		u.IsSignature = false
		u.Subject = m.c.TypeToString(t)
		if u.Part == u.Subject {
			u.Part = ""
		}
		return result{err: &u}
	}
	return r
}

// signature maps a call signature to a Func.
func (m *Mapper) signature(sig tsc.Signature) result {
	reject := func(reason string) result {
		return result{err: &Unsupported{Subject: m.c.SignatureToString(sig), IsSignature: true, Reason: reason}}
	}
	if sig.IsZero() {
		return reject("")
	}
	params := sig.Parameters()
	switch {
	case sig.HasTypeParameters():
		return reject("generic functions are not supported yet")
	case sig.HasThisParameter():
		return reject("'this' parameters are not supported yet")
	}
	rest := sig.HasRestParameter()
	reps := make([]Rep, len(params))
	for i, p := range params {
		var r result
		if rest && i == len(params)-1 {
			// The array type, which TypeOfParameter does not give.
			r = m.of(m.c.TypeOfSymbol(p))
			if r.err == nil && r.rep.Kind() != KindArray {
				return reject("a rest parameter must have an array type")
			}
		} else if pt := m.c.TypeOfParameter(sig, i); pt.Kind() == tsc.KindNever {
			// x: never, as in function assertNever(x: never): never: no
			// value is ever passed.
			r = result{rep: Never}
		} else {
			// The type with undefined added for an optional or default
			// parameter.
			r = m.of(pt)
			if r.err == nil && i >= sig.MinArgumentCount() {
				r.rep = r.rep.WithUndefined()
			}
		}
		if r.err != nil {
			return m.signatureBecause(sig, r.err)
		}
		reps[i] = r.rep
	}
	ret := m.c.ReturnTypeOfSignature(sig)
	var res result
	if k := ret.Kind(); k == tsc.KindVoid || k == tsc.KindNever {
		res = result{rep: Void}
		if k == tsc.KindNever {
			res.rep.literal = []string{"never"} // the code after a call never runs
		}
	} else {
		res = m.of(ret)
	}
	if res.err != nil {
		return m.signatureBecause(sig, res.err)
	}
	if rest {
		return result{rep: RestFuncOf(reps, res.rep)}
	}
	return result{rep: FuncOf(reps, res.rep)}
}

// signatureBecause is because for a signature.
func (m *Mapper) signatureBecause(sig tsc.Signature, inner *Unsupported) result {
	part := inner.Subject
	if inner.Part != "" {
		part = inner.Part
	}
	return result{err: &Unsupported{Subject: m.c.SignatureToString(sig), IsSignature: true, Part: part, Reason: inner.Reason}}
}

// ErrorName returns the name of the standard library's Error, TypeError or
// RangeError if s is one of them (the symbol that names both the interface
// type and the constructor), recognised by its declarations in the
// standard library (Symbol.IsStandardLibrary), not by its name alone: an
// Error that the program declares or augments is not one.
func ErrorName(s tsc.Symbol) (string, bool) {
	switch name := s.Name(); name {
	case "Error", "TypeError", "RangeError":
		if s.IsStandardLibrary() {
			return name, true
		}
	}
	return "", false
}

// IsErrorType reports whether t is the type Error, TypeError or RangeError
// of the standard library (see ErrorName). Their values are *rt.Error.
// tsc's lib declares TypeError and RangeError as interfaces that extend
// Error with nothing, so the three are assignable to each other, as they
// are in Go, being the same representation.
func IsErrorType(t tsc.Type) bool {
	if t.Kind() != tsc.KindObject {
		return false
	}
	_, ok := ErrorName(t.Symbol())
	return ok
}

// allErrors reports whether every type in ts is an error type (see
// IsErrorType) or a subclass of Error that the program declares (see
// Class.ErrorBase). Such a union is *rt.Error, as Error is: a union of
// subclasses of Error alone (NotFound | Conflict) too, so that its values
// can be thrown, and narrowed with instanceof, as errors are.
func (m *Mapper) allErrors(ts []tsc.Type) bool {
	for _, t := range ts {
		if IsErrorType(t) {
			continue
		}
		if sym := t.Symbol(); t.Kind() != tsc.KindObject || !sym.IsClass() || sym.IsInDeclarationFile() {
			return false
		}
		if r := m.of(t); r.err != nil || r.rep.Kind() != KindClass || !r.rep.Class().IsError() {
			return false
		}
	}
	return true
}

// errorUnion returns the representation of a union of the error types ts
// (see allErrors), with the names of its members unless Error, which every
// error is, is one of them. A class is named by its id too.
func (m *Mapper) errorUnion(ts []tsc.Type) Rep {
	var out []string
	for _, t := range ts {
		name := t.Symbol().Name()
		if IsErrorType(t) {
			if name == "Error" {
				return Error
			}
		} else {
			name = fmt.Sprintf("%s#%d", name, m.of(t).rep.class.id)
		}
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	r := Error
	r.literal = out
	return r
}
