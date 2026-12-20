// Command weasel compiles a subset of TypeScript 7.1 to Go and builds a
// native executable from it.
//
// Planned subcommands:
//
//	weasel check  type-check a program and validate it against the supported subset
//	weasel build  compile a program to a native executable
//	weasel run    build a program and run it
//
// None of the subcommands is implemented yet; this is the repository scaffold.
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "weasel: not implemented yet (planned subcommands: check, build, run)")
	os.Exit(2)
}
