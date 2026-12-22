package typemap

import (
	"fmt"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
)

// Dictionaries (WSL-A-0003, WSL-T-0048): Record<string, V> and every other
// object type whose only member is an index signature [key: string]: V are
// *rt.Dict[V'].

// IsDictType reports whether t is a dictionary: an object type of an
// interface, a type literal or a mapped type whose only member is an index
// signature with string keys. Its values may still have no representation.
func IsDictType(c *tsc.Checker, t tsc.Type) bool {
	if t.Kind() != tsc.KindObject || !t.Symbol().IsObjectShape() || c.IsArrayType(t) || c.IsTupleType(t) {
		return false
	}
	_, why := dictValue(c, t)
	return why == ""
}

// dictValue returns the type of the values of t, an object type with index
// signatures, or why it is not a dictionary.
func dictValue(c *tsc.Checker, t tsc.Type) (value tsc.Type, why string) {
	sigs := c.IndexSignatures(t)
	switch {
	case len(sigs) == 0:
		return value, "it has no index signature"
	case len(c.CallSignatures(t)) > 0 || len(c.ConstructSignatures(t)) > 0:
		return value, "object types with call or construct signatures are not supported yet"
	}
	hasString := slices.ContainsFunc(sigs, func(s tsc.IndexSignature) bool { return s.Key.Kind() == tsc.KindString })
	for _, s := range sigs {
		switch s.Key.Kind() {
		case tsc.KindString:
		case tsc.KindNumber:
			if hasString {
				return value, "keys of both types string and number are not supported: use the key type string alone, whose dictionaries can be indexed by numbers too"
			}
			return value, fmt.Sprintf("the keys of an object are strings when the program runs, also where its type says number: use a 'Map<number, %s>'", c.TypeToString(s.Value))
		default:
			return value, fmt.Sprintf("an index signature may only have the key type string, not '%s': use a 'Record<string, %s>'", c.TypeToString(s.Key), c.TypeToString(s.Value))
		}
	}
	if props := c.Properties(t); len(props) > 0 {
		return value, fmt.Sprintf("an index signature together with other members ('%s') is not supported: keep the dictionary in a property of its own", props[0].Name())
	}
	return sigs[0].Value, ""
}

// dict maps an object type with index signatures.
func (m *Mapper) dict(t tsc.Type) result {
	v, why := dictValue(m.c, t)
	if why != "" {
		return m.unsupported(t, why)
	}
	r := m.of(v)
	if r.err != nil {
		return m.because(t, r.err)
	}
	return result{rep: DictOf(r.rep, strings.Join(literalValues(m.c, v), " | "))}
}
