// Package benchgo holds nothing itself: its subdirectories are the
// hand-written Go versions of the benchmark programs in ../ts, one main
// package each, that the benchmark runner (../run) compares weasel's output
// with. They are what a Go programmer would write for the same algorithm,
// with every TypeScript number kept as a float64 so that they compute
// exactly what the TypeScript does and print the same bytes.
package benchgo
