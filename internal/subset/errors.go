package subset

import (
	"slices"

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
// error type or a subclass of Error, one that may be null or undefined, or
// an array, a map or a set of such.
func (v *validator) holdsError(t tsc.Type) bool {
	r, err := v.m.ValueOf(t)
	return err == nil && errorIn(r)
}

func errorIn(r typemap.Rep) bool {
	return r.Kind() == typemap.KindError || r.Kind() == typemap.KindClass && r.Class().IsError() || slices.ContainsFunc(r.Elems(), errorIn)
}

// throwStatement allows throw e where e is an error (see isErrorValue), or a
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
	if t := v.typeOf(e); t.Kind() != tsc.KindUnknown && !v.isErrorValue(t) && !v.anyIn(t) {
		v.report(diag.UnsupportedSyntax, e, "Throwing a value of type '%s' is not supported yet: only Error, TypeError and RangeError values, and objects of their subclasses, can be thrown, as in 'throw new Error(\"…\")'.", v.str(t))
	}
	return false
}

// newExpression allows new of the program's classes (see newClass), new Map(…)
// and new Set(…) (see newCollection), and new Error(…), new TypeError(…) and new RangeError(…)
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
		if name, ok := typemap.CollectionName(v.c.SymbolAtLocation(callee)); ok {
			return v.newCollection(n, name)
		}
		name, ok = typemap.ErrorName(v.c.SymbolAtLocation(callee))
	}
	if !ok {
		what := "'new' expressions are"
		if ast.IsIdentifier(callee) {
			what = "'new " + callee.Text() + "(…)' is"
		}
		return v.reject(n, "%s not supported yet: 'new' is supported only for the program's classes and for Map, Set, Error, TypeError and RangeError.", what)
	}
	if len(n.TypeArguments()) > 0 {
		return v.reject(n, "Explicit type arguments are not supported yet.")
	}
	v.errorArguments(n.Arguments(), "new "+name)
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
		case ast.KindFunctionDeclaration, ast.KindArrowFunction, ast.KindFunctionType, ast.KindMethodDeclaration:
			return false
		case ast.KindVariableDeclaration:
			// const _exhaustive: never = s (see variableDeclaration).
			if p.Initializer() != nil {
				return false
			}
		case ast.KindParameter:
			// function assertNever(x: never): never.
			pd := p.AsParameterDeclaration()
			if pd.DotDotDotToken == nil && pd.QuestionToken == nil && pd.Initializer == nil {
				return false
			}
		}
	}
	v.report(diag.UnsupportedType, n, "The type 'never' is supported only as the result type of a function (one that never returns), as the type of a parameter (function assertNever(x: never)), and as the type of a variable with an initializer (const _exhaustive: never = s), the forms of an exhaustiveness check.")
	return false
}
