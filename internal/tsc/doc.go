// Package tsc is weasel-ts's adapter to the TypeScript 7.1 compiler
// (module github.com/microsoft/TypeScript/tsc), which it calls in-process.
//
// Load reads a tsconfig.json, builds the program with the bundled lib files,
// and reports tsc's own config, syntactic, options, global and semantic
// diagnostics exactly as stock tsc prints them (see the golden tests). It also
// enforces the subset's project rules: strict, noUncheckedIndexedAccess and
// exactOptionalPropertyTypes must be true (WSL1001), and the program must have
// a single source file (WSL1002).
//
// Program.Checker answers checker queries: the type, symbol and signature at
// a node, return types, contextual types, arrays and their element types, type
// arguments, union members, call and construct signatures, properties and
// index signatures, the declared type of an interface or type alias, a
// property's type without exactOptionalPropertyTypes' "missing" undefined,
// the variable a shorthand property reads, a type without null and
// undefined, a TypeKind classification, and type- and signature-to-string;
// for classes, the members of a class declaration in JavaScript's
// definition order (ClassMembers), the this type and its constraint, the
// parameter symbol of a parameter property (DeclarationSymbol), and whether
// the program's class fields have define semantics
// (Program.UseDefineForClassFields).
// TypeAtLocation leaves out the "optional marker" undefined that tsc gives
// the links inside an optional chain (a?.b in a?.b.c), which are only
// evaluated where the chain goes on. Types, symbols and signatures are the wrapper types
// Type, Symbol and Signature, so no other package depends on tsc's checker.
//
// PositionOf gives the Position (file, line, UTF-16 column) at which to report
// a diagnostic on a node, and Program.Identifiers finds identifier nodes by
// name, for packages and tests that may not walk the syntax tree.
//
// Dependency boundary: this is the only package that may import tsc's
// checker, compiler, options, filesystem and lib packages. Packages subset
// and lower may also import tsc/internal/ast (and scanner, for positions)
// because they walk the syntax tree; Program.UserFiles therefore returns
// *ast.SourceFile and the queries take *ast.Node. TestDependencyBoundary
// enforces this with go list.
package tsc
