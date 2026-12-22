package subset

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
)

// The library functions and values for numbers that the subset supports
// (WSL-T-0025): conversions between numbers and strings, toFixed, the
// predicates and constants of Number, and the functions of Math whose
// results Go reproduces exactly.

// globalFunctions are the global functions the subset supports, as callees.
var globalFunctions = map[string]bool{
	"String": true, "Number": true, "parseInt": true, "parseFloat": true, "isNaN": true, "isFinite": true,
}

// globalValues are the global values the subset supports, besides
// undefined.
var globalValues = map[string]bool{"NaN": true, "Infinity": true}

// mathFunctions are the functions of Math that the subset supports, as
// callees: their results are exactly V8's.
var mathFunctions = map[string]bool{
	"abs": true, "ceil": true, "floor": true, "hypot": true, "max": true, "min": true, "pow": true,
	"random": true, "round": true, "sign": true, "sqrt": true, "trunc": true,
}

// mathFunctionList names mathFunctions in messages.
const mathFunctionList = "abs, ceil, floor, hypot, max, min, pow, random, round, sign, sqrt and trunc"

// mathConstants are the constants of Math, all supported.
var mathConstants = map[string]bool{
	"E": true, "LN10": true, "LN2": true, "LOG10E": true, "LOG2E": true, "PI": true, "SQRT1_2": true, "SQRT2": true,
}

// fdlibmFunctions are the functions of Math that V8 computes with its own
// port of fdlibm (src/base/ieee754.cc). Go's math package computes them
// with other algorithms, whose results differ in the last bit for some
// arguments, so they need an exact port of V8's code (WSL-I-0004's
// non-goals). Math.cbrt is one: Go's math.Cbrt differs from V8's for about
// one argument in twelve.
var fdlibmFunctions = map[string]bool{
	"acos": true, "acosh": true, "asin": true, "asinh": true, "atan": true, "atan2": true, "atanh": true,
	"cbrt": true, "cos": true, "cosh": true, "exp": true, "expm1": true, "log": true, "log10": true,
	"log1p": true, "log2": true, "sin": true, "sinh": true, "tan": true, "tanh": true,
}

// numberFunctions are the functions of Number that the subset supports, as
// callees.
var numberFunctions = map[string]bool{
	"isFinite": true, "isInteger": true, "isNaN": true, "isSafeInteger": true, "parseFloat": true, "parseInt": true,
}

// numberConstants are the constants of Number, all supported.
var numberConstants = map[string]bool{
	"EPSILON": true, "MAX_SAFE_INTEGER": true, "MAX_VALUE": true, "MIN_SAFE_INTEGER": true, "MIN_VALUE": true,
	"NaN": true, "NEGATIVE_INFINITY": true, "POSITIVE_INFINITY": true,
}

// numberStaticList names numberFunctions and numberConstants in messages.
const numberStaticList = "isFinite, isInteger, isNaN, isSafeInteger, parseFloat and parseInt, and the constants EPSILON, MAX_SAFE_INTEGER, MAX_VALUE, MIN_SAFE_INTEGER, MIN_VALUE, NaN, NEGATIVE_INFINITY and POSITIVE_INFINITY"

// msgFdlibm reports a Math function of fdlibmFunctions.
const msgFdlibm = "'Math.%s' is not supported yet: V8 computes it with its own port of fdlibm, whose results Go's math package does not reproduce exactly, so it needs an exact port of V8's fdlibm."

// globalIdentifier checks a reference to the library global name (not
// undefined or console): NaN and Infinity as values, String, Number,
// parseInt, parseFloat, isNaN and isFinite as callees, and Math and Number
// as the receivers of members (which propertyAccess checks).
func (v *validator) globalIdentifier(n *ast.Node, name string) bool {
	p := n.Parent
	switch {
	case globalValues[name] && isWriteTarget(n):
		v.report(diag.UnsupportedLibrary, n, "Assigning to the global '%s' is not supported.", name)
	case globalValues[name]:
		return true
	case (name == "Math" || name == "Number") && p != nil && p.Kind == ast.KindPropertyAccessExpression && p.Expression() == n:
		return true
	case globalFunctions[name] && isCallee(n):
		return true
	case globalFunctions[name]:
		v.report(diag.UnsupportedLibrary, n, "'%s' is supported only when called directly, as in '%s(…)'.", name, name)
	case name == "Math":
		v.report(diag.UnsupportedLibrary, n, "'Math' is supported only in member accesses such as 'Math.floor(x)' and 'Math.PI'.")
	case isErrorConstructor(v.c.SymbolAtLocation(n)) && isCallee(n):
		v.report(diag.UnsupportedLibrary, n, "Calling '%s' without 'new' is not supported yet: write 'new %s(…)'.", name, name)
	case isErrorConstructor(v.c.SymbolAtLocation(n)):
		v.report(diag.UnsupportedLibrary, n, "'%s' is supported only in 'new %s(…)' and as a type.", name, name)
	case isCollectionConstructor(v.c.SymbolAtLocation(n)):
		v.report(diag.UnsupportedLibrary, n, "'%s' is supported only in 'new %s(…)' and as a type.", name, name)
	case name == "Object":
		v.report(diag.UnsupportedLibrary, n, "'Object' is supported only in calls such as 'Object.keys(o)'.")
	default:
		v.report(diag.UnsupportedLibrary, n, "The global '%s' is not supported yet.", name)
	}
	return false
}

// mathMember checks the member access n (Math.member): the functions of
// mathFunctions as callees and the constants.
func (v *validator) mathMember(n *ast.Node, member string) {
	switch {
	case mathConstants[member]:
	case mathFunctions[member] && isCallee(n):
	case mathFunctions[member]:
		v.report(diag.UnsupportedLibrary, n, "'Math.%s' is supported only when called directly, as in 'Math.%s(…)'.", member, member)
	case fdlibmFunctions[member]:
		v.report(diag.UnsupportedLibrary, n, msgFdlibm, member)
	default:
		v.report(diag.UnsupportedLibrary, n, "'Math.%s' is not supported yet: the supported members of Math are the functions %s, and the constants.", member, mathFunctionList)
	}
}

// numberStaticMember checks the member access n (Number.member): the
// functions of numberFunctions as callees and the constants.
func (v *validator) numberStaticMember(n *ast.Node, member string) {
	switch {
	case numberConstants[member]:
	case numberFunctions[member] && isCallee(n):
	case numberFunctions[member]:
		v.report(diag.UnsupportedLibrary, n, "'Number.%s' is supported only when called directly, as in 'Number.%s(…)'.", member, member)
	default:
		v.report(diag.UnsupportedLibrary, n, "'Number.%s' is not supported yet: the supported members of Number are the functions %s.", member, numberStaticList)
	}
}

// primitiveMember checks the member access n (x.member) on a number or a
// boolean (kind names which): toString as a callee, and toFixed on a
// number.
func (v *validator) primitiveMember(n *ast.Node, member, kind string) bool {
	switch {
	case member == "toString" || member == "toFixed" && kind == "number":
		if !isCallee(n) {
			v.report(diag.UnsupportedLibrary, n, "'%s' is supported only when called directly, as in 'x.%s(…)'.", member, member)
			return false
		}
		v.walk(n.Expression())
	case kind == "number":
		v.report(diag.UnsupportedLibrary, n, "The number property '%s' is not supported yet: the supported ones are the methods toFixed and toString.", member)
	default:
		v.report(diag.UnsupportedLibrary, n, "The boolean property '%s' is not supported yet: the supported one is the method toString.", member)
	}
	return false
}

// numberLibraryCall checks a call n of a supported library function for
// numbers, beyond what the checker has checked, and reports whether n is
// one: callee is the function (String, Number, parseInt, …, Math.max,
// Number.isInteger, …, or a toString or toFixed method), which its own
// check validates.
//
//   - String(x) and Number(x) take a number, a string or a boolean (or a
//     mixed union of these, null and undefined included), or no
//     argument;
//   - Number.isInteger, isFinite, isNaN and isSafeInteger take a number
//     (their declared parameter is unknown);
//   - toString takes no radix;
//   - spread arguments only where they fill a rest parameter (Math.min,
//     max and hypot), as the spread check enforces.
func (v *validator) numberLibraryCall(n, callee *ast.Node) (ok, handled bool) {
	args := n.Arguments()
	name := ""
	switch {
	case ast.IsIdentifier(callee):
		g, isGlobal := v.global(callee)
		if !isGlobal || !globalFunctions[g] {
			return false, false
		}
		name = g
	case callee.Kind == ast.KindPropertyAccessExpression && ast.IsIdentifier(callee.Name()):
		member := callee.Name().Text()
		recv := ast.SkipParentheses(callee.Expression())
		g, isGlobal := v.global(recv)
		switch {
		case isGlobal && g == "Math" && mathFunctions[member]:
			return true, true // the checker has checked the numbers
		case isGlobal && g == "Number" && numberFunctions[member]:
			name = "Number." + member
		case !isGlobal && member == "toString" && (v.isNumber(v.receiverType(callee)) || v.isBoolean(v.receiverType(callee))):
			name = "toString"
		default:
			return false, false
		}
	default:
		return false, false
	}
	switch name {
	case "String", "Number":
		if len(args) == 1 && args[0].Kind != ast.KindSpreadElement {
			if t := v.typeOf(args[0]); !v.isPrimitive(t) && !v.isMixed(t) && !v.anyIn(t) {
				v.report(diag.UnsupportedLibrary, args[0], "'%s(x)' with an argument of type '%s' is not supported yet: it converts a number, a string or a boolean, or a mixed union of these.", name, v.str(t))
				return false, true
			}
		}
	case "Number.isInteger", "Number.isFinite", "Number.isNaN", "Number.isSafeInteger":
		if len(args) == 1 && args[0].Kind != ast.KindSpreadElement {
			if t := v.typeOf(args[0]); !v.isNumber(t) && !v.anyIn(t) {
				v.report(diag.UnsupportedLibrary, args[0], "'%s' with an argument of type '%s' is not supported yet: it takes a number.", name, v.str(t))
				return false, true
			}
		}
	case "toString":
		if len(args) > 0 {
			v.report(diag.UnsupportedLibrary, args[0], "'toString' with a radix is not supported yet: weasel-ts converts numbers to decimal strings only.")
			return false, true
		}
	}
	for _, a := range args {
		if a.Kind == ast.KindSpreadElement {
			v.report(diag.UnsupportedLibrary, a, "A spread argument to '%s' is not supported yet.", name)
			return false, true
		}
	}
	return true, true
}
