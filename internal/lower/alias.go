package lower

import (
	"fmt"
	"strings"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Arrays seen through a wider type (WSL-A-0003 rule 5, WSL-T-0044):
//
//	const w: string[] = a;    where a is a ("a" | "b")[]
//
// is one array under two types, and w.push("z") puts an element in it that
// a's type rules out, on which a later narrowing relies. Every value that
// flows into a slot goes through convert, which rejects it unless it fits
// (typemap.Rep.Fits): the elements have the same type, or the array is
// readonly where it goes, or the array is new (value.fresh), so that nothing
// sees it through its old type.

// maxFresh is the value.fresh of an array literal's elements if it has none.
const maxFresh = 100

// refit returns v with the representation to, or the array in it, if v is a
// new array (value.fresh) that can be one: nothing sees it through its own
// type. Arrays inside it that are not new must fit those of to.
func refit(v value, to typemap.Rep) value {
	want := present(to).Present()
	if v.fresh > 0 && v.rep.Kind() == typemap.KindArray && want.Kind() == typemap.KindArray && freshFits(v.rep, want, v.fresh) {
		v.rep = want.OrAbsent(v.rep.Absent())
	}
	return v
}

func freshFits(from, to typemap.Rep, fresh int) bool {
	if from, to = present(from), present(to); fresh == 0 || from.Kind() != typemap.KindArray || to.Kind() != typemap.KindArray {
		return from.Fits(to)
	}
	return from.Elem().Like(to.Elem()) && freshFits(from.Elem(), to.Elem(), fresh-1)
}

// aliasRule5 reports the value node, of representation from, flowing into a
// slot of representation to of the same Go type, which from does not fit: an
// array, or a function that takes or returns one.
func (l *lowerer) aliasRule5(node *tsast.Node, from, to typemap.Rep) {
	src, dst := l.typeTexts(node)
	absent := from.Kind() == typemap.KindNullish || !from.Absent().IsZero()
	from, to = present(from).Present(), present(to).Present()
	if from.Kind() == typemap.KindFunc {
		l.unsupported(node, "A value of type '%s' where type '%s' is expected is not supported: an array that the function takes or returns would be one array with two types, and an element put in it through the wider type may be one that the narrower type rules out (WSL-A-0003 rule 5). Make the array types readonly, those of the function's parameters or that of the expected result, or give both functions the same array types.", src, dst)
		return
	}
	src, dst, t, whole := l.aliasTexts(node, from, to)
	if from.IsReadonly() && !to.IsReadonly() && from.Elem().Fits(to.Elem()) {
		l.unsupported(node, "A value of type '%s' where type '%s' is expected is not supported: it has been given a readonly array type first, through which the array may be one of a narrower type (WSL-A-0003 rule 5). Use the array itself, or pass a copy, as in '[...xs]'.", src, dst)
		return
	}
	msg := fmt.Sprintf("A value of type '%s' where type '%s' is expected is not supported: they would be one array with two types, and an element put in it through the wider type may be one that the narrower type rules out (WSL-A-0003 rule 5).", src, dst)
	name := "xs"
	if e := skipParens(node); whole && !absent && (tsast.IsIdentifier(e) || e.Kind == tsast.KindPropertyAccessExpression) {
		name = scanner.GetTextOfNode(e)
	}
	if ro := l.readonlyText(t, from, to); ro != "" {
		msg += fmt.Sprintf(" If the array is only read there, expect a readonly one, '%s'.", ro)
	} else {
		msg += " If the array is only read there, expect a readonly one."
	}
	l.unsupported(node, "%s Otherwise give both the same type, or pass a copy, as in '%s'.", msg, l.copyText(name, t, from, to, 0))
}

// aliasTexts returns the types of from and to for a message about node:
// those that the checker gives node and its context, if these are the types
// that do not fit, else as TypeScript would write the representations (a
// value inside node, such as an element of an array that is spread). t is the
// expected array type, or zero in the second case, and whole reports whether
// node is the array itself.
func (l *lowerer) aliasTexts(node *tsast.Node, from, to typemap.Rep) (src, dst string, t tsc.Type, whole bool) {
	src, dst = l.typeTexts(node)
	is := func(t tsc.Type, r typemap.Rep) bool {
		if t.IsZero() {
			return false
		}
		own, err := l.m.ValueOf(l.c.NonNullableType(t))
		return err == nil && present(own).Present().Equal(r)
	}
	if whole = is(l.typeAt(node), from); !whole {
		src = typeText(from)
	}
	if ctx := l.c.ContextualType(node); is(ctx, to) {
		return src, dst, l.c.NonNullableType(ctx), whole
	}
	return src, typeText(to), tsc.Type{}, whole
}

// typeText returns r as a TypeScript type, or "…" for one with a name.
func typeText(r typemap.Rep) string {
	var s string
	switch r.Kind() {
	case typemap.KindArray:
		s = inArray(typeText(r.Elem())) + "[]"
		if r.IsReadonly() {
			s = "readonly " + s
		}
	case typemap.KindFloat64, typemap.KindString, typemap.KindBool, typemap.KindMixed:
		return strings.Join(r.Primitives(), " | ")
	case typemap.KindOpt:
		s = typeText(r.Elem())
	case typemap.KindNullish:
		return typeText(r.Elem()) + " | null | undefined"
	default:
		s = "…"
	}
	if a := r.Absent(); !a.IsZero() {
		s += " | " + a.Kind().String()
	}
	return s
}

// readonlyText returns the array type t, of representation to, as one that an
// array of representation from fits: readonly, and so the arrays in it where
// they need to be. It returns "" if t is zero.
func (l *lowerer) readonlyText(t tsc.Type, from, to typemap.Rep) string {
	if t.IsZero() {
		return ""
	}
	et := l.c.ElementTypeOfArrayType(t)
	elem := l.c.TypeToString(et)
	if f, e, at, ok := l.innerArrays(et, from, to); ok {
		elem = l.readonlyText(at, f, e)
		for _, m := range et.UnionMembers() {
			if k := m.Kind(); k == tsc.KindUndefined || k == tsc.KindNull {
				elem += " | " + l.c.TypeToString(m)
			}
		}
	}
	return "readonly " + inArray(elem) + "[]"
}

// innerArrays returns the representations of the elements of from and to, if
// they are arrays that do not fit, and the array type in et, that of to's
// elements.
func (l *lowerer) innerArrays(et tsc.Type, from, to typemap.Rep) (f, e typemap.Rep, at tsc.Type, ok bool) {
	f, e = present(from.Elem()), present(to.Elem())
	if !et.IsZero() {
		at = l.c.NonNullableType(et)
	}
	return f, e, at, f.Kind() == typemap.KindArray && e.Kind() == typemap.KindArray && !f.Fits(e)
}

// inArray returns the text of a type as it is written before [].
func inArray(t string) string {
	if strings.Contains(t, " ") && !strings.HasPrefix(t, "{") || strings.Contains(t, "} |") {
		return "(" + t + ")"
	}
	return t
}

// copyText returns an expression that copies the array name so that it fits
// to, whose type is t (the zero Type if it is not known): '[...xs]', or where
// the arrays in it must be copied too, 'xs.map((ys): string[] => [...ys])'.
// The result type is needed: tsc gives a copy without one the type of the
// original.
func (l *lowerer) copyText(name string, t tsc.Type, from, to typemap.Rep, depth int) string {
	var et tsc.Type
	if !t.IsZero() {
		et = l.c.ElementTypeOfArrayType(t)
	}
	f, e, at, ok := l.innerArrays(et, from, to)
	if !ok {
		return "[..." + name + "]"
	}
	result := typeText(to.Elem())
	if !et.IsZero() {
		result = l.c.TypeToString(et)
	}
	inner := string(rune('y'+depth%2)) + "s"
	copied := l.copyText(inner, at, f, e, depth+1)
	if from.Elem().Kind() == typemap.KindNullish || !from.Elem().Absent().IsZero() {
		copied = inner + " && " + copied
	}
	return fmt.Sprintf("%s.map((%s): %s => %s)", name, inner, result, copied)
}

// aliasDifference returns the first property whose type in the data shapes
// or tuples a and b, which otherwise have the same properties, holds arrays
// that differ in their elements or in being readonly, or functions that
// differ in a literal type or in such an array.
func aliasDifference(a, b *typemap.Shape) (string, bool) {
	if a == nil || b == nil || a == b || len(a.Fields()) != len(b.Fields()) {
		return "", false
	}
	name := ""
	for _, fa := range a.Fields() {
		fb, ok := b.Field(fa.Name)
		if !ok || fa.Optional != fb.Optional || !fa.Rep.Like(fb.Rep) {
			return "", false
		}
		if name == "" && !fa.Rep.Same(fb.Rep) {
			name = fa.Name
		}
	}
	return name, name != ""
}
