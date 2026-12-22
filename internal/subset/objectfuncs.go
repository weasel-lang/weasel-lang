package subset

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/tsc"
	"github.com/microsoft/TypeScript/tsc/weasel/internal/typemap"
)

// The functions of Object (WSL-T-0049, WSL-I-0006 decision F): keys, values
// and entries of dictionaries, keys of data shapes and unions of them, and
// fromEntries of an iterable of pairs, giving a dictionary.

// objectFunctions are the functions of Object that the subset supports, as
// callees.
var objectFunctions = map[string]bool{"entries": true, "fromEntries": true, "keys": true, "values": true}

// objectAdvice says what to write instead of some other functions of
// Object.
var objectAdvice = map[string]string{
	"assign":              "build a new object with a spread, as in '{ ...a, ...b }', or assign the properties one by one",
	"create":              "write an object literal, or a class",
	"freeze":              "declare the properties 'readonly', which tsc checks",
	"getOwnPropertyNames": "use 'Object.keys'",
	"groupBy":             "collect the groups in a 'Map<string, T[]>' or a 'Record<string, T[]>' in a loop",
	"hasOwn":              "compare a property of a dictionary with undefined, as in 'd[k] !== undefined', or use a 'Map' and its method 'has'",
	"is":                  "use '===', and 'Number.isNaN' to find NaN",
}

// objectFunction returns the name of the function if n is a call of one of
// objectFunctions.
func (v *validator) objectFunction(n *ast.Node) (string, bool) {
	if n.Kind != ast.KindCallExpression {
		return "", false
	}
	callee := ast.SkipParentheses(n.Expression())
	if callee.Kind != ast.KindPropertyAccessExpression || !objectFunctions[callee.Name().Text()] {
		return "", false
	}
	g, ok := v.global(ast.SkipParentheses(callee.Expression()))
	return callee.Name().Text(), ok && g == "Object"
}

// objectMember rejects the member access n (Object.member), which is not
// the callee of a supported call.
func (v *validator) objectMember(n *ast.Node, member string) {
	if objectFunctions[member] {
		v.report(diag.UnsupportedLibrary, n, "'Object.%s' is supported only when called directly, as in 'Object.%s(…)'.", member, member)
		return
	}
	advice := ""
	if a, ok := objectAdvice[member]; ok {
		advice = " Instead, " + a + "."
	}
	v.denied(diag.UnsupportedLibrary, n, "'Object.%s' is not supported yet: the supported functions of Object are entries, fromEntries, keys and values.%s", member, advice)
}

// objectCall checks the call n of Object.name, one of objectFunctions. Its
// reports count as denials, so that a variable that takes its type from a
// rejected call, often any, is not reported again.
func (v *validator) objectCall(n *ast.Node, name string) bool {
	args := n.Arguments()
	if ast.IsOptionalChain(n) {
		v.denied(diag.UnsupportedLibrary, n, "'Object.%s' in an optional chain is not supported: 'Object' is never undefined. Write '.' instead of '?.'.", name)
		return false
	}
	for _, a := range args {
		if a.Kind == ast.KindSpreadElement {
			v.denied(diag.UnsupportedLibrary, a, "A spread argument to 'Object.%s' is not supported yet.", name)
			return false
		}
	}
	m := v.mark()
	v.walkAll(n.TypeArguments())
	v.walkAll(args)
	if v.since(m) || len(args) != 1 {
		return false
	}
	if t := v.typeOf(args[0]); v.anyIn(t) {
		return false
	} else if name == "fromEntries" {
		v.fromEntries(n, args[0])
		return false
	} else if why := v.objectArgument(name, args[0], t); why != "" {
		v.denied(diag.UnsupportedLibrary, args[0], "'Object.%s' of a value of type '%s' is not supported: %s.", name, v.str(t), why)
		return false
	}
	v.checkType(n, nil, "the result of 'Object."+name+"'", v.typeOf(n), false, false)
	return false
}

// objectArgument returns why the argument arg of Object.name (keys, values
// or entries), of type t, is not supported, with a suggestion, or "".
func (v *validator) objectArgument(name string, arg *ast.Node, t tsc.Type) string {
	if hasNullish(t) {
		return "it may be null or undefined, for which JavaScript throws a TypeError. Narrow it first"
	}
	if _, ok := v.classOf(t); ok {
		if name == "keys" {
			return "only the keys of dictionaries (Record<string, V>) and of objects of types with only properties can be listed, not the fields of a class. Write their names in an array, as in '[\"a\", \"b\"]'"
		}
		return "only dictionaries (Record<string, V>) have values and entries that can be listed, not class instances. Read the fields one by one"
	}
	switch {
	case v.isDict(t):
		return ""
	case v.isTuple(t) || v.c.IsTupleType(t):
		return "it takes no tuples. Read the elements one by one, as in 't[0]'"
	case v.isArray(t):
		if name == "values" {
			return "an array is its own values already. Use the array, or a copy of it, as in '[...xs]'"
		}
		return "it gives the indices of an array as strings. Use '" + map[string]string{"keys": "xs.keys()", "entries": "xs.entries()"}[name] + "', whose indices are numbers, as in 'for (const … of xs." + name + "())'"
	case v.isCollection(t):
		return "the entries of a map or a set are not properties of the object, so JavaScript gives an empty array. Use its own method, as in 'Array.from(m." + name + "())'"
	case v.isString(t):
		return "it lists the characters of the string under the encoding's indices. Use 'Array.from(s)' for the characters"
	case v.isNumber(t) || v.isBoolean(t) || v.isMixed(t):
		return "it is not an object, and JavaScript gives an empty array for it, or the characters of a string"
	case v.isFunction(t):
		return "a function has no properties to list"
	case v.isError(t):
		return "an error's message and stack are not listed by it. Read 'message' and 'name'"
	}
	if _, ok := v.ifaceOf(t); ok {
		return "the type is an interface with methods, whose object may be a class instance with other fields than the interface says. Use a type with only properties, or a dictionary (Record<string, V>)"
	}
	r, err := v.m.ValueOf(t)
	switch {
	case err != nil:
		return "the type has no Go representation. Give the object a declared type: a dictionary (Record<string, V>), or for 'Object.keys' an interface with only properties"
	case name != "keys" && (r.Kind() == typemap.KindStruct || r.Kind() == typemap.KindUnion):
		if skipConst(arg).Kind == ast.KindObjectLiteralExpression {
			return "it takes only dictionaries. Declare the object as one first, as in 'const d: Record<string, number> = { … }'"
		}
		return "it takes only dictionaries, because the properties of other objects may have different types, which TypeScript joins in one union, or in 'any'. Read the properties one by one, or make the object a dictionary (Record<string, V>)"
	case r.Kind() == typemap.KindStruct:
		return ""
	case r.Kind() == typemap.KindUnion:
		for _, m := range r.Union().Members() {
			if m.Kind() != typemap.KindStruct {
				return "a member of the union is a class, whose fields cannot be listed. Narrow the value to a member with only properties"
			}
		}
		return ""
	}
	return "it takes only dictionaries (Record<string, V>) and, for 'Object.keys', objects of types with only properties"
}

// fromEntries checks the call n of Object.fromEntries with the argument arg,
// which has been walked: an iterable of pairs whose keys are strings or
// numbers, and a result that is a dictionary: tsc gives any where it does
// not see such pairs.
func (v *validator) fromEntries(n, arg *ast.Node) {
	t, at := v.typeOf(n), v.typeOf(arg)
	pairs := false
	if lit := skipConst(arg); lit.Kind == ast.KindArrayLiteralExpression {
		pairs = true
		for _, e := range lit.Elements() {
			x := skipConst(e)
			pairs = pairs && x.Kind == ast.KindArrayLiteralExpression && len(x.Elements()) == 2 && isPlainArrayLiteral(x)
		}
	}
	switch {
	case t.Kind() == tsc.KindAny:
		v.denied(diag.AnyType, n, "The result of this 'Object.fromEntries' is of type 'any', which is not allowed: TypeScript does not see entries [K, V] with string or number keys in an argument of type '%s'. Make each entry a pair, as in 'xs.map((x) => [x.id, x] as const)', or write the type of the values where they differ, as in 'Object.fromEntries<number | string>(…)'.", v.str(at))
		return
	case pairs:
	case isIteratorType(at) && !v.isIterable(arg):
		v.deferred++
		return
	case v.isTuple(at) || v.c.IsTupleType(at):
		v.denied(diag.UnsupportedLibrary, arg, "'Object.fromEntries' of a tuple of type '%s' is not supported yet: %s.", v.str(at), tupleAdvice)
		return
	case !v.isIterable(arg) || !v.yieldsPairs(arg):
		v.denied(diag.UnsupportedLibrary, arg, "'Object.fromEntries' of a value of type '%s' is not supported yet: it takes an array, a map, a set or one of their iterators, whose elements are tuples [K, V] of one type.", v.str(at))
		return
	}
	if !pairs && !v.iterableBranches(arg) {
		return
	}
	if ctx := v.c.ContextualType(n); !ctx.IsZero() && v.isDict(ctx) && v.c.IsTypeAssignableTo(t, ctx) {
		return // built in the type that the context expects
	}
	v.checkType(n, nil, "the result of 'Object.fromEntries'", t, false, false)
}

// iterableBranches checks the array literals among the values that e may
// have, the branches of a conditional or logical expression, where e is the
// argument of Object.fromEntries, Array.from, new Map or new Set: [] has the
// type never[] there, since the parameter's type says only that it is
// iterable.
func (v *validator) iterableBranches(e *ast.Node) bool {
	e = skipConst(e)
	switch e.Kind {
	case ast.KindConditionalExpression:
		c := e.AsConditionalExpression()
		return v.iterableBranches(c.WhenTrue) && v.iterableBranches(c.WhenFalse)
	case ast.KindBinaryExpression:
		b := e.AsBinaryExpression()
		return v.iterableBranches(b.Left) && v.iterableBranches(b.Right)
	case ast.KindArrayLiteralExpression:
		if t := v.typeOf(e); len(e.Elements()) == 0 && !v.mappable(t) {
			v.denied(diag.UnsupportedType, e, "The empty array literal has the type '%s' here, which has no Go representation. Declare a variable for the empty array first, with its type, as in 'const none: number[] = [];'.", v.str(t))
			return false
		}
	}
	return true
}
