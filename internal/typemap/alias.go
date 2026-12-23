package typemap

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
)

// Arrays seen through a wider type (WSL-A-0003 rule 5, WSL-T-0044).
//
// TypeScript lets a ("a" | "b")[] be used as a string[], although a value
// pushed through the second type is then in the first, whose type rules it
// out. The two are one Go type, so nothing in Go stops it either, and code
// that relies on the narrower type (an exhaustive switch, a typeof test)
// would go wrong where JavaScript goes on. So a representation says, beside
// its Go type, everything about a type that a narrowing can rely on: the
// literal types of a primitive (Rep.literal), the members of a mixed union
// and of a union of errors, which value an absent one stands for, and whether
// an array is readonly. Three relations compare them:
//
//   - Like: the same Go type, whatever the elements of arrays may be;
//   - Equal: also the same elements in arrays, which each can be written
//     through the other;
//   - Fits: a value of the one can be used as the other as it is. This is
//     what a value that flows into a slot is asked, and is not symmetric.
//
// What an array, a map, a data shape or any other object that can be written
// to holds is compared as a whole, by its identity. The value itself is
// not: a "a" | "b" flows into a string freely, being copied.

// ReadonlyArrayOf returns the representation of a readonly T[] with elements
// elem: *rt.Array[elem], into which arrays of narrower elements may flow (see
// Fits). So an array seen through it may not be one of elem, and it differs
// from ArrayOf(elem), unless no other elements have elem's Go type.
func ReadonlyArrayOf(elem Rep) Rep {
	return Rep{kind: KindArray, elem: &elem, readonly: elem.hasNarrower()}
}

// IsReadonly reports whether r is an array whose elements may be of a
// narrower type than its own (see ReadonlyArrayOf).
func (r Rep) IsReadonly() bool { return r.readonly }

// hasNarrower reports whether a type narrower than r's can have its Go type,
// so that a value of that type fits r but not the reverse.
func (r Rep) hasNarrower() bool {
	switch r.kind {
	case KindArray:
		return r.readonly || r.absent != KindInvalid
	case KindStruct, KindClass, KindIface, KindUnion, KindTuple, KindMap, KindSet, KindDict:
		return r.absent != KindInvalid
	}
	return true
}

// withLiterals returns r, the representation of a value whose type is the
// union of ts, with the literal types among them.
func (r Rep) withLiterals(c *tsc.Checker, ts []tsc.Type) Rep {
	r.literal = literalMembers(c, ts)
	return r
}

// literalMembers returns the members of a union of primitives, ts, as tsc
// writes them, sorted, if some of them are literal or template literal types;
// else nil: the primitive types themselves. true | false is boolean.
func literalMembers(c *tsc.Checker, ts []tsc.Type) []string {
	var out []string
	literal := false
	for _, t := range ts {
		switch t.Kind() {
		case tsc.KindStringLiteral, tsc.KindNumberLiteral, tsc.KindBooleanLiteral, tsc.KindTemplateLiteral:
			literal = true
		}
		if s := c.TypeToString(t); !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	if slices.Contains(out, "true") && slices.Contains(out, "false") {
		out = append(slices.DeleteFunc(out, func(s string) bool { return s == "true" || s == "false" || s == "boolean" }), "boolean")
		literal = slices.ContainsFunc(out, func(s string) bool { return s != "number" && s != "string" && s != "boolean" })
	}
	if !literal {
		return nil
	}
	slices.Sort(out)
	return out
}

// fieldLiteral returns the literal type of a property or tuple element of
// representation r (see Field.Literal), or "".
func (r Rep) fieldLiteral() string {
	if r.kind == KindOpt || r.kind == KindNullish {
		return r.elem.fieldLiteral()
	}
	template := func(s string) bool { return strings.HasPrefix(s, "`") }
	if r.kind != KindFloat64 && r.kind != KindString && r.kind != KindBool || slices.ContainsFunc(r.literal, template) {
		return ""
	}
	return strings.Join(r.literal, " | ")
}

// primitiveOf returns the primitive type of a member that literalMembers
// lists.
func primitiveOf(member string) string {
	switch {
	case member == "number" || member == "string" || member == "boolean":
		return member
	case member == "true" || member == "false":
		return "boolean"
	case strings.HasPrefix(member, `"`) || strings.HasPrefix(member, "`"):
		return "string"
	}
	return "number"
}

// Primitives returns the members of a primitive or a mixed union as tsc
// writes them, literal types and the primitive types.
func (r Rep) Primitives() []string {
	if r.literal != nil {
		return r.literal
	}
	switch r.kind {
	case KindFloat64:
		return []string{"number"}
	case KindString:
		return []string{"string"}
	case KindBool:
		return []string{"boolean"}
	}
	var out []string
	for i, name := range mixedNames[:3] {
		if r.mixed&(1<<i) != 0 {
			out = append(out, name)
		}
	}
	return out
}

// identity returns a key of r, absent values included: what an object that
// holds values of r is compared by.
func (r Rep) identity() string {
	var b strings.Builder
	r.key(&b)
	return b.String()
}

// Same reports whether an object that holds a value of r, absent values and
// literal types included, holds one of o.
func (r Rep) Same(o Rep) bool { return r.identity() == o.identity() }

// Equal reports whether r and o are the same representation, so that a value
// of one can stand for one of the other in both directions: the same Go
// type, for an Opt the same absent value, and for a Func the same rest
// parameter (func(*rt.Array[float64]) is (xs: number[]) => … or
// (...xs: number[]) => …, which are called differently). The absent value of
// a reference is not compared: number[] and number[] | null are the same Go
// value, and assignable to each other's slots in both directions as far as
// Go is concerned; nor are the literal types of a primitive. Of an Array, a
// Map, a Set or a Dict, everything in it is compared, literal types, mixed
// members and absent values too, and whether an array is readonly: it can
// be written through each of its types (see the top of alias.go and MapOf).
func (r Rep) Equal(o Rep) bool { return r.compare(o, true) }

// Like reports whether r and o are Equal but for what their arrays hold:
// they have the same Go type, but an array of one may not be used as one of
// the other (see Fits).
func (r Rep) Like(o Rep) bool { return r.compare(o, false) }

func (r Rep) compare(o Rep, strict bool) bool {
	if r.kind != o.kind {
		return false
	}
	switch r.kind {
	case KindOpt:
		return r.absent == o.absent && r.elem.compare(*o.elem, strict)
	case KindNullish:
		return r.elem.compare(*o.elem, strict)
	case KindArray:
		if strict {
			return r.readonly == o.readonly && r.elem.Same(*o.elem)
		}
		return r.elem.Like(*o.elem)
	case KindMap, KindSet, KindDict:
		return r.present().Same(o.present())
	case KindStruct, KindTuple:
		return r.shape == o.shape
	case KindClass:
		return r.class == o.class
	case KindIface:
		return r.iface == o.iface
	case KindUnion:
		return r.union == o.union
	case KindFunc:
		if len(r.params) != len(o.params) || r.rest != o.rest || !r.result.compare(*o.result, strict) {
			return false
		}
		for i := range r.params {
			if !r.params[i].compare(o.params[i], strict) {
				return false
			}
		}
	}
	return true
}

// Fits reports whether a value of representation r can be used as one of
// representation to as it is, given that the checker allows it:
//
//   - an array as a readonly one whose elements its own fit, or as one with
//     the same elements that can be written through both; never a readonly
//     array as one that is not;
//   - a function as one whose parameters fit its own and whose result its
//     own fits. A rest parameter gets a new array from each caller, so only
//     the elements must fit;
//   - anything else as Equal says.
func (r Rep) Fits(to Rep) bool {
	if r.kind != to.kind {
		return false
	}
	switch r.kind {
	case KindOpt:
		return r.absent == to.absent && r.elem.Fits(*to.elem)
	case KindNullish:
		return r.elem.Fits(*to.elem)
	case KindArray:
		if to.readonly {
			return r.elem.within(*to.elem)
		}
		return r.Equal(to)
	case KindFunc:
		if len(r.params) != len(to.params) || r.rest != to.rest || !r.result.Fits(*to.result) {
			return false
		}
		for i, p := range r.params {
			q := to.params[i]
			if r.rest && i == len(r.params)-1 {
				p, q = *p.elem, *q.elem
			}
			if !q.Fits(p) {
				return false
			}
		}
		return true
	}
	return r.Equal(to)
}

// within is Fits for the elements of an array, which stay where they are:
// every value of r must also be a value of to.
func (r Rep) within(to Rep) bool {
	if !r.Fits(to) || r.absent != KindInvalid && r.absent != to.absent {
		return false
	}
	switch r.kind {
	case KindOpt, KindNullish:
		return r.elem.within(*to.elem)
	case KindFloat64, KindString, KindBool, KindMixed:
		if r.mixed&^to.mixed != 0 {
			return false
		}
		members := to.Primitives()
		for _, m := range r.Primitives() {
			// The checker has compared template literal types.
			template := func(s string) bool { return strings.HasPrefix(s, "`") }
			if !slices.Contains(members, m) && !slices.Contains(members, primitiveOf(m)) &&
				!(primitiveOf(m) == "string" && m != "string" && slices.ContainsFunc(members, template)) {
				return false
			}
		}
	}
	return true
}
