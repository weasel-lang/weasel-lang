package rt

import (
	"math/rand/v2"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// oddKeys are keys whose place in the order depends on whether JavaScript
// takes them for an array index.
var oddKeys = []string{
	"b", "01", "-1", "-0", "1.5", "4294967295", "4294967294", "4294967296", " 1", "1e3", "", "2",
	"9007199254740991", "9007199254740992", "10", "1", "4294967297", "5000000000", "00", "0", "4294967293",
	"9999999999", "18446744073709551615", "+1", "0x1", "1 ", "NaN", "a", "١", "length", "constructor", "12345678901",
}

func TestDictOrder(t *testing.T) {
	d := NewDict[float64]()
	for i, k := range oddKeys {
		d.Set(k, float64(i))
	}
	// As Node.js 26 orders them.
	want := []string{
		"0", "1", "2", "10", "4294967293", "4294967294", "b", "01", "-1", "-0", "1.5", "4294967295", "4294967296", " 1", "1e3", "",
		"9007199254740991", "9007199254740992", "4294967297", "5000000000", "00",
		"9999999999", "18446744073709551615", "+1", "0x1", "1 ", "NaN", "a", "١", "length", "constructor", "12345678901",
	}
	if got := d.Keys(); !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	d.Delete("01")
	d.Set("01", 1)
	d.Delete("1")
	d.Set("1", 1)
	d.Set("-1", 7)
	if got := d.Keys(); got[len(got)-1] != "01" || got[1] != "1" || got[7] != "-1" {
		t.Errorf("after deleting and setting again: %q", got)
	}
}

// TestDictRandom compares random operations with Node.js: the results of
// each, and the keys and values after a few.
func TestDictRandom(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("needs Node.js")
	}
	r := rand.New(rand.NewPCG(1, 48))
	var js, want strings.Builder
	js.WriteString("let d = {}; const out = []; const show = () => out.push(Object.entries(d).map(([k, v]) => JSON.stringify(k) + v).join());\n")
	d := NewDict[float64]()
	show := func() {
		var parts []string
		for _, e := range d.Entries() {
			parts = append(parts, quoteJSON(e.Key)+NumberToString(e.Value))
		}
		want.WriteString(strings.Join(parts, ",") + "\n")
	}
	key := func() string {
		switch r.IntN(4) {
		case 0:
			return oddKeys[r.IntN(len(oddKeys))]
		case 1:
			return "k" + strconv.Itoa(r.IntN(30))
		}
		return strconv.Itoa(r.IntN(40))
	}
	for i := range 20000 {
		k, q := key(), ""
		q = quoteJSON(k)
		switch n := r.IntN(100); {
		case n < 50:
			d.Set(k, float64(i))
			js.WriteString("d[" + q + "] = " + strconv.Itoa(i) + ";\n")
		case n < 90:
			want.WriteString(strconv.FormatBool(d.Delete(k)) + "\n")
			js.WriteString("out.push(delete d[" + q + "]);\n")
		case n < 95:
			want.WriteString(strconv.FormatBool(d.Has(k)) + "\n")
			js.WriteString("out.push(" + q + " in d);\n")
		case n == 99 && r.IntN(20) == 0:
			d = NewDict[float64]()
			js.WriteString("d = {};\n")
		default:
			show()
			js.WriteString("show();\n")
		}
	}
	js.WriteString("console.log(out.join('\\n'));\n")
	cmd := exec.Command(node, "-")
	cmd.Stdin = strings.NewReader(js.String())
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	got, exp := strings.Split(want.String(), "\n"), strings.Split(string(out), "\n")
	if len(got) != len(exp) {
		t.Fatalf("%d lines, Node.js has %d", len(got), len(exp))
	}
	for i := range got {
		if got[i] != exp[i] {
			t.Fatalf("line %d:\n%s\nNode.js:\n%s", i+1, got[i], exp[i])
		}
	}
}

func present[T any](o Opt[T]) bool { _, ok := o.Get(); return ok }

func TestDictProto(t *testing.T) {
	d := NewDict[float64]()
	for k := range protoNames {
		if !d.Has(k) || present(d.Get(k)) {
			t.Errorf("%s: want inherited and undefined", k)
		}
	}
	// Assigning a primitive to the inherited __proto__ does nothing.
	if d.Set("__proto__", 1); d.Len() != 0 {
		t.Error("__proto__ was set")
	}
	d.Define("__proto__", 1)
	d.Set("__proto__", 2)
	if got, ok := d.Get("__proto__").Get(); !ok || got != 2 {
		t.Error("the own __proto__ was not set")
	}
	throws := func(name string, want bool, f func()) {
		t.Helper()
		defer func() {
			if got := recover() != nil; got != want {
				t.Errorf("%s: threw = %t, want %t", name, got, want)
			}
		}()
		f()
	}
	throws("array", true, func() { NewDict[*Array[float64]]().Set("__proto__", NewArray(1.0)) })
	throws("nil reference", true, func() { NewDict[*Array[float64]]().Set("__proto__", nil) })
	throws("empty Opt", true, func() { NewDict[Opt[float64]]().Set("__proto__", None[float64]()) })
	throws("null", true, func() { NewDict[any]().Set("__proto__", Null) })
	throws("undefined", false, func() { NewDict[any]().Set("__proto__", nil) })
	throws("string", false, func() { NewDict[any]().Set("__proto__", "x") })
	throws("full Opt", false, func() { NewDict[Opt[string]]().Set("__proto__", Some("x")) })
}

func TestDictForIn(t *testing.T) {
	loop := func(d *Dict[float64], body func(k string)) string {
		var seen []string
		for k := range d.ForIn() {
			seen = append(seen, k)
			body(k)
		}
		return strings.Join(seen, " ") + " => " + strings.Join(d.Keys(), " ")
	}
	abc := func() *Dict[float64] {
		return DictOf(Entry[string, float64]{"b", 1}, Entry[string, float64]{"2", 2}, Entry[string, float64]{"valueOf", 3}, Entry[string, float64]{"1", 4}, Entry[string, float64]{"c", 5})
	}
	d := abc()
	if got, want := loop(d, func(k string) { d.Set(k+"x", 1) }), "1 2 b valueOf c => 1 2 b valueOf c 1x 2x bx valueOfx cx"; got != want {
		t.Errorf("adding: %s, want %s", got, want)
	}
	d = abc()
	if got, want := loop(d, func(k string) { d.Delete("2"); d.Delete("c"); d.Delete("valueOf") }), "1 b valueOf => 1 b"; got != want {
		t.Errorf("deleting: %s, want %s", got, want)
	}
	d = abc()
	if got, want := loop(d, func(k string) { d.Delete("b"); d.Set("b", 1) }), "1 2 b valueOf c => 1 2 valueOf c b"; got != want {
		t.Errorf("deleting and adding again: %s, want %s", got, want)
	}
}

func TestDictPrint(t *testing.T) {
	d := NewDict[Opt[float64]]()
	for _, k := range []string{"b", "2", "a", "1", "x-y", "01"} {
		d.Set(k, Some(1.0))
	}
	d.Set("n", None[float64]())
	d.Define("__proto__", Some(2.0))
	if got, want := inspect(jsValue(WithNulls(d, 1))), "{\n  '1': 1,\n  '2': 1,\n  b: 1,\n  a: 1,\n  'x-y': 1,\n  '01': 1,\n  n: null,\n  ['__proto__']: 2\n}"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if got, want := jsonStringify(jsValue(NewArray(NewDict[float64](), nil))), "[{},null]"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// TestDictSnapshots checks the functions of Object on a dictionary: the
// order, and that what they return does not follow later changes.
func TestDictSnapshots(t *testing.T) {
	d := DictOf(Entry[string, float64]{"b", 1}, Entry[string, float64]{"10", 2}, Entry[string, float64]{"a", 3}, Entry[string, float64]{"9", 4})
	d.Delete("b")
	d.Define("b", 5)
	keys, vals, pairs := d.Keys(), d.Values(), d.Pairs()
	d.Delete("a")
	d.Define("c", 6)
	if want := []string{"9", "10", "a", "b"}; !slices.Equal(keys, want) {
		t.Errorf("Keys: got %q, want %q", keys, want)
	}
	if want := []float64{4, 2, 3, 5}; !slices.Equal(vals, want) {
		t.Errorf("Values: got %v, want %v", vals, want)
	}
	i := 0
	for k, v := range pairs {
		if k != keys[i] || v != vals[i] {
			t.Errorf("pair %d: got %q: %v, want %q: %v", i, k, v, keys[i], vals[i])
		}
		if i++; i == 3 {
			break // the iterator stops when the loop does
		}
	}
	back := DictFrom(d.Pairs())
	back.Define("9", 0)
	if got, want := back.Keys(), []string{"9", "10", "b", "c"}; !slices.Equal(got, want) || d.Get("9").Value() != 4 {
		t.Errorf("DictFrom: got %q, want %q, and a dictionary of its own", got, want)
	}
	m := MapOf(Entry[string, float64]{"__proto__", 1}, Entry[string, float64]{"k", 2})
	if got := DictFrom(m.Entries()).Keys(); !slices.Equal(got, []string{"__proto__", "k"}) {
		t.Errorf("DictFrom with the key __proto__: got %q", got)
	}
}
