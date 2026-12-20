package subset

import (
	"github.com/microsoft/TypeScript/tsc/internal/ast"

	"github.com/microsoft/TypeScript/tsc/weasel/internal/diag"
)

// stringMethods are the methods of strings that the subset supports, as
// callees (WSL-T-0024): those of WSL-A-0004's class 1, whose results are the
// same over UTF-8 as over UTF-16, and toString (WSL-T-0025).
var stringMethods = map[string]bool{
	"endsWith": true, "includes": true, "repeat": true, "replace": true, "replaceAll": true,
	"split": true, "startsWith": true, "toString": true, "trim": true, "trimEnd": true, "trimStart": true,
}

// stringMethodList names stringMethods in messages.
const stringMethodList = "endsWith, includes, repeat, replace, replaceAll, split, startsWith, toString, trim, trimEnd and trimStart"

// encodingMembers are the members of strings that depend on the encoding
// (WSL-A-0004, class 2): their argument or result counts UTF-16 code units.
// They are not available, with a message saying why (msgEncodingMember);
// length has its own (msgStringLength).
var encodingMembers = map[string]bool{
	"at": true, "charAt": true, "charCodeAt": true, "codePointAt": true, "indexOf": true,
	"lastIndexOf": true, "padEnd": true, "padStart": true, "search": true, "slice": true,
	"substr": true, "substring": true,
}

// Messages for the string operations that depend on the encoding, which
// are not available (WSL-A-0004, class 2): a JavaScript string counts UTF-16
// code units, a weasel-ts string is UTF-8.
const (
	msgStringLength   = "The string property 'length' is not available: weasel-ts strings are UTF-8 Go strings, and operations that depend on the encoding, such as a length in UTF-16 code units, are not available."
	msgStringIndex    = "Indexing a string is not available: weasel-ts strings are UTF-8 Go strings, and operations that depend on the encoding, such as reading a UTF-16 code unit, are not available."
	msgEncodingMember = "The string method '%s' is not available: weasel-ts strings are UTF-8 Go strings, and operations that depend on the encoding, such as a position in UTF-16 code units, are not available."
	msgPosition       = "The position argument of '%s' is not available: it counts UTF-16 code units, and weasel-ts strings are UTF-8 Go strings. Search the whole string, as in 's.%s(x)'."
	msgEmptySplit     = "'split' with an empty separator is not available: it splits the string into UTF-16 code units, and weasel-ts strings are UTF-8 Go strings, which cannot hold half of a character above U+FFFF. Iterate over the characters with 'for (const ch of s)' instead."
	msgEmptyReplace   = "'replaceAll' with an empty search string is not available: it inserts the replacement before every UTF-16 code unit, between the two halves of a character above U+FFFF too, and weasel-ts strings are UTF-8 Go strings, which cannot hold half of one."
)

// stringMember checks the member access n (s.member) on a string: the
// methods of stringMethods, as callees, are supported; length and the
// members of encodingMembers are not available; any other member is not
// supported yet.
func (v *validator) stringMember(n *ast.Node, member string) bool {
	switch {
	case member == "length":
		v.report(diag.UnsupportedLibrary, n, msgStringLength)
	case encodingMembers[member]:
		v.report(diag.UnsupportedLibrary, n, msgEncodingMember, member)
	case stringMethods[member] && isCallee(n):
		v.walk(n.Expression())
	case stringMethods[member]:
		v.report(diag.UnsupportedLibrary, n, "'%s' is supported only when called directly, as in 's.%s(…)'.", member, member)
	default:
		v.report(diag.UnsupportedLibrary, n, "The string property '%s' is not supported yet: the supported ones are the methods %s.", member, stringMethodList)
	}
	return false
}

// stringCall checks a call of the string method member (one of
// stringMethods), beyond what the checker has checked:
//
//   - no spread arguments;
//   - includes, startsWith and endsWith without their position argument,
//     which counts UTF-16 code units;
//   - split with a separator that is a string but not the empty string
//     literal, which splits into UTF-16 code units, and without a limit;
//   - replace and replaceAll with a string pattern and a string replacement,
//     not a replacement function, and replaceAll not with the empty string
//     literal as the pattern.
//
// An empty separator or pattern that is only known at run time is handled
// there: exactly where the result can be represented, with a trap where it
// cannot (rtsrc/rt/strmethods.go).
func (v *validator) stringCall(n *ast.Node, member string) bool {
	args := n.Arguments()
	for _, a := range args {
		if a.Kind == ast.KindSpreadElement {
			v.report(diag.UnsupportedLibrary, a, "A spread argument to '%s' is not supported yet.", member)
			return false
		}
	}
	switch member {
	case "includes", "startsWith", "endsWith":
		if len(args) > 1 {
			v.report(diag.UnsupportedLibrary, args[1], msgPosition, member, member)
			return false
		}
	case "split":
		if len(args) > 1 {
			v.report(diag.UnsupportedLibrary, args[1], "The 'limit' argument of 'split' is not supported yet: take the first elements of the result with 'slice' instead.")
			return false
		}
		if len(args) == 1 {
			if t := v.typeOf(args[0]); !v.isString(t) && !v.anyIn(t) {
				v.report(diag.UnsupportedLibrary, args[0], "A separator of type '%s' is not supported yet: 'split' takes a string.", v.str(t))
				return false
			}
			if v.isEmptyString(args[0]) {
				v.report(diag.UnsupportedLibrary, args[0], msgEmptySplit)
				return false
			}
		}
	case "replace", "replaceAll":
		if len(args) == 2 {
			if t := v.typeOf(args[0]); !v.isString(t) && !v.anyIn(t) {
				v.report(diag.UnsupportedLibrary, args[0], "A pattern of type '%s' is not supported yet: '%s' takes a string.", v.str(t), member)
				return false
			}
			if t := v.typeOf(args[1]); !v.isString(t) && !v.anyIn(t) {
				v.report(diag.UnsupportedLibrary, args[1], "A replacement of type '%s' is not supported yet: '%s' takes a replacement string, not a function.", v.str(t), member)
				return false
			}
			if member == "replaceAll" && v.isEmptyString(args[0]) {
				v.report(diag.UnsupportedLibrary, args[0], msgEmptyReplace)
				return false
			}
		}
	}
	return true
}

// isEmptyString reports whether the expression e is known to be the empty
// string: its type is the literal type "".
func (v *validator) isEmptyString(e *ast.Node) bool {
	return v.str(v.typeOf(e)) == `""`
}
