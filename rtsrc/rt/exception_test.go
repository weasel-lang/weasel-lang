package rt

import (
	"errors"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestNewError(t *testing.T) {
	for _, c := range []struct {
		err           *Error
		name, message string
		str           string
	}{
		{NewError("boom"), "Error", "boom", "Error: boom"},
		{NewError(), "Error", "", "Error"},
		{NewTypeError("bad type"), "TypeError", "bad type", "TypeError: bad type"},
		{NewTypeError(""), "TypeError", "", "TypeError"},
		{NewRangeError("x"), "RangeError", "x", "RangeError: x"},
		{NewRangeError(), "RangeError", "", "RangeError"},
		{&Error{Message: "only a message"}, "", "only a message", "only a message"},
	} {
		if c.err.Name != c.name || c.err.Message != c.message || c.err.String() != c.str {
			t.Errorf("got name %q, message %q, String() %q; want %q, %q, %q",
				c.err.Name, c.err.Message, c.err.String(), c.name, c.message, c.str)
		}
	}
}

// subError stands for a TypeScript subclass of TypeError, which embeds
// Error.
type subError struct {
	Error
	extra int
}

// newSubError constructs a subError as generated code does: bound to the
// object, then initialized as super(message) does.
func newSubError(message ...string) *subError {
	s := &subError{}
	BindError(&s.Error, s, "SubError")
	InitTypeError(&s.Error, message...)
	return s
}

// subErrorObject is a subclass of Error with a field, which describes itself
// to the runtime as generated code does for a class whose objects can be
// printed.
type subErrorObject struct {
	Error
	code float64
	tags *Array[string]
}

var subErrorObjectType = ObjectType{Name: "NotFound", Props: []Prop{{Name: "code"}, {Name: "tags"}, {Name: "secret", Hidden: true}}}

func (o *subErrorObject) JSObject() *ObjectType {
	if o == nil {
		return nil
	}
	return &subErrorObjectType
}

func (o *subErrorObject) JSProp(i int) any {
	switch i {
	case 0:
		return o.code
	case 1:
		return o.tags
	}
	return "secret"
}

func TestErrorSubclass(t *testing.T) {
	s := newSubError("bad")
	if s.Name != "TypeError" || s.Message != "bad" || s.String() != "TypeError: bad" {
		t.Errorf("subclass: name %q, message %q, String() %q", s.Name, s.Message, s.String())
	}
	if got := s.Error.Self(); got != any(s) {
		t.Errorf("Self() = %v, want the object", got)
	}
	if got := NewError("e"); got.Self() != any(got) {
		t.Errorf("Self() of a built-in error = %v, want the error", got.Self())
	}
	var nilErr *Error
	if got := nilErr.Self(); got != nil {
		t.Errorf("Self() of nil = %v, want nil", got)
	}
	if !InstanceOfTypeError(s) || InstanceOfRangeError(s) || AsError(s) != &s.Error {
		t.Errorf("subclass of TypeError: InstanceOfTypeError %v, InstanceOfRangeError %v", InstanceOfTypeError(s), InstanceOfRangeError(s))
	}
	empty := newSubError()
	if empty.Message != "" || empty.String() != "TypeError" {
		t.Errorf("subclass without a message: %q", empty.String())
	}
	// Throwing the embedded Error throws the object.
	r := recovered(func() { Throw(&s.Error) })
	if th, ok := r.(*Thrown); !ok || th.Value != any(s) {
		t.Errorf("Throw(&s.Error) panicked with %#v, want a *Thrown holding the object", r)
	}
	e := NewRangeError("r")
	if th, ok := recovered(func() { Throw(e) }).(*Thrown); !ok || th.Value != any(e) {
		t.Errorf("Throw of a built-in error did not throw it as it is")
	}
}

func TestImproveStack(t *testing.T) {
	for _, c := range []struct{ stack, constructor, name, want string }{
		{"Error: gone", "NotFound", "Error", "NotFound [Error]: gone"},
		{"Error", "NotFound", "Error", "NotFound [Error]"},
		{"Error: a\nb", "NotFound", "Error", "NotFound [Error]: a\nb"},
		{"TypeError: t", "Leaf", "TypeError", "Leaf [TypeError]: t"},
		{"Error: m", "NotFoundError", "Error", "NotFoundError: m"},
		{"TypeError", "StrictTypeError", "TypeError", "StrictTypeError"},
		{"XError: m", "A", "XError", "A [XError]: m"},
		{"AError: m", "A", "AError", "A [AError]: m"},
		{"NotFound: gone", "Gone", "NotFound", "NotFound: gone"},
		{"m", "A", "", "m"},
		{"", "A", "", ""},
		{"Error: m", "Error", "Error", "Error: m"},
		{"RangeError: r", "RangeError", "RangeError", "RangeError: r"},
		{"MyErrorish: m", "A", "MyError", "MyErrorish: m"},
	} {
		if got := improveStack(c.stack, c.constructor, c.name); got != c.want {
			t.Errorf("improveStack(%q, %q, %q) = %q, want %q", c.stack, c.constructor, c.name, got, c.want)
		}
	}
}

func TestUncaughtReport(t *testing.T) {
	plain := newSubError("")
	named := newSubError("x")
	named.Name = "Custom"
	obj := &subErrorObject{code: 404, tags: NewArray("a", "b")}
	BindError(&obj.Error, obj, "NotFound")
	InitError(&obj.Error, "gone")
	for _, c := range []struct {
		desc string
		v    any
		pos  string
		want string
	}{
		{"built-in", NewTypeError("t"), "main.wsl.ts:3", "TypeError: t\n    at main.wsl.ts:3"},
		{"subclass, name kept", plain, "main.wsl.ts:1", "SubError [TypeError]\n    at main.wsl.ts:1"},
		{"subclass, name changed", named, "", "Custom: x"},
		{"properties", obj, "main.wsl.ts:9", "NotFound [Error]: gone\n    at main.wsl.ts:9 {\n  code: 404,\n  tags: [ 'a', 'b' ]\n}"},
	} {
		if got := uncaughtReport(asError(c.v), c.v, c.pos); got != c.want {
			t.Errorf("%s: uncaughtReport = %q, want %q", c.desc, got, c.want)
		}
	}
}

func TestInstanceOf(t *testing.T) {
	var nilErr *Error
	sub := &subError{Error: *NewTypeError("sub")}
	for _, c := range []struct {
		desc            string
		v               any
		err, typ, rangE bool
	}{
		{"Error", NewError("e"), true, false, false},
		{"TypeError", NewTypeError("t"), true, true, false},
		{"RangeError", NewRangeError("r"), true, false, true},
		{"subclass of TypeError", sub, true, true, false},
		{"nil", nil, false, false, false},
		{"nil *Error", nilErr, false, false, false},
		{"string", "Error", false, false, false},
		{"number", 1.0, false, false, false},
		{"Error value, not pointer", Error{Name: "Error"}, false, false, false},
		{"trap", &Trap{Msg: "boom"}, false, false, false},
		{"Go error", errors.New("boom"), false, false, false},
		{"Thrown", &Thrown{Value: NewError("e")}, false, false, false},
	} {
		if got := InstanceOfError(c.v); got != c.err {
			t.Errorf("%s: InstanceOfError = %v, want %v", c.desc, got, c.err)
		}
		if got := InstanceOfTypeError(c.v); got != c.typ {
			t.Errorf("%s: InstanceOfTypeError = %v, want %v", c.desc, got, c.typ)
		}
		if got := InstanceOfRangeError(c.v); got != c.rangE {
			t.Errorf("%s: InstanceOfRangeError = %v, want %v", c.desc, got, c.rangE)
		}
	}
}

func TestAsError(t *testing.T) {
	e := NewRangeError("r")
	if got := AsError(e); got != e {
		t.Errorf("AsError(*Error) = %p, want the same pointer %p", got, e)
	}
	sub := &subError{Error: *NewTypeError("sub")}
	if got := AsError(sub); got != &sub.Error {
		t.Errorf("AsError of a subclass = %p, want its embedded Error %p", got, &sub.Error)
	}
	var nilErr *Error
	for _, v := range []any{nil, nilErr, "Error", &Thrown{Value: e}} {
		if r := recovered(func() { AsError(v) }); r == nil {
			t.Errorf("AsError(%#v) did not panic", v)
		}
	}
}

// recovered runs f and returns what it panicked with, or nil.
func recovered(f func()) (r any) {
	defer func() { r = recover() }()
	f()
	return nil
}

func TestThrow(t *testing.T) {
	e := NewTypeError("boom")
	r := recovered(func() { Throw(e) })
	th, ok := r.(*Thrown)
	if !ok {
		t.Fatalf("Throw panicked with %#v, want a *Thrown", r)
	}
	if th.Value != e {
		t.Errorf("thrown value %v, want the error passed to Throw", th.Value)
	}
	var err error = th
	if want := "Uncaught TypeError: boom"; err.Error() != want {
		t.Errorf("Error() = %q, want %q", err.Error(), want)
	}
	if want := "Uncaught 42"; (&Thrown{Value: 42}).Error() != want {
		t.Errorf("Error() of a thrown non-error = %q, want %q", (&Thrown{Value: 42}).Error(), want)
	}
}

// events records the order in which the parts of try statements run.
type events []string

func (ev *events) add(s string) { *ev = append(*ev, s) }

// thrownMessage returns the message of the error in a recovered *Thrown, or
// "" if r is not one.
func thrownMessage(r any) string {
	if th, ok := r.(*Thrown); ok {
		if e := asError(th.Value); e != nil {
			return e.Message
		}
	}
	return ""
}

// tryForm runs a try statement through Try or TryC, so that each case below
// checks both. The completion of a TryC statement is recorded as an event
// ("completion N"); body and catch complete with the codes given.
type tryForm struct {
	name string
	run  func(ev *events, body func(), catch func(any), finally func(), bodyC, catchC Completion)
}

var tryForms = []tryForm{
	{"Try", func(_ *events, body func(), catch func(any), finally func(), _, _ Completion) {
		Try(body, catch, finally)
	}},
	{"TryC", func(ev *events, body func(), catch func(any), finally func(), bodyC, catchC Completion) {
		var catchFn func(any) Completion
		if catch != nil {
			catchFn = func(e any) Completion { catch(e); return catchC }
		}
		c := TryC(func() Completion { body(); return bodyC }, catchFn, finally)
		ev.add("completion " + NumberToString(float64(c)))
	}},
}

func TestTry(t *testing.T) {
	trap := &Trap{Msg: "trapped"}
	for _, c := range []struct {
		desc string
		// stmt runs the statement under test with one of the forms.
		stmt func(ev *events, try func(body func(), catch func(any), finally func()))
		// want is the events in order; panic is the message of the
		// exception that escapes, "trap" for the trap, or "".
		want  []string
		panic string
	}{
		{
			"no exception",
			func(ev *events, try func(func(), func(any), func())) {
				try(func() { ev.add("body") }, func(any) { ev.add("catch") }, func() { ev.add("finally") })
			},
			[]string{"body", "finally", "completion 1"}, "",
		},
		{
			"caught",
			func(ev *events, try func(func(), func(any), func())) {
				try(func() { ev.add("body"); Throw(NewError("e1")); ev.add("unreachable") },
					func(e any) { ev.add("catch " + e.(*Error).Message) },
					func() { ev.add("finally") })
			},
			[]string{"body", "catch e1", "finally", "completion 2"}, "",
		},
		{
			"caught, no finally",
			func(ev *events, try func(func(), func(any), func())) {
				try(func() { Throw(NewRangeError("e1")) }, func(e any) { ev.add("catch " + e.(*Error).Name) }, nil)
			},
			[]string{"catch RangeError", "completion 2"}, "",
		},
		{
			"no catch: the exception goes on after finally",
			func(ev *events, try func(func(), func(any), func())) {
				try(func() { ev.add("body"); Throw(NewError("e1")) }, nil, func() { ev.add("finally") })
			},
			[]string{"body", "finally"}, "e1",
		},
		{
			"no catch, no exception",
			func(ev *events, try func(func(), func(any), func())) {
				try(func() { ev.add("body") }, nil, func() { ev.add("finally") })
			},
			[]string{"body", "finally", "completion 1"}, "",
		},
		{
			"a trap passes through catch, after finally",
			func(ev *events, try func(func(), func(any), func())) {
				try(func() { panic(trap) }, func(any) { ev.add("catch") }, func() { ev.add("finally") })
			},
			[]string{"finally"}, "trap",
		},
		{
			"a trap passes through catch without finally",
			func(ev *events, try func(func(), func(any), func())) {
				try(func() { panic(trap) }, func(any) { ev.add("catch") }, nil)
			},
			nil, "trap",
		},
		{
			"an exception thrown in catch goes on after finally",
			func(ev *events, try func(func(), func(any), func())) {
				try(func() { Throw(NewError("e1")) },
					func(e any) { ev.add("catch"); Throw(NewError("e2")) },
					func() { ev.add("finally") })
			},
			[]string{"catch", "finally"}, "e2",
		},
		{
			"rethrow from catch",
			func(ev *events, try func(func(), func(any), func())) {
				try(func() { Throw(NewError("e1")) }, func(e any) { ev.add("catch"); Throw(e) }, nil)
			},
			[]string{"catch"}, "e1",
		},
		{
			"a trap in catch goes on after finally",
			func(ev *events, try func(func(), func(any), func())) {
				try(func() { Throw(NewError("e1")) }, func(any) { panic(trap) }, func() { ev.add("finally") })
			},
			[]string{"finally"}, "trap",
		},
		{
			"an exception thrown in finally replaces the one from body",
			func(ev *events, try func(func(), func(any), func())) {
				try(func() { Throw(NewError("e1")) }, nil, func() { ev.add("finally"); Throw(NewError("e2")) })
			},
			[]string{"finally"}, "e2",
		},
		{
			"an exception thrown in finally replaces the one from catch",
			func(ev *events, try func(func(), func(any), func())) {
				try(func() { Throw(NewError("e1")) }, func(any) { Throw(NewError("e2")) }, func() { Throw(NewError("e3")) })
			},
			nil, "e3",
		},
		{
			"an exception thrown in finally after a normal completion",
			func(ev *events, try func(func(), func(any), func())) {
				try(func() { ev.add("body") }, func(any) { ev.add("catch") }, func() { Throw(NewError("e1")) })
			},
			[]string{"body"}, "e1",
		},
		{
			"an exception thrown in finally does not replace a trap",
			func(ev *events, try func(func(), func(any), func())) {
				try(func() { panic(trap) }, nil, func() { ev.add("finally"); Throw(NewError("e1")); ev.add("unreachable") })
			},
			[]string{"finally"}, "trap",
		},
		{
			"a trap in finally replaces an exception",
			func(ev *events, try func(func(), func(any), func())) {
				try(func() { Throw(NewError("e1")) }, nil, func() { panic(trap) })
			},
			nil, "trap",
		},
		{
			"nested: the inner catch catches",
			func(ev *events, try func(func(), func(any), func())) {
				try(func() {
					try(func() { Throw(NewError("e1")) },
						func(e any) { ev.add("inner catch " + e.(*Error).Message) },
						func() { ev.add("inner finally") })
					ev.add("after inner")
				}, func(any) { ev.add("outer catch") }, func() { ev.add("outer finally") })
			},
			[]string{"inner catch e1", "inner finally", "completion 2", "after inner", "outer finally", "completion 1"}, "",
		},
		{
			"nested: the outer catch catches what the inner statement lets go",
			func(ev *events, try func(func(), func(any), func())) {
				try(func() {
					try(func() { Throw(NewError("e1")) }, nil, func() { ev.add("inner finally") })
					ev.add("unreachable")
				}, func(e any) { ev.add("outer catch " + e.(*Error).Message) }, func() { ev.add("outer finally") })
			},
			[]string{"inner finally", "outer catch e1", "outer finally", "completion 2"}, "",
		},
		{
			"nested: a rethrow from the inner catch",
			func(ev *events, try func(func(), func(any), func())) {
				try(func() {
					try(func() { Throw(NewError("e1")) }, func(e any) { ev.add("inner catch"); Throw(e) }, func() { ev.add("inner finally") })
				}, func(e any) { ev.add("outer catch " + e.(*Error).Message) }, nil)
			},
			[]string{"inner catch", "inner finally", "outer catch e1", "completion 2"}, "",
		},
		{
			"nested in finally: a caught exception there does not disturb the pending one",
			func(ev *events, try func(func(), func(any), func())) {
				try(func() { Throw(NewError("e1")) }, nil, func() {
					try(func() { Throw(NewError("e2")) }, func(e any) { ev.add("inner catch " + e.(*Error).Message) }, nil)
				})
			},
			[]string{"inner catch e2", "completion 2"}, "e1",
		},
		{
			"nested: a trap passes through every catch, running every finally",
			func(ev *events, try func(func(), func(any), func())) {
				try(func() {
					try(func() { panic(trap) }, func(any) { ev.add("inner catch") }, func() { ev.add("inner finally") })
				}, func(any) { ev.add("outer catch") }, func() { ev.add("outer finally") })
			},
			[]string{"inner finally", "outer finally"}, "trap",
		},
	} {
		for _, form := range tryForms {
			var ev events
			try := func(body func(), catch func(any), finally func()) {
				form.run(&ev, body, catch, finally, 1, 2)
			}
			r := recovered(func() { c.stmt(&ev, try) })
			want := c.want
			if form.name == "Try" {
				want = slices.DeleteFunc(slices.Clone(want), func(s string) bool { return strings.HasPrefix(s, "completion ") })
			}
			if !slices.Equal(ev, want) {
				t.Errorf("%s, %s: events %q, want %q", c.desc, form.name, ev, want)
			}
			switch c.panic {
			case "":
				if r != nil {
					t.Errorf("%s, %s: panicked with %v", c.desc, form.name, r)
				}
			case "trap":
				if r != trap {
					t.Errorf("%s, %s: panicked with %v, want the trap", c.desc, form.name, r)
				}
			default:
				if got := thrownMessage(r); got != c.panic {
					t.Errorf("%s, %s: panicked with %v, want an exception with message %q", c.desc, form.name, r, c.panic)
				}
			}
		}
	}
}

// TestTryRuntimeError checks that a Go runtime error passes through catch
// unchanged, after finally has run.
func TestTryRuntimeError(t *testing.T) {
	var ev events
	var xs []int
	i := 5
	r := recovered(func() {
		Try(func() { _ = xs[i] }, func(any) { ev.add("catch") }, func() { ev.add("finally") })
	})
	if err, ok := r.(runtime.Error); !ok || !strings.Contains(err.Error(), "index out of range") {
		t.Errorf("panicked with %v, want the index out of range error", r)
	}
	if !slices.Equal(ev, events{"finally"}) {
		t.Errorf("events %q, want only finally", ev)
	}
}

func TestTryCCompletion(t *testing.T) {
	const ret, brk Completion = 1, 2
	for _, c := range []struct {
		desc string
		got  Completion
		want Completion
	}{
		{"body completes normally", TryC(func() Completion { return Normal }, nil, nil), Normal},
		{"body returns", TryC(func() Completion { return ret }, func(any) Completion { return brk }, func() {}), ret},
		{"catch breaks", TryC(func() Completion { Throw(NewError()); return ret }, func(any) Completion { return brk }, nil), brk},
		{"catch completes normally", TryC(func() Completion { Throw(NewError()); return ret }, func(any) Completion { return Normal }, func() {}), Normal},
	} {
		if c.got != c.want {
			t.Errorf("%s: completion %d, want %d", c.desc, c.got, c.want)
		}
	}
}

// TestTryGoroutine checks that Try works on a goroutine other than the one
// that runs Main, as rt.Async's will.
func TestTryGoroutine(t *testing.T) {
	done := make(chan string)
	go func() {
		var msg string
		Try(func() { Throw(NewTypeError("in a goroutine")) }, func(e any) { msg = e.(*Error).Message }, nil)
		done <- msg
	}()
	if msg := <-done; msg != "in a goroutine" {
		t.Errorf("caught %q", msg)
	}
}
