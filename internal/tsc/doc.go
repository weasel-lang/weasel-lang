// Package tsc is weasel-ts's adapter to the TypeScript 7.1 compiler
// (module github.com/microsoft/TypeScript/tsc), which it calls in-process.
//
// It loads a program from a tsconfig.json with the bundled lib files, checks
// the compiler options the subset requires, reports tsc's own syntactic,
// semantic and global diagnostics, and answers checker queries (types,
// symbols and signatures at a node).
//
// Dependency boundary: this is the only package that may import tsc's
// checker, compiler, options, filesystem and lib packages. Packages subset
// and lower may also import tsc/internal/ast (and scanner, for positions)
// because they walk the syntax tree. Types, symbols and signatures reach
// every other package only as wrapper types defined here.
package tsc
