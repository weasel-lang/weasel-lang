// Package lower translates the TypeScript syntax tree, with information from
// the checker, into a Go syntax tree (go/ast): statements, expressions and
// functions. Top-level declarations become package-level Go declarations, and
// top-level statements become the body of main.
package lower
