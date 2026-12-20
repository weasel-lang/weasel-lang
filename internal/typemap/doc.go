// Package typemap maps TypeScript types to their Go representations, as
// decided in .vloom/WSL-A-0003.md, for the language slice of WSL-I-0001.
//
// A Rep describes a Go representation. Its GoType is a go/ast expression
// that qualifies runtime types with the package identifier rt
// (RuntimePackage). A Mapper, built over a tsc.Checker, maps checker types:
//
//	number, numeric literal types            float64
//	boolean, true, false                     bool
//	string, string literal, template literal string (holding WTF-8)
//	T[], Array<T>, readonly T[]              *rt.Array[T']
//	T | undefined, T' a value representation rt.Opt[T']
//	T | undefined, T' a reference            T', with nil for undefined
//	literal unions of one primitive          that primitive (1 | 2 → float64)
//	(a: A, b: B) => R                        func(A', B') R'
//	void, as a function's return type        no result
//
// Value representations are float64, bool, string and rt.Opt; reference
// representations, whose absent value is nil, are *rt.Array and func. tsc
// flattens unions, so boolean | undefined arrives as true | false | undefined
// and is still rt.Opt[bool].
//
// A function type must have exactly one call signature and nothing else (no
// construct signatures, properties or index signatures). Its signature must
// not be generic and must not have a this parameter, optional or default
// parameters, or a rest parameter. Parameter types are mapped from the
// parameter symbols (Checker.TypeOfSymbol) and the result from
// Checker.ReturnTypeOfSignature, so an inferred return type is used where the
// source states none. Mapper.SignatureOf maps the signature of a function
// declaration the same way.
//
// Every other type (null, unknown, any, never, bigint, symbol, object types,
// tuples, enums, intersections, type parameters, other unions, recursive
// types, and void or undefined outside the places above) is not supported
// yet: the Mapper returns an *Unsupported error naming the TypeScript type as
// tsc writes it, and Mapper.At or Unsupported.Diagnostic turn it into a
// WSL2001 diagnostic at the use site. The Mapper never panics on a type it
// does not know.
//
// The entry points differ in what they accept besides the types above:
//
//	Of        storage: variables, parameters, elements, results
//	Result    a return type: also void, as Void (no result)
//	ValueOf   an expression's type: also undefined, as Undefined
//
// Void and Undefined have no Go type.
//
// # Rule 0
//
// A variable is represented by its declared type, and each reference by its
// narrowed type (WSL-A-0003, Rule 0). Convert(from, to) says which
// Conversion turns a Go value of representation from into representation to:
// None, UnwrapOpt (rt.Opt[T] to T, after narrowing away undefined), WrapSome
// (T into an rt.Opt[T] slot), NoneOf and Nil (the value undefined into an
// rt.Opt or reference slot). Mapper.Conversion does the same for two checker
// types, and Conversion.Apply builds the Go expression.
//
// This package depends on the TypeScript compiler only through the
// internal/tsc wrappers (see the dependency boundary in package tsc).
package typemap
