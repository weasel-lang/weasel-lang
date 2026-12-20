package tsc

import "github.com/microsoft/TypeScript/tsc/internal/checker"

// TypeKind is a coarse classification of a type, enough for the type mapping
// (WSL-A-0003) to choose a Go representation or reject the type.
type TypeKind int

// The type kinds. Literal types have their own kinds, separate from their
// primitive. KindObject covers every object type: arrays, tuples, functions,
// classes, interfaces and object literals; use Checker.IsArrayType and
// friends to tell them apart.
const (
	KindInvalid         TypeKind = iota // the zero Type
	KindAny                             // any
	KindUnknown                         // unknown
	KindNever                           // never
	KindVoid                            // void
	KindUndefined                       // undefined
	KindNull                            // null
	KindNumber                          // number
	KindNumberLiteral                   // 1, 2.5, …
	KindString                          // string
	KindStringLiteral                   // "a", …
	KindTemplateLiteral                 // `a${string}` as a type
	KindBoolean                         // boolean (tsc's union true | false)
	KindBooleanLiteral                  // true, false
	KindBigInt                          // bigint
	KindBigIntLiteral                   // 1n, …
	KindSymbol                          // symbol and unique symbol
	KindEnum                            // a union enum type or a computed enum member
	KindUnion                           // any other union
	KindIntersection                    // A & B
	KindObject                          // arrays, functions, classes, interfaces, object literals, …
	KindNonPrimitive                    // the type object
	KindTypeParameter                   // T
	KindOther                           // keyof T, T[K], conditional, substitution, string mapping types
)

var kindNames = [...]string{
	KindInvalid:         "invalid",
	KindAny:             "any",
	KindUnknown:         "unknown",
	KindNever:           "never",
	KindVoid:            "void",
	KindUndefined:       "undefined",
	KindNull:            "null",
	KindNumber:          "number",
	KindNumberLiteral:   "number literal",
	KindString:          "string",
	KindStringLiteral:   "string literal",
	KindTemplateLiteral: "template literal",
	KindBoolean:         "boolean",
	KindBooleanLiteral:  "boolean literal",
	KindBigInt:          "bigint",
	KindBigIntLiteral:   "bigint literal",
	KindSymbol:          "symbol",
	KindEnum:            "enum",
	KindUnion:           "union",
	KindIntersection:    "intersection",
	KindObject:          "object",
	KindNonPrimitive:    "non-primitive object",
	KindTypeParameter:   "type parameter",
	KindOther:           "other",
}

func (k TypeKind) String() string {
	if k >= 0 && int(k) < len(kindNames) {
		return kindNames[k]
	}
	return "TypeKind(?)"
}

// kindOf classifies a type by its flags. The order of the tests matters:
// boolean is a union carrying the Boolean flag, and an enum literal also
// carries the flag of its literal (NumberLiteral or StringLiteral), so those
// are tested before union and literal.
func kindOf(f checker.TypeFlags) TypeKind {
	switch {
	case f&checker.TypeFlagsAny != 0:
		return KindAny
	case f&checker.TypeFlagsUnknown != 0:
		return KindUnknown
	case f&checker.TypeFlagsNever != 0:
		return KindNever
	case f&checker.TypeFlagsVoid != 0:
		return KindVoid
	case f&checker.TypeFlagsUndefined != 0:
		return KindUndefined
	case f&checker.TypeFlagsNull != 0:
		return KindNull
	case f&checker.TypeFlagsBoolean != 0:
		return KindBoolean
	case f&(checker.TypeFlagsEnumLiteral|checker.TypeFlagsEnum) != 0:
		return KindEnum
	case f&checker.TypeFlagsNumber != 0:
		return KindNumber
	case f&checker.TypeFlagsNumberLiteral != 0:
		return KindNumberLiteral
	case f&checker.TypeFlagsString != 0:
		return KindString
	case f&checker.TypeFlagsStringLiteral != 0:
		return KindStringLiteral
	case f&checker.TypeFlagsTemplateLiteral != 0:
		return KindTemplateLiteral
	case f&checker.TypeFlagsBooleanLiteral != 0:
		return KindBooleanLiteral
	case f&checker.TypeFlagsBigInt != 0:
		return KindBigInt
	case f&checker.TypeFlagsBigIntLiteral != 0:
		return KindBigIntLiteral
	case f&checker.TypeFlagsESSymbolLike != 0:
		return KindSymbol
	case f&checker.TypeFlagsUnion != 0:
		return KindUnion
	case f&checker.TypeFlagsIntersection != 0:
		return KindIntersection
	case f&checker.TypeFlagsObject != 0:
		return KindObject
	case f&checker.TypeFlagsNonPrimitive != 0:
		return KindNonPrimitive
	case f&checker.TypeFlagsTypeParameter != 0:
		return KindTypeParameter
	}
	return KindOther
}
