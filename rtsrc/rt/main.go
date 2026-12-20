package rt

import (
	"bufio"
	"fmt"
	"io"
	"os"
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
}

func (t *Trap) Error() string { return t.Msg }

// Trapf raises a trap: it panics with a *Trap whose message is formatted by
// fmt.Sprintf. Format numbers with NumberToString, not with a fmt verb, so
// that they read as in JavaScript.
func Trapf(format string, args ...any) {
	panic(&Trap{Msg: fmt.Sprintf(format, args...)})
}

// Main runs the program body, the top-level statements of the TypeScript
// program, and exits. When the body returns, Main flushes the output and exits
// with code 0. When the body traps, Main flushes standard output, writes
// "weasel: runtime error: <message>" to standard error and exits with
// TrapExitCode. Any other panic is a bug in the compiler or the runtime: Main
// flushes the output and lets the panic go on, so Go prints it with its stack
// and exits with code 2.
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
		if t, ok := r.(*Trap); ok {
			stdio.flush()
			stdio.writeLine(stdio.err, "weasel: runtime error: "+t.Msg)
			stdio.flush()
			code = TrapExitCode
			return
		}
		stdio.flush()
		panic(r)
	}()
	body()
	stdio.flush()
	return 0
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
