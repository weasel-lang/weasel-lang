package rt

import "fmt"

// errorKind says which built-in constructor created an Error.
type errorKind uint8

const (
	kindError errorKind = iota
	kindTypeError
	kindRangeError
)

// Error is a JavaScript Error, TypeError or RangeError: a TypeScript value of
// one of these types is an *Error. Generated code reads Name and Message,
// which the subset does not let the program write.
//
// A later subclass of Error, written in TypeScript, will embed Error; the
// InstanceOf checks already accept such a type.
type Error struct {
	// Name is the error's name, "Error", "TypeError" or "RangeError" for
	// the built-in constructors.
	Name string
	// Message is the error's message, "" when none was given.
	Message string

	kind errorKind
}

// NewError returns new Error(message), or new Error() when message is left
// out: the message is then the empty string, as in JavaScript. Generated code
// passes at most one message.
func NewError(message ...string) *Error {
	return newError(kindError, "Error", message)
}

// NewTypeError returns new TypeError(message), or new TypeError() when
// message is left out (see NewError).
func NewTypeError(message ...string) *Error {
	return newError(kindTypeError, "TypeError", message)
}

// NewRangeError returns new RangeError(message), or new RangeError() when
// message is left out (see NewError).
func NewRangeError(message ...string) *Error {
	return newError(kindRangeError, "RangeError", message)
}

func newError(kind errorKind, name string, message []string) *Error {
	e := &Error{Name: name, kind: kind}
	if len(message) > 0 {
		e.Message = message[0]
	}
	return e
}

// String returns the error as Error.prototype.toString formats it: the name
// and the message separated by ": ", or only one of them when the other is
// empty.
func (e *Error) String() string {
	switch {
	case e.Message == "":
		return e.Name
	case e.Name == "":
		return e.Message
	}
	return e.Name + ": " + e.Message
}

// errorValue is implemented by *Error and by every type that embeds Error.
type errorValue interface {
	errorBase() *Error
}

func (e *Error) errorBase() *Error { return e }

// asError returns the Error in v, or nil if v holds no error (nil included).
func asError(v any) *Error {
	if e, ok := v.(errorValue); ok {
		return e.errorBase()
	}
	return nil
}

// AsError returns the Error that v holds: an *Error, or a value of a type
// that embeds Error. It is the conversion of a caught value (Go any) that
// InstanceOfError, InstanceOfTypeError or InstanceOfRangeError has accepted
// to the *Error that its narrowed type is represented by; unlike the type
// assertion v.(*Error), it also accepts a later subclass of Error, which
// embeds it. It panics if v holds no error, which the narrowing rules out.
func AsError(v any) *Error {
	if e := asError(v); e != nil {
		return e
	}
	panic(fmt.Sprintf("rt.AsError: %T is not an error", v))
}

// InstanceOfError reports whether v instanceof Error: whether v holds an
// Error, TypeError or RangeError. It is false for nil and for every value
// that is not an error.
func InstanceOfError(v any) bool { return asError(v) != nil }

// InstanceOfTypeError reports whether v instanceof TypeError (see
// InstanceOfError).
func InstanceOfTypeError(v any) bool {
	e := asError(v)
	return e != nil && e.kind == kindTypeError
}

// InstanceOfRangeError reports whether v instanceof RangeError (see
// InstanceOfError).
func InstanceOfRangeError(v any) bool {
	e := asError(v)
	return e != nil && e.kind == kindRangeError
}

// Thrown is a JavaScript exception on its way up the stack: Throw panics
// with a *Thrown, and Try recovers it. A recovered panic value is an
// exception exactly when it is a *Thrown; anything else, a *Trap or a Go
// runtime error, is a program error that no catch clause sees.
type Thrown struct {
	// Value is the thrown value, as Go any: in the current subset an
	// *Error.
	Value any
	// Pos is where the value was thrown, as file:line, or "" if unknown;
	// see Trap.Pos.
	Pos string
}

// Error returns the line that Main reports for an uncaught exception, so
// that a Go panic with a *Thrown, should one ever escape Main, still says
// what was thrown.
func (t *Thrown) Error() string {
	if e := asError(t.Value); e != nil {
		return "Uncaught " + e.String()
	}
	return fmt.Sprintf("Uncaught %v", t.Value)
}

// Throw is the statement throw v: it panics with a *Thrown holding v and the
// position of the innermost caller outside package rt, found as a trap finds
// its position (see Trap.Pos).
//
// Go does not know that Throw never returns: where Go requires a
// terminating statement after it, generated code must supply one.
func Throw(v any) {
	panic(&Thrown{Value: v, Pos: callerPos()})
}

// Completion is how the try and catch blocks of a try statement ended, for
// TryC. Normal, the zero value, is the end of the block; generated code
// numbers the other ways out itself (a return, a break or continue to a
// given statement) and acts on them after TryC returns.
type Completion int

// Normal is the completion of a block that ran to its end.
const Normal Completion = 0

// Try runs the statement try { body } catch (e) { catch(e) } finally {
// finally() }. Either catch or finally may be nil, for a statement without
// that clause.
//
//   - An exception (a *Thrown panic) from body is recovered, and its value
//     passed to catch. Without catch, it goes on after finally has run.
//   - Any other panic, a trap or a Go runtime error, passes through: catch
//     does not see it, finally runs, and the panic goes on.
//   - An exception thrown by catch goes on after finally has run.
//   - An exception thrown by finally replaces the pending exception, if any,
//     as in JavaScript. A pending trap or Go runtime error is never
//     replaced: whatever finally panics with is then dropped, and the
//     original panic goes on, so that a program error is not lost to a
//     catch further up.
//
// The panics stay on the stack of the goroutine that runs Try, so Try works
// on any goroutine.
func Try(body func(), catch func(any), finally func()) {
	if finally != nil {
		defer runFinally(finally)
	}
	if catch == nil {
		body()
		return
	}
	if v, thrown := catchThrown(body); thrown {
		catch(v)
	}
}

// TryC is Try for try and catch blocks that can leave the statement early,
// with a return, break or continue: body and catch return how they ended,
// and TryC returns the completion of the whole statement, which is that of
// catch when it ran and that of body otherwise. finally cannot leave the
// statement (the subset rejects that), so when it completes, the completion
// stands. Exceptions, traps and finally behave as in Try.
func TryC(body func() Completion, catch func(any) Completion, finally func()) Completion {
	if finally != nil {
		defer runFinally(finally)
	}
	if catch == nil {
		return body()
	}
	c, v, thrown := catchThrownC(body)
	if thrown {
		return catch(v)
	}
	return c
}

// catchThrown runs body and recovers an exception that it throws: it returns
// the thrown value and true then. Any other panic goes on.
func catchThrown(body func()) (value any, thrown bool) {
	defer func() {
		if r := recover(); r != nil {
			value, thrown = caught(r)
		}
	}()
	body()
	return nil, false
}

// catchThrownC is catchThrown for a body that returns a Completion.
func catchThrownC(body func() Completion) (c Completion, value any, thrown bool) {
	defer func() {
		if r := recover(); r != nil {
			value, thrown = caught(r)
		}
	}()
	return body(), nil, false
}

// caught returns the thrown value and true if r, a value recovered from a
// panic, is an exception (a *Thrown). Otherwise it panics with r again, to
// let a trap or a Go runtime error go on. Call it from the deferred function
// that recovered r: on the goroutine that panicked, so that the Go stack
// trace of a runtime error still shows where it happened.
func caught(r any) (value any, thrown bool) {
	if t, ok := r.(*Thrown); ok {
		return t.Value, true
	}
	panic(r)
}

// runFinally is deferred by Try and TryC to run finally on every path out of
// the statement. It recovers the pending panic, if any, runs finally and
// panics again with the same value; see Try for which panic wins when
// finally panics too.
func runFinally(finally func()) {
	r := recover()
	switch r.(type) {
	case nil:
		finally()
		return
	case *Thrown:
		finally()
	default:
		func() {
			defer func() { recover() }()
			finally()
		}()
	}
	panic(r)
}
