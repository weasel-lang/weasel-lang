package lower

import (
	"go/ast"
	"go/token"
	"strings"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Mixed unions of primitives and typeof (WSL-T-0039).
//
// A mixed union (string | number, number | boolean | null, "a" | 1, …) is a
// Go any holding a float64, a string or a bool, nil for undefined and
// rt.Null for null (typemap.KindMixed). A value converts into it as itself
// (any(x), with an integer constant typed as float64 first, which an
// untyped constant in an any would not be), and out of it by Rule 0 where
// the checker has narrowed it (rt.Unbox[string](x) after
// typeof x === "string"). Because the encoding is the same for every mixed
// union and says by itself what the value is:
//
//	x === y           x == y (Go's == on any is ===: different types are
//	                  unequal, NaN is unequal to itself, -0 equals 0); the
//	                  other operand is converted to any first
//	x === undefined   x == nil, and x === null x == rt.Null
//	x == null         rt.IsNullish(x)
//	if (x)            rt.TruthyAny(x)
//	`${x}`, "s" + x   rt.AnyToString(x)
//	console.log(x)    the any itself
//	typeof x          rt.TypeOf(x)
//
// typeof of a value of any other representation is known from the
// representation where the value cannot be absent, and decided by its
// presence where it can (see typeofExpr).

// typeofExpr lowers typeof e, as JavaScript gives it.
func (l *lowerer) typeofExpr(n *tsast.Node) value {
	v := boxed(l.exprOrMissing(n.Expression()))
	str := func(s string) value { return value{x: quote(s), rep: typemap.String, pure: true} }
	call := func(x ast.Expr) value { return value{x: x, rep: typemap.String} }
	if v.x == nil {
		// The literal undefined or null.
		if v.rep.Kind() == typemap.KindNull {
			return str("object")
		}
		return str("undefined")
	}
	rep := v.rep
	switch rep.Kind() {
	case typemap.KindMixed, typemap.KindUnknown:
		return call(rtCall("TypeOf", v.x))
	case typemap.KindOpt:
		return call(rtCall("TypeOfPresent", methodCall(v.x, "IsSome"), quote(typeofName(rep.Elem())), quote(absentTypeof(rep))))
	case typemap.KindNullish:
		return call(rtCall("TypeOfNullish", v.x, quote(typeofName(rep.Elem()))))
	}
	name := typeofName(rep)
	if name == "" {
		l.internal(n, "typeof a value of representation %s", rep.Describe())
		return bad(typemap.String)
	}
	if rep.IsReference() && !rep.Absent().IsZero() {
		// A reference whose nil is undefined or null, decided by its
		// presence (evaluated once, also where both give "object").
		return call(rtCall("TypeOfPresent", binary(v.x, token.NEQ, ident("nil")), quote(name), quote(absentTypeof(rep))))
	}
	if isLiteral(n.Expression()) || v.k != nil {
		return str(name)
	}
	// A value that cannot be absent, read or evaluated as Go requires.
	return call(rtCall("TypeOf", l.typed(v, rep, n.Expression())))
}

// boxed returns v, a value of a mixed union that Rule 0 has taken out of
// the union (rt.Unbox[T](x)), as the value of the union itself, x: where
// any value will do, as for typeof and console.log, the value as it is
// needs no conversion, which could only fail where a call has invalidated
// the narrowing (WSL-T-0026). Any other v is returned as it is.
func boxed(v value) value {
	call, ok := v.x.(*ast.CallExpr)
	if !ok || len(call.Args) != 1 {
		return v
	}
	if ix, ok := call.Fun.(*ast.IndexExpr); ok {
		if sel, ok := ix.X.(*ast.SelectorExpr); ok && sel.Sel.Name == "Unbox" && isIdent(sel.X) && sel.X.(*ast.Ident).Name == typemap.RuntimePackage {
			return value{x: call.Args[0], rep: typemap.MixedOf(0), pure: v.pure}
		}
	}
	return v
}

// typeofName returns typeof of a present value of representation r, or ""
// if the representation does not say (a mixed union, unknown).
func typeofName(r typemap.Rep) string {
	switch r.Kind() {
	case typemap.KindFloat64:
		return "number"
	case typemap.KindString:
		return "string"
	case typemap.KindBool:
		return "boolean"
	case typemap.KindFunc:
		return "function"
	case typemap.KindArray, typemap.KindError, typemap.KindStruct, typemap.KindClass, typemap.KindIface, typemap.KindUnion, typemap.KindTuple, typemap.KindMap, typemap.KindSet, typemap.KindDict:
		return "object"
	}
	return ""
}

// absentTypeof returns typeof of the absent value of r, an rt.Opt or a
// reference that may be absent: "object" for null, "undefined" for
// undefined.
func absentTypeof(r typemap.Rep) string {
	if r.Absent().Kind() == typemap.KindNull {
		return "object"
	}
	return "undefined"
}

// isMixed reports whether r is a mixed union of primitives.
func isMixed(r typemap.Rep) bool { return r.Kind() == typemap.KindMixed }

// isAbsentMixed lowers v === absent, v !== absent, or with loose v == null
// and v != null, for v a value of a mixed union.
func isAbsentMixed(v value, absent typemap.Rep, loose bool, tok token.Token) value {
	if loose {
		x := ast.Expr(rtCall("IsNullish", v.x))
		if tok == token.NEQ {
			x = unary(token.NOT, x)
		}
		return value{x: x, rep: typemap.Bool}
	}
	var other ast.Expr = ident("nil")
	if absent.Kind() == typemap.KindNull {
		other = rtSel("Null")
	}
	return value{x: binary(v.x, tok, other), rep: typemap.Bool, pure: v.pure}
}

// mixedDifference returns the first property whose type is a mixed union
// of different members in the data shapes a and b, which otherwise have the
// same properties, and its types in a and in b, as "string | number".
func mixedDifference(a, b *typemap.Shape) (string, string, string, bool) {
	if a == nil || b == nil || a == b || len(a.Fields()) != len(b.Fields()) {
		return "", "", "", false
	}
	name, ma, mb := "", "", ""
	for _, fa := range a.Fields() {
		fb, ok := b.Field(fa.Name)
		if !ok || fa.Optional != fb.Optional || !fa.Rep.Equal(fb.Rep) {
			return "", "", "", false
		}
		if isMixed(fa.Rep) && fa.Rep.Members() != fb.Rep.Members() && name == "" {
			name, ma, mb = fa.Name, mixedType(fa), mixedType(fb)
		}
	}
	return name, ma, mb, name != ""
}

// mixedType returns the type of the field f, a mixed union, as TypeScript
// writes it (without the undefined of an optional property).
func mixedType(f typemap.Field) string {
	m := f.Rep.Members()
	if f.Optional {
		m &^= typemap.MixedUndefined
	}
	return strings.ReplaceAll(m.String(), "|", " | ")
}
