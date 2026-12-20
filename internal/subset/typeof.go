package subset

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
)

// typeofExpression checks typeof x as an expression: x may be a value of any
// type that has a representation (the lowering knows its typeof from the
// representation, or asks the value at run time where it may be absent or
// is a mixed union), or a catch binding of type unknown, which
// catchBindingReference allows here. typeof in a type position
// (KindTypeQuery) is not on the allow-list.
func (v *validator) typeofExpression(n *ast.Node) bool {
	e := n.Expression()
	m := v.mark()
	v.walk(e)
	if v.since(m) {
		return false
	}
	t := v.typeOf(e)
	if t.Kind() == tsc.KindUnknown || v.anyIn(t) {
		return false
	}
	if isNever(t) || !v.mappable(t) {
		v.report(diag.UnsupportedSyntax, n, "'typeof' on a value of type '%s' is not supported yet.", v.str(t))
	}
	return false
}
