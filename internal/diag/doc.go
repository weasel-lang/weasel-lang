// Package diag defines weasel-ts's Diagnostic type, the registry of WSLnnnn
// diagnostic codes, and the formatter that prints diagnostics in tsc's style,
// file(line,col): error WSLnnnn: message.
//
// Diagnostics from the TypeScript compiler keep their own codes ("TS2322")
// and messages. Diagnostics that weasel-ts adds use codes of the form
// WSLnnnn, every one of which is declared in this package (see codes.go), so
// that the full set is visible in one place and no number is used twice.
//
// WSL code numbering:
//
//	WSL1xxx  project and program level: compiler options, the set of source
//	         files, loading the tsconfig.json
//	WSL2xxx  subset: constructs and types outside the supported subset
//	         (package subset, and package typemap for types: WSL2001)
//	WSL9xxx  internal errors: a bug in weasel-ts, not in the user's program
//
// Codes are never renumbered or reused once released; a retired code stays
// reserved.
package diag
