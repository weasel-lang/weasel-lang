// Package emit writes the generated Go module (go.mod, the generated
// main.go, and a copy of the runtime package rt taken from package rtsrc),
// formats it with go/format, type-checks it with go/types as a self-check,
// and invokes go build to produce the native executable.
package emit
