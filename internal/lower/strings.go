package lower

import (
	"go/ast"
	"go/token"
	"strconv"

	tsast "github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// The string methods (WSL-T-0024) lower to package strings where Go's
// function is JavaScript's method, and to the functions of
// rtsrc/rt/strmethods.go elsewhere:
//
//	s.includes(x)            strings.Contains(s, x)
//	s.startsWith(x)          strings.HasPrefix(s, x)
//	s.endsWith(x)            strings.HasSuffix(s, x)
//	s.repeat(n)              rt.StrRepeat(s, n)
//	s.replace(p, r)          rt.StrReplace(s, p, r)
//	s.replaceAll(p, r)       rt.StrReplaceAll(s, p, r)
//	s.split(sep)             rt.StrSplit(s, sep)       (a *rt.Array[string])
//	s.trim()                 rt.StrTrim(s)             (and StrTrimStart, StrTrimEnd)
//	s.toString()             s                         (rt.Val(s) where s is not a literal)
//
// The comparisons <, <=, > and >= on strings compare in UTF-16 code-unit
// order: rt.CompareUTF16(a, b) < 0, or Go's own a < b where that gives the
// same order (see stringCompare).

// stringMethod lowers the call n of the string method member on recv with
// the arguments args: the receiver first, then the arguments left to right
// (see operands).
func (l *lowerer) stringMethod(n, recv *tsast.Node, member string, args []*tsast.Node) value {
	nodes := append([]*tsast.Node{recv}, args...)
	vals := l.operands(nodes, func(i int, e *tsast.Node) value {
		if member == "repeat" && i == 1 {
			return l.convert(l.expr(e), typemap.Float64, e)
		}
		return l.convert(l.expr(e), typemap.String, e)
	})
	xs := make([]ast.Expr, len(vals))
	for i, v := range vals {
		xs[i] = v.x
	}
	switch member {
	case "includes", "startsWith", "endsWith":
		fn := map[string]string{"includes": "Contains", "startsWith": "HasPrefix", "endsWith": "HasSuffix"}[member]
		return value{x: l.stringsCall(fn, xs...), rep: typemap.Bool}
	case "repeat", "replace", "replaceAll", "trim", "trimStart", "trimEnd":
		fn := map[string]string{"repeat": "StrRepeat", "replace": "StrReplace", "replaceAll": "StrReplaceAll",
			"trim": "StrTrim", "trimStart": "StrTrimStart", "trimEnd": "StrTrimEnd"}[member]
		return value{x: rtCall(fn, xs...), rep: typemap.String}
	case "split":
		return value{x: rtCall("StrSplit", xs...), rep: typemap.ArrayOf(typemap.String)}
	case "toString":
		return l.stringOf(vals[0], recv)
	}
	l.internal(n, "unexpected string method '%s'", member)
	return bad(typemap.String)
}

// stringsCall returns the call strings.name(args...) of Go's package
// strings, which the generated file then imports.
func (l *lowerer) stringsCall(name string, args ...ast.Expr) *ast.CallExpr {
	l.usesStrings = true
	return &ast.CallExpr{Fun: &ast.SelectorExpr{X: ident("strings"), Sel: ident(name)}, Args: args}
}

// stringCompare returns the comparison a op b of two strings (op one of
// <, <=, > and >=) in UTF-16 code-unit order, as JavaScript compares them:
// rt.CompareUTF16(a, b) op 0. Go's own comparison of strings, bytewise,
// is code-point order, which differs from UTF-16 order only where, at the
// first character that differs, one string has a character above U+FFFF
// and the other one from U+E000 to U+FFFF. A string literal whose
// characters are all below U+D800 rules that out, so with one as an operand
// the comparison is Go's a op b.
func stringCompare(a value, op token.Token, b value) value {
	pure := a.pure && b.pure
	if belowSurrogates(a.x) || belowSurrogates(b.x) {
		return value{x: binary(a.x, op, b.x), rep: typemap.Bool, pure: pure}
	}
	return value{x: binary(rtCall("CompareUTF16", a.x, b.x), op, intLit(0)), rep: typemap.Bool, pure: pure}
}

// belowSurrogates reports whether x is a Go string literal whose
// characters are all below U+D800.
func belowSurrogates(x ast.Expr) bool {
	lit, ok := x.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return false
	}
	s, err := strconv.Unquote(lit.Value)
	if err != nil {
		return false
	}
	for _, r := range s {
		if r >= 0xD800 {
			return false
		}
	}
	return true
}
