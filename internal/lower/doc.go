// Package lower translates the TypeScript syntax tree, with information from
// the checker, into a Go syntax tree (go/ast) for package main: statements,
// expressions and functions (WSL-A-0002). Lower is the pipeline's lowering
// stage; it runs only on programs the subset validator (internal/subset)
// accepted, and treats anything else as an internal error (WSL9001) at the
// TypeScript position rather than guessing.
//
// Types come from internal/typemap (WSL-A-0003): a variable or parameter has
// the representation of its declared type, and each reference converts it to
// the type the checker has narrowed it to (Rule 0), such as x.Value() for a
// number | undefined known to be a number. Names come from internal/names,
// declared scope by scope in source order. Every generated statement and
// declaration records its TypeScript position (emit.Unit.Positions), from
// which the emitter writes line directives, so that stack traces and runtime
// traps name the TypeScript file and line.
//
// # The program
//
// Top-level function declarations become Go functions, exported ones with an
// upper-case name (sum becomes Sum). Top-level statements become the body of
// main, run by rt.Main. A top-level variable that a function uses (or that is
// exported, or used before its declaration) becomes a package-level Go
// variable, declared at package level and assigned where the TypeScript
// declaration is, so that the initializations run in source order; the
// others are local to main's body.
//
// # Hoisting
//
// A nested function declaration that is used before its end (called before
// the declaration, recursive, or used by another hoisted function) is hoisted
// as JavaScript hoists it: var f func(...) at the top of its block, then
// f = func(...) {...}, so that functions can call each other in any order.
// Others are defined in place (f := func(...) {...}). A variable used before
// its declaration ends (by a hoisted function, or by a closure defined
// earlier, or in its own initializer, as a recursive arrow function) is
// declared at the top of its block and assigned at its declaration.
//
// # Numbers
//
// JavaScript evaluates every operation on doubles; Go evaluates constant
// expressions exactly at compile time, rejects 1/0 and has no negative zero
// constant. Operations on constants stay Go constants only where the results
// agree; otherwise the left operand is wrapped in rt.Num, which makes the
// operation a run-time one (see num.go). Go may also fuse a product and a sum
// into a fused multiply-add, which JavaScript never does, so every product is
// rounded explicitly: float64(x * y). % is math.Mod and ** is rt.Pow.
//
// # Strings
//
// A string is a plain Go string holding UTF-8 (WSL-A-0004). String
// concatenation and template literals are one chain of Go '+', and s += y is
// Go's s += y; numbers convert with rt.NumberToString and booleans with
// rt.BoolToString. String literals are Go string literals of their UTF-8
// value: the subset rejects lone surrogates, which UTF-8 cannot hold.
//
// # Assignments as values
//
// Assignments, compound assignments, ++ and -- are statements in Go. Used as
// statements they lower to the Go statement; used as values they lower to an
// immediately invoked function literal that assigns and returns the value
// (see assign.go).
//
// # Order of evaluation
//
// JavaScript evaluates operands left to right. Go orders the calls of an
// expression, but may read a variable after a later call (gc does in
// x + f()). An operand that reads a variable outside a call, followed by an
// operand that may assign that variable (directly, or by calling a function
// that assigns variables of an enclosing function), is wrapped in rt.Num or
// rt.Val, an identity call that Go evaluates in order (see
// lowerer.operands).
//
// # Unused variables
//
// Go rejects a local variable that is never read; TypeScript allows it. A
// variable that the program never reads is used with _ = x after its
// declaration.
package lower
