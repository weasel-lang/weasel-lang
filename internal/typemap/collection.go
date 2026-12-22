package typemap

import (
	"fmt"
	"strings"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
)

// Maps and sets (WSL-A-0003, WSL-T-0046): Map<K, V> and ReadonlyMap<K, V>
// are *rt.Map[K', V'], and Set<T> and ReadonlySet<T> *rt.Set[T'].

// CollectionName returns "Map" for the standard library's Map or
// ReadonlyMap and "Set" for its Set or ReadonlySet if s is one of them,
// recognised by its declarations in the standard library, as ErrorName does.
func CollectionName(s tsc.Symbol) (string, bool) {
	switch name := strings.TrimPrefix(s.Name(), "Readonly"); name {
	case "Map", "Set":
		if s.IsStandardLibrary() {
			return name, true
		}
	}
	return "", false
}

// IsCollectionType reports whether t is a Map, Set, ReadonlyMap or
// ReadonlySet of the standard library.
func IsCollectionType(t tsc.Type) bool {
	if t.Kind() != tsc.KindObject {
		return false
	}
	_, ok := CollectionName(t.Symbol())
	return ok
}

// collection maps a map or a set (name, see CollectionName).
func (m *Mapper) collection(t tsc.Type, name string) result {
	args := m.c.TypeArguments(t)
	if want := map[string]int{"Map": 2, "Set": 1}[name]; len(args) != want {
		return m.unsupported(t, "") // the generic type itself
	}
	reps := make([]Rep, len(args))
	literals := make([]string, len(args))
	for i, a := range args {
		r := m.of(a)
		if r.err != nil {
			return m.because(t, r.err)
		}
		reps[i], literals[i] = r.rep, strings.Join(literalValues(m.c, a), " | ")
	}
	what := "the keys of a Map"
	if name == "Set" {
		what = "the values of a Set"
	}
	if why := keyReason(reps[0]); why != "" {
		return m.unsupported(t, fmt.Sprintf("%s may not be '%s': %s", what, m.c.TypeToString(args[0]), why))
	}
	if name == "Set" {
		return result{rep: SetOf(reps[0], literals[0])}
	}
	return result{rep: MapOf(reps[0], reps[1], literals[0], literals[1])}
}

// keyReason returns why r cannot represent the keys of a map or the values
// of a set, which the runtime compares with Go's == (WSL-I-0006 decision
// A), or "".
func keyReason(r Rep) string {
	switch {
	case r.kind == KindFunc:
		return "weasel-ts cannot compare functions, whose Go values have no identity"
	case r.kind == KindOpt || r.kind == KindNullish || r.absent != KindInvalid ||
		r.kind == KindMixed && r.mixed&(MixedUndefined|MixedNull) != 0:
		return "keys that may be undefined or null are not supported yet"
	}
	return ""
}

// EntryOf returns the representation of an entry [K, V] of a map of
// representation r: the struct of that tuple type.
func (m *Mapper) EntryOf(r Rep) Rep {
	return m.tupleShape([]Field{tupleField(0, r.Key(), r.literals[0]), tupleField(1, r.Elem(), r.literals[1])}).rep()
}
