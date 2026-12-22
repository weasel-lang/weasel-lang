package subset

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// Tuples (WSL-T-0045): a tuple type of a fixed number of elements is a Go
// struct, so its elements are read and written by literal indices or by
// destructuring, and nothing treats it as an array: not a method, a loop, a
// spread, an index known only at run time, or an assignment to an array type
// (which the lowering reports, see its rule5).

// tupleAdvice says what to do instead of using a tuple as an array.
const tupleAdvice = "weasel-ts represents a tuple by a Go struct, not by an array. Destructure it, as in 'const [a, b] = t', or build an array of its elements, as in '[t[0], t[1]]'"

// isTuple reports whether t is a tuple type with a representation, possibly
// with null or undefined.
func (v *validator) isTuple(t tsc.Type) bool {
	r, err := v.m.ValueOf(t)
	if err != nil {
		return false
	}
	if r.Kind() == typemap.KindNullish {
		r = r.Elem()
	}
	return r.Kind() == typemap.KindTuple
}

// tupleType checks a tuple type: its elements' types, then that it maps to a
// struct. Optional and rest elements, which the mapping rejects, are not
// checked themselves.
func (v *validator) tupleType(n *ast.Node) bool {
	fixed := true
	for _, e := range n.Elements() {
		switch e.Kind {
		case ast.KindOptionalType, ast.KindRestType:
			fixed = false
		case ast.KindNamedTupleMember:
			m := e.AsNamedTupleMember()
			fixed = fixed && m.QuestionToken == nil && m.DotDotDotToken == nil
		}
	}
	m := v.mark()
	if fixed {
		v.walkChildren(n)
	}
	if !v.since(m) {
		v.checkType(n, nil, "the tuple type", v.c.TypeAtLocation(n), false, false)
	}
	return false
}

// namedTupleMember checks the type of a labelled tuple element (x: number),
// whose label only documents it.
func (v *validator) namedTupleMember(n *ast.Node) bool {
	v.walk(n.Type())
	return false
}

// tupleMember checks the property access n (t.member) on a tuple of type t:
// length, read. It reports whether the receiver is to be walked.
func (v *validator) tupleMember(n *ast.Node, t tsc.Type, member string) bool {
	switch {
	case member != "length" && arrayMethods[member]:
		v.report(diag.UnsupportedLibrary, n, "The array method '%s' on a tuple of type '%s' is not supported yet: %s.", member, v.str(t), tupleAdvice)
	case member != "length":
		v.report(diag.UnsupportedLibrary, n, "The array property '%s' of a tuple of type '%s' is not supported yet: %s.", member, v.str(t), tupleAdvice)
	case isWriteTarget(n) || ast.IsAssignmentTarget(n):
		v.report(diag.UnsupportedLibrary, n, "Assigning to 'length' is not supported yet.")
	default:
		return true
	}
	return false
}

// tupleIndex checks the element access n of a tuple of type t: its index
// must be a number literal (tsc checks that the tuple has the element).
func (v *validator) tupleIndex(n *ast.Node, t tsc.Type) bool {
	i := n.AsElementAccessExpression().ArgumentExpression
	if _, ok := tsc.TupleIndex(n); !ok {
		v.report(diag.UnsupportedType, i, "Indexing a tuple of type '%s' with '%s' is not supported: weasel-ts represents a tuple by a Go struct with a field per element, so the index must be a number literal, as in 't[0]'. Destructure the tuple instead, as in 'const [a, b] = t'.", v.str(t), scanner.GetTextOfNode(i))
		return false
	}
	return true
}

// tupleContextFits reports whether the lowering can build the value of n, an
// array literal or a conditional, for its contextual type ctx. It can
// unless ctx is a tuple type that n's own type is not assignable to: the
// type of a destructuring pattern, whose defaults say what the elements
// may be, not what they are (const [a = 1] = c ? ["x"] : ["y"]).
func (v *validator) tupleContextFits(n *ast.Node, ctx tsc.Type) bool {
	return !v.isTuple(ctx) || v.c.IsTypeAssignableTo(v.typeOf(n), ctx)
}
