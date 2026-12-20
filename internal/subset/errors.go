package subset

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// The exceptions of WSL-I-0003 that WSL-T-0015 supports: values of the
// standard library's Error, TypeError and RangeError (recognised by their
// symbol, see typemap.ErrorName), created with new, thrown with throw, and
// read through their message and name.

// msgPrintError reports console.log or console.error of a value that holds
// an error: WSL-I-0003's visible restriction.
const msgPrintError = "Printing a value of type '%s' is not supported: Node.js prints an error with its stack trace, which a native program cannot reproduce. Print its 'message' or 'name' instead, as in 'console.log(e.message)'."

// isErrorConstructor reports whether s is the standard library's Error,
// TypeError or RangeError.
func isErrorConstructor(s tsc.Symbol) bool {
	_, ok := typemap.ErrorName(s)
	return ok
}

// isError reports whether t is an error type that cannot be null or
// undefined: an Error, TypeError or RangeError, or a union of them.
func (v *validator) isError(t tsc.Type) bool {
	r, err := v.m.ValueOf(t)
	return err == nil && r.Kind() == typemap.KindError && r.Absent().IsZero()
}

// holdsError reports whether a value of type t is or holds an error: an
// error type, one that may be null or undefined, or an array of such.
func (v *validator) holdsError(t tsc.Type) bool {
	r, err := v.m.ValueOf(t)
	for err == nil {
		switch r.Kind() {
		case typemap.KindError:
			return true
		case typemap.KindOpt, typemap.KindNullish, typemap.KindArray:
			r = r.Elem()
			continue
		}
		break
	}
	return false
}

// throwStatement allows throw e where e is an error (see isError), or a
// catch binding of type unknown, which is rethrown (its reference is
// checked by catchBindingReference). Throwing any other value, a string, a
// number or an error that may be undefined, is not supported yet: it waits
// for unknown and object types (WSL-I-0003's non-goals).
func (v *validator) throwStatement(n *ast.Node) bool {
	e := n.Expression()
	m := v.mark()
	v.walk(e)
	if v.since(m) {
		return false
	}
	if t := v.typeOf(e); t.Kind() != tsc.KindUnknown && !v.isError(t) && !v.anyIn(t) {
		v.report(diag.UnsupportedSyntax, e, "Throwing a value of type '%s' is not supported yet: only Error, TypeError and RangeError values can be thrown, as in 'throw new Error(\"…\")'.", v.str(t))
	}
	return false
}

// newExpression allows new Error(…), new TypeError(…) and new RangeError(…)
// of the standard library, with no argument or a message: a string, or
// undefined or a string that may be undefined (both no message, as in
// JavaScript). The options argument (with its cause) and spread arguments
// are not supported yet. Any other 'new' is not supported yet.
func (v *validator) newExpression(n *ast.Node) bool {
	callee := ast.SkipParentheses(n.Expression())
	if _, ok := v.programClass(callee); ok {
		return v.newClass(n)
	}
	name, ok := "", false
	if ast.IsIdentifier(callee) {
		name, ok = typemap.ErrorName(v.c.SymbolAtLocation(callee))
	}
	if !ok {
		what := "'new' expressions are"
		if ast.IsIdentifier(callee) {
			what = "'new " + callee.Text() + "(…)' is"
		}
		return v.reject(n, "%s not supported yet: 'new' is supported only for the program's classes and for Error, TypeError and RangeError.", what)
	}
	if len(n.TypeArguments()) > 0 {
		return v.reject(n, "Explicit type arguments are not supported yet.")
	}
	args := n.Arguments()
	for i, a := range args {
		switch {
		case a.Kind == ast.KindSpreadElement:
			v.report(diag.UnsupportedLibrary, a, "A spread argument to 'new %s' is not supported yet.", name)
			return false
		case i > 0:
			v.report(diag.UnsupportedLibrary, a, "The options argument of 'new %s' (an error's cause) is not supported yet: pass the message only.", name)
			return false
		}
	}
	if len(args) == 0 {
		return false
	}
	m := v.mark()
	v.walk(args[0])
	if v.since(m) {
		return false
	}
	t := v.typeOf(args[0])
	if v.anyIn(t) {
		return false
	}
	if r, err := v.m.ValueOf(t); err != nil || !isMessage(r) {
		v.report(diag.UnsupportedLibrary, args[0], "A message of type '%s' for 'new %s' is not supported yet: it must be a string, or undefined for none.", v.str(t), name)
	}
	return false
}

// isMessage reports whether r is the representation of a message argument
// of new Error that the lowering passes on: a string, undefined, or a string
// that may be undefined.
func isMessage(r typemap.Rep) bool {
	switch {
	case r.Kind() == typemap.KindString, r.Kind() == typemap.KindUndefined:
		return true
	case r.Kind() == typemap.KindOpt:
		return r.Elem().Kind() == typemap.KindString && r.Absent().Kind() == typemap.KindUndefined
	}
	return false
}

// errorMember checks the member access n (e.member) on an error: message
// and name may be read, not written; every other member is not supported,
// stack because Node.js's stack trace cannot be reproduced.
func (v *validator) errorMember(n *ast.Node, member string) bool {
	switch {
	case (member == "message" || member == "name") && isWriteTarget(n):
		v.report(diag.UnsupportedLibrary, n, "Assigning to the error property '%s' is not supported yet: an error keeps the name and message it was created with.", member)
	case member == "message" || member == "name":
		v.walk(n.Expression())
	case member == "stack":
		v.report(diag.UnsupportedLibrary, n, "The error property 'stack' is not supported: Node.js's stack trace names JavaScript functions, files and columns, which a native program cannot reproduce. Use 'message' or 'name' instead.")
	default:
		v.report(diag.UnsupportedLibrary, n, "The error property '%s' is not supported yet: the supported ones are message and name.", member)
	}
	return false
}

// neverType allows the type never written as the result type of a function
// declaration, an arrow function or a function type: a function that never
// returns, as one that always throws, which has no Go result. Any other use
// (a variable, a parameter, an element type) has no Go representation.
func (v *validator) neverType(n *ast.Node) bool {
	if p := n.Parent; p != nil && p.Type() == n {
		switch p.Kind {
		case ast.KindFunctionDeclaration, ast.KindArrowFunction, ast.KindFunctionType:
			return false
		}
	}
	v.report(diag.UnsupportedType, n, "The type 'never' is supported only as the result type of a function, one that never returns.")
	return false
}
