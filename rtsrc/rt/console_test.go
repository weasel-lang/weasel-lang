package rt

import (
	"bytes"
	"strings"
	"testing"
)

// captureOutput points the runtime's output at buffers for the duration of
// the test.
func captureOutput(t *testing.T) (stdout, stderr *bytes.Buffer) {
	t.Helper()
	stdout, stderr = new(bytes.Buffer), new(bytes.Buffer)
	saved := stdio
	stdio = newOutput(stdout, stderr)
	t.Cleanup(func() { stdio = saved })
	return stdout, stderr
}

func TestConsoleTable(t *testing.T) {
	type consoleCase struct {
		Args []jsArg
		Out  string
	}
	cases := readTable[consoleCase](t, "console.json")
	stdout, stderr := captureOutput(t)
	for _, c := range cases {
		args := make([]any, len(c.Args))
		descs := make([]string, len(c.Args))
		for i, a := range c.Args {
			args[i] = a.value(t)
			descs[i] = describe(args[i])
		}
		ConsoleLog(args...)
		ConsoleError(args...)
		stdio.flush()
		if got := stdout.String(); got != c.Out {
			t.Errorf("ConsoleLog(%s)\n got %q\nwant %q", strings.Join(descs, ", "), got, c.Out)
		}
		if got := stderr.String(); got != c.Out {
			t.Errorf("ConsoleError(%s)\n got %q\nwant %q", strings.Join(descs, ", "), got, c.Out)
		}
		stdout.Reset()
		stderr.Reset()
	}
	if len(cases) < 500 {
		t.Errorf("console.json has %d cases, want at least 500", len(cases))
	}
}

// TestConsoleInspect checks console.log and console.error against the
// reference table of null and arrays (see gen.mjs).
func TestConsoleInspect(t *testing.T) {
	type consoleCase struct {
		Args []jsArg
		Out  string
	}
	cases := readTable[consoleCase](t, "inspect.json")
	stdout, stderr := captureOutput(t)
	for _, c := range cases {
		args := make([]any, len(c.Args))
		descs := make([]string, len(c.Args))
		for i, a := range c.Args {
			args[i] = a.value(t)
			descs[i] = describe(args[i])
		}
		ConsoleLog(args...)
		ConsoleError(args...)
		stdio.flush()
		if got := stdout.String(); got != c.Out {
			t.Errorf("ConsoleLog(%s)\n got %q\nwant %q", strings.Join(descs, ", "), got, c.Out)
		}
		if got := stderr.String(); got != c.Out {
			t.Errorf("ConsoleError(%s)\n got %q\nwant %q", strings.Join(descs, ", "), got, c.Out)
		}
		stdout.Reset()
		stderr.Reset()
	}
	if len(cases) < 300 {
		t.Errorf("inspect.json has %d cases, want at least 300", len(cases))
	}
}

// TestConsoleObjects checks console.log and console.error against the
// reference table of objects (see gen.mjs), with the objects built in each
// layout of their ObjectType.
func TestConsoleObjects(t *testing.T) {
	type consoleCase struct {
		Args []jsArg
		Out  string
	}
	cases := readTable[consoleCase](t, "objects.json")
	stdout, stderr := captureOutput(t)
	for _, layout := range []objectLayout{objectsByDeclaration, objectsOrdered, objectsByTypeOrder, arraysAsTuples} {
		for _, c := range cases {
			refs := map[int]any{}
			args := make([]any, len(c.Args))
			descs := make([]string, len(c.Args))
			for i, a := range c.Args {
				args[i] = a.valueIn(t, refs, layout)
				descs[i] = describe(args[i])
			}
			ConsoleLog(args...)
			ConsoleError(args...)
			stdio.flush()
			if got := stdout.String(); got != c.Out {
				t.Errorf("layout %d: ConsoleLog(%s)\n got %q\nwant %q", layout, strings.Join(descs, ", "), got, c.Out)
			}
			if got := stderr.String(); got != c.Out {
				t.Errorf("layout %d: ConsoleError(%s)\n got %q\nwant %q", layout, strings.Join(descs, ", "), got, c.Out)
			}
			stdout.Reset()
			stderr.Reset()
		}
	}
	if len(cases) < 300 {
		t.Errorf("objects.json has %d cases, want at least 300", len(cases))
	}
}

func TestConsoleBasics(t *testing.T) {
	negZero := 0.0
	negZero = -negZero
	stdout, stderr := captureOutput(t)
	ConsoleLog("a", 1.0, true, false, Undefined, negZero, 0.5)
	ConsoleLog()
	ConsoleLog("x\xff\xed\xa0\x80y") // not UTF-8: each byte is U+FFFD
	ConsoleError("err", 2.0)
	ConsoleLog(Some(3.0), None[string](), Some("s"), Some(true))
	ConsoleLog("%d!", Some("7"))
	stdio.flush()
	if got, want := stdout.String(), "a 1 true false undefined -0 0.5\n\nx\uFFFD\uFFFD\uFFFD\uFFFDy\n3 undefined s true\n7!\n"; got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
	if got, want := stderr.String(), "err 2\n"; got != want {
		t.Errorf("stderr = %q, want %q", got, want)
	}
}

// TestConsoleOptArgsNotModified checks that unwrapping Opt arguments leaves
// the caller's slice alone.
func TestConsoleOptArgsNotModified(t *testing.T) {
	captureOutput(t)
	args := []any{"x", Some(1.0)}
	ConsoleLog(args...)
	if _, ok := args[1].(Opt[float64]); !ok {
		t.Errorf("args[1] = %#v, want the Opt", args[1])
	}
}

func TestConsoleBadArgument(t *testing.T) {
	captureOutput(t)
	defer func() {
		r := recover()
		if _, isTrap := r.(*Trap); r == nil || isTrap {
			t.Errorf("ConsoleLog(int) recovered %#v, want a non-trap panic", r)
		}
	}()
	ConsoleLog(1)
}

// TestOutputInterleaving checks that switching streams flushes the other
// one, so a writer shared by both sees the lines in program order.
func TestOutputInterleaving(t *testing.T) {
	var both bytes.Buffer
	saved := stdio
	stdio = newOutput(&both, &both)
	defer func() { stdio = saved }()
	ConsoleLog("1")
	ConsoleLog("2")
	ConsoleError("3")
	ConsoleLog("4")
	ConsoleError("5")
	ConsoleError("6")
	stdio.flush()
	if got, want := both.String(), "1\n2\n3\n4\n5\n6\n"; got != want {
		t.Errorf("output = %q, want %q", got, want)
	}
}

// TestOutputBuffered checks that output is buffered until a flush.
func TestOutputBuffered(t *testing.T) {
	stdout, _ := captureOutput(t)
	ConsoleLog("buffered")
	if stdout.Len() != 0 {
		t.Errorf("output written before flush: %q", stdout.String())
	}
	stdio.flush()
	if stdout.String() != "buffered\n" {
		t.Errorf("output after flush = %q", stdout.String())
	}
}

func TestQuoteJSON(t *testing.T) {
	for _, c := range []struct{ s, want string }{
		{"", `""`},
		{`a"b\c`, `"a\"b\\c"`},
		{"\b\f\n\r\t\x01\x1f\x7f", `"\b\f\n\r\t\u0001\u001f` + "\x7f\""},
		{"é" + grin, `"é` + grin + `"`},
		{"a\xffb", "\"a\uFFFDb\""},
		{"\u2028", "\"\u2028\""},
	} {
		if got := quoteJSON(c.s); got != c.want {
			t.Errorf("quoteJSON(%q) = %s, want %s", c.s, got, c.want)
		}
	}
}

const grin = "\U0001F600" // U+1F600, two UTF-16 code units

// TestInspectStringCut checks where util.inspect cuts a long string: after
// 10000 UTF-16 code units, counted from the runes of the UTF-8 string. A cut
// that splits a character above U+FFFF leaves the high half of its
// surrogate pair, which Node.js writes escaped, as \ud83d.
func TestInspectStringCut(t *testing.T) {
	x := strings.Repeat("x", 9998)
	quoted := "'" + x + "'"
	for _, c := range []struct{ s, want string }{
		{x + "ab", quoted[:len(quoted)-1] + "ab'"},
		{x + "abc", quoted[:len(quoted)-1] + "ab'... 1 more character"},
		{x + "é" + grin, quoted[:len(quoted)-1] + "é\\ud83d'... 1 more character"},
		{x + grin + "z", quoted[:len(quoted)-1] + grin + "'... 1 more character"},
		{x + "a" + grin + "zz", quoted[:len(quoted)-1] + "a\\ud83d'... 3 more characters"},
		{x + "'" + grin, `"` + x + `'\ud83d"... 1 more character`},
		{x + "\n" + grin, quoted[:len(quoted)-1] + "\\n' +\n  '\\ud83d'... 1 more character"},
		{x + "\n" + grin + "\n", quoted[:len(quoted)-1] + "\\n' +\n  '\\ud83d'... 2 more characters"},
		{x + "日本" + grin, quoted[:len(quoted)-1] + "日本'... 2 more characters"},
		{x + "a\xffb", quoted[:len(quoted)-1] + "a\uFFFD'... 1 more character"},
	} {
		if got := inspectString(c.s, 0); got != c.want {
			t.Errorf("inspectString(%s)\n got ...%q\nwant ...%q", describe(c.s), tail(got), tail(c.want))
		}
	}
}

func tail(s string) string {
	if len(s) > 40 {
		return s[len(s)-40:]
	}
	return s
}

func TestUTF16Len(t *testing.T) {
	for _, c := range []struct {
		s    string
		want int
	}{
		{"", 0},
		{"hello", 5},
		{"é", 1},
		{"日本語", 3},
		{grin, 2},
		{"a" + grin + "b", 4},
		{"\U0010FFFF\uFFFF", 3},
		{"\xff", 1},         // invalid: one U+FFFD
		{"\xed\xa0\x80", 3}, // invalid: three U+FFFD
	} {
		if got := utf16Len(c.s); got != c.want {
			t.Errorf("utf16Len(%q) = %d, want %d", c.s, got, c.want)
		}
	}
}

// TestConsoleClassAccessors checks that %o (showHidden, depth 4) lists the
// accessors of a class after its properties, as Node.js lists those of the
// prototype, also for an object without properties; that a hidden
// (private) field is never listed; and InstanceOf. The expected output is
// Node.js 26's (testdata/conformance/class_print.wsl.ts covers the depth).
func TestConsoleClassAccessors(t *testing.T) {
	typ := &ObjectType{
		Name:      "Mixed",
		Props:     []Prop{{Name: "a"}, {Name: "secret", Hidden: true}},
		Accessors: []Accessor{{Name: "both", Get: true, Set: true}, {Name: "onlySet", Set: true}, {Name: "onlyGet", Get: true}},
	}
	empty := &ObjectType{Name: "OnlyGetter", Accessors: []Accessor{{Name: "g", Get: true}}}
	m := &testObject{t: typ, vals: []any{1.0, "no"}}
	e := &testObject{t: empty}
	stdout, _ := captureOutput(t)
	ConsoleLog(m, e)
	ConsoleLog("%o", m)
	ConsoleLog("%o", e)
	ConsoleLog("%j", m)
	stdio.flush()
	want := "Mixed { a: 1 } OnlyGetter {}\n" +
		"Mixed {\n  a: 1,\n  [both]: [Getter/Setter],\n  [onlySet]: [Setter],\n  [onlyGet]: [Getter]\n}\n" +
		"OnlyGetter { [g]: [Getter] }\n" +
		"{\"a\":1}\n"
	if got := stdout.String(); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
	if !InstanceOf[*testObject](any(m)) || InstanceOf[*testObject](any(NewError("x"))) {
		t.Errorf("InstanceOf")
	}
}

// testBase is the part of a testDerived that a value of its base class
// points at (WSL-T-0035): it prints as the object it is part of.
type testBase struct {
	self Object
	name string
}

func (o *testBase) JSSelf() Object {
	if o == nil {
		return nil
	}
	return o.self
}

// testDerived embeds testBase, as a subclass's struct embeds its base's.
type testDerived struct {
	testBase
	next *testBase
}

var testDerivedType = ObjectType{Name: "Derived", Props: []Prop{{Name: "name"}, {Name: "next"}}}

func (o *testDerived) JSObject() *ObjectType {
	if o == nil {
		return nil
	}
	return &testDerivedType
}

func (o *testDerived) JSProp(i int) any {
	if i == 0 {
		return o.name
	}
	return o.next
}

// TestConsoleSelfObject checks that a pointer to the base part of an object
// (SelfObject) prints as the object, nil as undefined, and that a circular
// reference through it is recognised as the object itself.
func TestConsoleSelfObject(t *testing.T) {
	d := &testDerived{testBase: testBase{name: "d"}}
	d.self = d
	d.next = &d.testBase
	var none *testBase
	stdout, _ := captureOutput(t)
	ConsoleLog(&d.testBase, none)
	stdio.flush()
	want := "<ref *1> Derived { name: 'd', next: [Circular *1] } undefined\n"
	if got := stdout.String(); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

// TestMapNullish checks that MapNullish converts a present value and keeps
// either absent value.
func TestMapNullish(t *testing.T) {
	double := func(v float64) string { return NumberToString(v * 2) }
	if got := MapNullish(NullishOf(2.0), double); !got.IsPresent() || got.Value() != "4" {
		t.Errorf("present: %v", got)
	}
	if got := MapNullish(NullishNull[float64](), double); !got.IsNull() {
		t.Errorf("null: %v", got)
	}
	if got := MapNullish(NullishUndefined[float64](), double); !got.IsUndefined() {
		t.Errorf("undefined: %v", got)
	}
}

// TestConsoleFunction checks that a Function, the method of an object
// literal (WSL-T-0037), prints as Node.js prints a method or an arrow
// function, that JSON leaves it out, and that a nil interface value prints
// as undefined.
func TestConsoleFunction(t *testing.T) {
	typ := &ObjectType{Props: []Prop{{Name: "f"}, {Name: "n"}, {Name: "g"}}}
	o := &testObject{t: typ, vals: []any{Function{Name: "f", Length: 2}, 1.0, Function{Name: "g"}}}
	nest := func(name string, v any) *testObject {
		return &testObject{t: &ObjectType{Props: []Prop{{Name: name}}}, vals: []any{v}}
	}
	deep := nest("a", nest("b", nest("c", nest("o", o))))
	var none Object
	stdout, _ := captureOutput(t)
	ConsoleLog(o)
	ConsoleLog("%o", o)
	ConsoleLog("%j", o)
	ConsoleLog("%o", deep)
	ConsoleLog(none)
	stdio.flush()
	want := "{ f: [Function: f], n: 1, g: [Function: g] }\n" +
		"{\n  f: [Function: f] { [length]: 2, [name]: 'f' },\n  n: 1,\n  g: [Function: g] { [length]: 0, [name]: 'g' }\n}\n" +
		"{\"n\":1}\n" +
		"{\n  a: {\n    b: { c: { o: { f: [Function], n: 1, g: [Function] } } }\n  }\n}\n" +
		"undefined\n"
	if got := stdout.String(); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// TestAs checks that As converts an interface value to the concrete type
// it holds, and gives the zero value for another type or nil.
func TestAs(t *testing.T) {
	o := &testObject{}
	var x any = o
	if As[*testObject](x) != o {
		t.Errorf("As of the held type")
	}
	if As[*testDerived](x) != nil || As[*testObject](nil) != nil {
		t.Errorf("As of another type, or nil")
	}
}
