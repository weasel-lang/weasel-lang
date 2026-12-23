package rt

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"unicode/utf8"
)

// TrapExitCode is the exit code of a program stopped by a trap (EX_SOFTWARE
// in BSD's sysexits.h).
const TrapExitCode = 70

// Trap is a runtime error that stops the program: an operation the supported
// subset of TypeScript leaves undefined, such as an array write that would
// make a sparse array. Code raises one with Trapf; Main catches it, reports
// it and exits with TrapExitCode.
//
// A trap is a program error, not a JavaScript exception: it cannot be caught
// by the program, and Node.js may well continue where the native program
// traps.
type Trap struct {
	Msg string
	// Pos is where the program trapped, as file:line, or "" if unknown:
	// the innermost caller outside package rt. In a generated program the
	// //line directives make that the TypeScript file and line.
	Pos string
}

func (t *Trap) Error() string { return t.Msg }

// Trapf raises a trap: it panics with a *Trap whose message is formatted by
// fmt.Sprintf and whose position is the innermost caller outside package rt
// (see Trap.Pos). Format numbers with NumberToString, not with a fmt verb, so
// that they read as in JavaScript.
func Trapf(format string, args ...any) {
	panic(&Trap{Msg: fmt.Sprintf(format, args...), Pos: callerPos()})
}

// TDZ returns v, the value read from or stored to the variable name, if the
// variable is initialized (init), and traps otherwise. JavaScript throws a
// ReferenceError for an access to a let or const variable before its
// declaration has run (in its temporal dead zone). Generated code checks
// only the accesses that the TypeScript checker does not rule out: those
// to a variable declared in one clause of a switch from another clause,
// which the switch can start at, and those to a class from a function, which
// may run before the class declaration has run. The call is inlined.
func TDZ[T any](v T, init bool, name string) T {
	if !init {
		Trapf("ReferenceError: Cannot access '%s' before initialization", name)
	}
	return v
}

// CheckTDZ is TDZ without a value: it traps unless init is true. It checks
// an assignment to a class's static field before the value is evaluated.
func CheckTDZ(init bool, name string) {
	if !init {
		Trapf("ReferenceError: Cannot access '%s' before initialization", name)
	}
}

// rtPrefix is the prefix of the qualified names of package rt's functions,
// as runtime.Frame reports them: "weaselgen/rt." in a generated program.
var rtPrefix = reflect.TypeFor[Trap]().PkgPath() + "."

// callerPos returns the position of the innermost frame on the stack that is
// not in package rt or the Go runtime, as file:line with the file relative to
// the working directory if it is inside it. The search stops at the program
// body that Main runs: a trap in the runtime's own code has no position.
func callerPos() string {
	var pcs [64]uintptr
	frames := runtime.CallersFrames(pcs[:runtime.Callers(3, pcs[:])])
	for {
		f, more := frames.Next()
		switch {
		case f.Function == rtPrefix+"run":
			return ""
		case f.File != "" && !strings.HasPrefix(f.Function, rtPrefix) && !strings.HasPrefix(f.Function, "runtime."):
			return fmt.Sprintf("%s:%d", relativePath(f.File), f.Line)
		}
		if !more {
			return ""
		}
	}
}

// relativePath returns path relative to the working directory if it is
// inside it (also when the working directory is reached through a symbolic
// link), else path.
func relativePath(path string) string {
	wd, err := os.Getwd()
	if err != nil {
		return path
	}
	dirs := []string{wd}
	if resolved, err := filepath.EvalSymlinks(wd); err == nil && resolved != wd {
		dirs = append(dirs, resolved)
	}
	for _, dir := range dirs {
		if rel, err := filepath.Rel(dir, path); err == nil && filepath.IsLocal(rel) {
			return rel
		}
	}
	return path
}

// UncaughtExitCode is the exit code of a program stopped by an uncaught
// exception, as on Node.js.
const UncaughtExitCode = 1

// Main runs the program body, the top-level statements of the TypeScript
// program, and exits. When the body returns, Main flushes the output and exits
// with code 0. When the body traps, Main flushes standard output, writes
// "weasel: runtime error: <message>" to standard error, followed by a line
// "    at <file>:<line>" if the trap's position is known, and exits with
// TrapExitCode. When the body throws an error that nothing catches, Main
// reports it the same way, with the first line "Uncaught <name>: <message>"
// (only "Uncaught <name>" when the message is empty, as Node.js prints
// "<name>" then), and exits with UncaughtExitCode; for an object of a
// subclass of Error, the line and the properties that follow the position
// are those of Node.js's report (see uncaughtReport). Any other panic is a bug in
// the compiler or the runtime: Main flushes the output and lets the panic go
// on, so Go prints it with its stack and exits with code 2.
func Main(body func()) {
	os.Exit(run(body))
}

// run is Main without the exit: it returns the exit code.
func run(body func()) (code int) {
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		switch r := r.(type) {
		case *Trap:
			report("weasel: runtime error: "+r.Msg, r.Pos)
			code = TrapExitCode
			return
		case *Thrown:
			if e := asError(r.Value); e != nil {
				report("Uncaught "+uncaughtReport(e, r.Value, r.Pos), "")
				code = UncaughtExitCode
				return
			}
		}
		stdio.flush()
		panic(r)
	}()
	body()
	stdio.flush()
	return 0
}

// report flushes standard output, then writes msg to standard error,
// followed by a line "    at <pos>" if pos is not "", and flushes it.
func report(msg, pos string) {
	stdio.flush()
	if pos != "" {
		msg += "\n    at " + pos
	}
	stdio.writeLine(stdio.err, msg)
	stdio.flush()
}

// output holds the buffered standard output and standard error.
//
// Each stream keeps the order of its own writes. When a write goes to the
// other stream than the write before it, the other stream is flushed first,
// so where both streams reach the same terminal or file, lines still appear
// in the order the program wrote them.
type output struct {
	mu   sync.Mutex
	out  *bufio.Writer
	err  *bufio.Writer
	last *bufio.Writer // the stream written last, or nil
	buf  []byte        // scratch space for writeLine
}

// outputBufferSize is the size of each stream's buffer.
const outputBufferSize = 64 << 10

func newOutput(stdout, stderr io.Writer) *output {
	return &output{
		out: bufio.NewWriterSize(stdout, outputBufferSize),
		err: bufio.NewWriterSize(stderr, outputBufferSize),
	}
}

// stdio is the process's standard output and standard error.
var stdio = newOutput(os.Stdout, os.Stderr)

// writeLine writes s, encoded as UTF-8 as Node.js encodes it, and a newline
// to w, one of o.out and o.err. Write errors are ignored, as console.log
// ignores them.
func (o *output) writeLine(w *bufio.Writer, s string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.last != w && o.last != nil {
		o.last.Flush()
	}
	o.last = w
	if utf8.ValidString(s) {
		w.WriteString(s)
	} else {
		o.buf = appendUTF8(o.buf[:0], s)
		w.Write(o.buf)
		if cap(o.buf) > outputBufferSize {
			o.buf = nil
		}
	}
	w.WriteByte('\n')
}

// flush writes out everything buffered in both streams.
func (o *output) flush() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.out.Flush()
	o.err.Flush()
}

// Unreachable traps: generated code calls it where it reads a value of
// type never (a variable narrowed to never, as in the default clause of a
// switch that handles every member of a union), which the TypeScript
// checker proves no program run reaches. The checker keeps a narrowing across
// a call that undoes it (see stale.go), so a run may still get here, also at
// the end of a function whose switch handles every member.
func Unreachable() {
	Trapf("reached code that the type checker proves unreachable (a value of type never)")
}

// Never is the Go type of a parameter of type never (as in
// function assertNever(x: never): never), which no call passes a value to.
type Never struct{}
