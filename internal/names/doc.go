// Package names maps TypeScript identifiers to Go identifiers: capitalisation
// of exported names, escaping of Go keywords and predeclared identifiers, and
// resolution of collisions (WSL-A-0002, "Name mapping").
//
// The rules, applied by Base to one name:
//
//  1. Characters. TypeScript identifiers may hold characters that Go
//     identifiers may not, such as '$', the joiners U+200C and U+200D,
//     combining marks and letter numbers. Each such rune becomes _xHH_, with
//     HH its code point in lower-case hex: $el → _x24_el. Letters (including
//     non-ASCII letters, which Go allows), digits after the first rune, and
//     '_' are kept.
//  2. Exports. An exported top-level declaration gets an upper-case first
//     letter, so that it is exported in Go too: sum → Sum, über → Über. If
//     the first rune has no upper case, the name is prefixed with X:
//     _id → X_id, $x → X_x24_x, 日本 → X日本. Other names keep their spelling,
//     whatever their case.
//  3. Reserved names. A name that is not exported and is a Go keyword (func,
//     type, range, …), a predeclared identifier (len, string, int, nil, any,
//     …), or a name that generated code relies on (rt, the runtime package;
//     main; init; and the blank identifier _) gets the suffix _:
//     len → len_, rt → rt_, _ → __. (Exported names start with an upper-case
//     letter and so are never reserved.)
//
// Collisions are resolved per scope by Scope.Declare: when the name from Base
// is already taken (sum and Sum both declared, or len and len_), the later
// declaration gets the suffix _2, _3, … (2, 3, … after a trailing _):
// Sum, Sum_2. A name is also taken in a nested scope when an enclosing scope
// gives it to a different TypeScript name, since the nested declaration would
// otherwise hide it from references to that name; shadowing the same
// TypeScript name is fine, as TypeScript shadows it too. Scope.Fresh and
// Scope.Reserve take names for the compiler's own temporaries and imports.
//
// The result depends only on the order of the calls, never on map iteration
// order, and is always a valid Go identifier (go/token.IsIdentifier) that is
// neither blank nor predeclared. Callers declare the names of a scope in
// source order, all of them before those of its nested scopes.
package names
