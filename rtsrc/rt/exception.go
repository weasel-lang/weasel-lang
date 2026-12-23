package rt

import (
	"fmt"
	"strings"
)

// errorKind says which built-in constructor created an Error.
type errorKind uint8

const (
	kindError errorKind = iota
	kindTypeError
	kindRangeError
	// kindReferenceError is that of the errors that TDZ throws: the program
	// cannot name ReferenceError, only catch one.
	kindReferenceError
)

// Error is a JavaScript Error, TypeError or RangeError: a TypeScript value of
// one of these types is an *Error; so is the ReferenceError that TDZ throws.
// Generated code reads Name and Message;
// the subset lets the program write only the name, in the constructor of a
// subclass (this.name = "NotFound").
//
// A subclass of Error, TypeError or RangeError that the program declares
// (WSL-T-0036) embeds Error in the struct of the root of its hierarchy:
// type NotFound struct { rt.Error; … }. Its constructor binds the Error to
// the object (BindError) and initializes it where the TypeScript
// constructor calls super(message) (InitError, InitTypeError,
// InitRangeError). A value of type Error that holds an object of a subclass
// is a pointer to the Error inside it, from which Self returns the object;
// Throw throws the object, so that a catch clause sees it as its own class,
// and the InstanceOf checks accept it, as embedding promotes errorBase.
type Error struct {
	// Name is the error's name, "Error", "TypeError" or "RangeError" for
	// the built-in constructors and the subclasses that do not assign it.
	Name string
	// Message is the error's message, "" when none was given.
	Message string

	kind errorKind
	// self is the object of a subclass that embeds the Error, or nil for
	// an error of a built-in constructor; class is the name of the
	// object's class, as its constructor's name.
	self  any
	class string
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
	e := &Error{}
	e.init(kind, name, message)
	return e
}

// init sets the kind, the name and the message of e, as the constructor
// Error, TypeError or RangeError does.
func (e *Error) init(kind errorKind, name string, message []string) {
	e.kind, e.Name, e.Message = kind, name, ""
	if len(message) > 0 {
		e.Message = message[0]
	}
}

// InitError initializes e, the Error embedded in an object of a subclass of
// Error, as super(message) does in the subclass's constructor: the name is
// "Error", the name its prototype gives, and the message as for NewError.
func InitError(e *Error, message ...string) { e.init(kindError, "Error", message) }

// InitTypeError is InitError for a subclass of TypeError.
func InitTypeError(e *Error, message ...string) { e.init(kindTypeError, "TypeError", message) }

// InitRangeError is InitError for a subclass of RangeError.
func InitRangeError(e *Error, message ...string) { e.init(kindRangeError, "RangeError", message) }

// BindError binds e, the Error embedded in self, a new object of a subclass
// of Error whose class is named class, to the object: Self returns self, and
// an uncaught report names the class (see Main).
func BindError(e *Error, self any, class string) {
	e.self, e.class = self, class
}

// Self returns the object that holds e: the object of a subclass that e is
// embedded in (see BindError), else e itself, or nil if e is nil. Generated
// code converts it to a subclass with the subclass's cast function, which
// gives nil for an object of another class.
func (e *Error) Self() any {
	switch {
	case e == nil:
		return nil
	case e.self != nil:
		return e.self
	}
	return e
}

// constructorName returns the name of the constructor of e's object: its
// class, or the built-in constructor that created it.
func (e *Error) constructorName() string {
	if e.class != "" {
		return e.class
	}
	switch e.kind {
	case kindTypeError:
		return "TypeError"
	case kindRangeError:
		return "RangeError"
	case kindReferenceError:
		return "ReferenceError"
	}
	return "Error"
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
// assertion v.(*Error), it also accepts an object of a subclass of Error,
// which embeds it, and returns the Error inside it. It panics if v holds no
// error, which the narrowing rules out.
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
// its position (see Trap.Pos). An *Error that an object of a subclass
// embeds is thrown as that object (see Error.Self), which is what a catch
// clause receives.
//
// Go does not know that Throw never returns: where Go requires a
// terminating statement after it, generated code must supply one.
func Throw(v any) {
	if e, ok := v.(*Error); ok && e != nil && e.self != nil {
		v = e.self
	}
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

// uncaughtDepth is the depth to which Node.js's report of an uncaught
// exception shows the error's properties: util.inspect's, with depth
// max(inspect.defaultOptions.depth, 5) (fatalExceptionStackEnhancers in
// Node.js 26's lib/internal/errors.js).
const uncaughtDepth = 5

// uncaughtReport returns the report of the uncaught error e, thrown as v
// (the object of a subclass that embeds e, or e) at pos, as Node.js prints
// it with util.inspect, after its source excerpt, minus its stack frames:
//
//	<name>: <message>          the error's header (see improveStack)
//	    at <pos>               in place of the stack frames
//
// followed, for an object of a subclass that has fields (its own
// enumerable properties), by the properties in braces, one per line, as
// util.inspect's formatRaw lays out an error's properties (the stack holds
// line breaks, so they never share its line):
//
//	    at <pos> {
//	  code: 404
//	}
//
// The name, which an assignment this.name = … makes an own property, is
// never among them: util.inspect leaves out a name that the stack shows,
// and the stack always shows it. A subclass whose objects the program
// cannot print (a field holds a function or an error, or an object or
// array that does) has no table of its properties, and its report ends
// with the position: a difference from Node.js, which prints them, an error
// with its stack trace. So the error itself is never met again inside its
// properties, which would print it as [Circular *1] and the header as
// <ref *1> ….
func uncaughtReport(e *Error, v any, pos string) string {
	base := improveStack(e.String(), e.constructorName(), e.Name)
	if pos != "" {
		base += "\n    at " + pos
	}
	var o jsObject
	switch x := v.(type) {
	case Object:
		t := x.JSObject()
		if t == nil {
			return base
		}
		o = jsObject{o: x, t: t}
	default:
		return base
	}
	props := o.props()
	if len(props) == 0 {
		return base
	}
	c := inspector{depth: uncaughtDepth, seen: []any{o.o}, currentDepth: 1}
	output := make([]string, len(props))
	for i, p := range props {
		var s string
		if _, ok := p.value.(UndefinedType); ok {
			s = "undefined"
		} else {
			c.indentation += 2
			s = c.value(p.value, 1)
			c.indentation -= 2
		}
		output[i] = inspectKey(p.name) + ": " + s
	}
	return base + " {\n  " + strings.Join(output, ",\n  ") + "\n}"
}

// improveStack returns the header of an error's stack, stack (the error as
// Error.prototype.toString formats it, with the name it has when the stack
// is first read), as util.inspect shows it (improveStack in Node.js 26's
// lib/internal/util/inspect.js): a name that ends in "Error" and is not the
// name of the error's constructor gets the constructor's name before it,
// as "NotFound [Error]: gone", or in its place where the constructor's name
// contains it, as "NotFoundError: gone" for a class NotFoundError whose
// name is "Error". Any other name, such as one that a subclass assigns
// ("NotFound: gone"), is shown as it is.
func improveStack(stack, constructor, name string) string {
	n := len(name)
	if !strings.HasSuffix(name, "Error") || !strings.HasPrefix(stack, name) ||
		len(stack) != n && stack[n] != ':' && stack[n] != '\n' || name == constructor {
		return stack
	}
	if strings.Contains(constructor, name) {
		return constructor + stack[n:]
	}
	return constructor + " [" + name + "]" + stack[n:]
}
