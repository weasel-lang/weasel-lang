package subset

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"
	"github.com/microsoft/TypeScript/tsc/internal/scanner"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
)

// The deny rules: constructs that never belong in the subset, whatever the
// lowering supports (WSL-V-0001 "Reject rather than guess", WSL-A-0003
// "Rejected in the MVP"). Each has its own code and suggests a rewrite.
//
// The rules run before the allow-list, so that a denied construct gets its
// specific diagnostic rather than "not supported yet". A denied node is not
// itself walked further, but the operands it wraps are, since they can hold
// violations of their own.
//
// The type any is denied where it is written (here) and where it is inferred
// (by the type checks of declarations, see checkType).

const (
	msgAny = "The type 'any' is not allowed: it switches off type checking, so weasel-ts cannot choose a Go representation. Write the specific type instead."

	msgEval = "'eval' is not allowed: weasel-ts compiles the program ahead of time and cannot run code built at run time. Write the code directly instead."

	msgFunction = "The 'Function' constructor is not allowed: it builds a function from strings at run time, which a compiled program cannot do. Write an arrow function or a function declaration instead."

	msgAssertion = "The type assertion '%s' is not allowed: it is not checked at run time, so the value might not have the asserted type. Declare the variable with the type, or narrow the value with a check such as 'x !== undefined', instead; only 'as const' is allowed."

	msgKeysAssertion = "The type assertion '%s' is not allowed: it is not checked at run time, and 'Object.keys' gives strings because an object may have more properties than its type says. Write the keys in an array of the type you need, as in 'const keys: (\"a\" | \"b\")[] = [\"a\", \"b\"]', or compare each key with the names you expect."

	msgNonNull = "The non-null assertion '!' is not allowed: it is not checked at run time. Check the value explicitly instead, as in 'if (x !== undefined) { … }'."

	msgLooseEquality = "'%s' is not allowed between operands of type '%s' and '%s': it converts its operands before comparing them. Use '%s' instead, or compare with null ('x == null' is true for both null and undefined)."
)

// deny applies the deny rules to n. It reports and returns true if one
// applies; it then has walked whatever of n's subtree still needs
// validating.
func (v *validator) deny(n *ast.Node) bool {
	switch n.Kind {
	case ast.KindAnyKeyword:
		v.denied(diag.AnyType, n, msgAny)
		return true

	case ast.KindIdentifier:
		// A reference to eval or Function other than in a call, such as
		// const e = eval.
		switch name, _ := v.global(n); name {
		case "eval":
			v.denied(diag.Eval, n, msgEval)
			return true
		case "Function":
			v.denied(diag.FunctionConstructor, n, msgFunction)
			return true
		}

	case ast.KindCallExpression, ast.KindNewExpression:
		switch v.calledGlobal(n.Expression()) {
		case "eval":
			v.denied(diag.Eval, n, msgEval)
			v.walkAll(n.Arguments())
			return true
		case "Function":
			v.denied(diag.FunctionConstructor, n, msgFunction)
			v.walkAll(n.Arguments())
			return true
		}

	case ast.KindAsExpression:
		if !ast.IsConstAssertion(n) {
			msg := msgAssertion
			if name, ok := v.objectFunction(ast.SkipParentheses(n.Expression())); ok && name == "keys" {
				msg = msgKeysAssertion
			}
			v.denied(diag.TypeAssertion, n, msg, "as "+scanner.GetTextOfNode(n.Type()))
			v.walk(n.Expression())
			return true
		}

	case ast.KindTypeAssertionExpression:
		v.denied(diag.TypeAssertion, n, msgAssertion, "<"+scanner.GetTextOfNode(n.Type())+">")
		v.walk(n.Expression())
		return true

	case ast.KindNonNullExpression:
		v.denied(diag.NonNullAssertion, n, msgNonNull)
		v.walk(n.Expression())
		return true

	case ast.KindBinaryExpression:
		b := n.AsBinaryExpression()
		op := b.OperatorToken.Kind
		if op != ast.KindEqualsEqualsToken && op != ast.KindExclamationEqualsToken {
			return false
		}
		lt, rt := v.typeOf(b.Left), v.typeOf(b.Right)
		if v.samePrimitive(lt, rt) || isNullLiteral(b.Left) || isNullLiteral(b.Right) {
			return false
		}
		strict := "==="
		if op == ast.KindExclamationEqualsToken {
			strict = "!=="
		}
		v.denied(diag.LooseEquality, n, msgLooseEquality, scanner.TokenToString(op), v.str(lt), v.str(rt), strict)
		v.walkChildren(n)
		return true
	}
	return false
}

// denied reports a deny rule's diagnostic at n.
func (v *validator) denied(code diag.Code, n *ast.Node, format string, args ...any) {
	v.report(code, n, format, args...)
	v.denials++
}

// calledGlobal returns the name of the library global that a call or new
// expression calls directly, such as "eval" for eval(s), (eval)(s) or
// globalThis.eval(s), or "".
func (v *validator) calledGlobal(callee *ast.Node) string {
	e := ast.SkipParentheses(callee)
	if name, ok := v.global(e); ok {
		return name
	}
	if e.Kind == ast.KindPropertyAccessExpression {
		if recv, ok := v.global(ast.SkipParentheses(e.Expression())); ok && recv == "globalThis" && ast.IsIdentifier(e.Name()) {
			return e.Name().Text()
		}
	}
	return ""
}

// isNullLiteral reports whether e, in parentheses or not, is the literal
// null. 'x == null' and 'x != null' are allowed whatever x's type: they test
// for both null and undefined, the one use of loose equality that idiomatic
// TypeScript keeps.
func isNullLiteral(e *ast.Node) bool {
	return ast.SkipParentheses(e).Kind == ast.KindNullKeyword
}

// samePrimitive reports whether two types are of the same primitive type
// (number, string or boolean), literal types and unions of literals
// included. '==' and '!=' between them are the same as '===' and '!=='.
func (v *validator) samePrimitive(a, b tsc.Type) bool {
	ka, kb := v.baseKind(a), v.baseKind(b)
	if ka != kb {
		return false
	}
	switch ka {
	case tsc.KindNumber, tsc.KindString, tsc.KindBoolean:
		return true
	}
	return false
}
