package rt

import (
	"math"
	"testing"
)

// typeError returns the message of the TypeError that f throws, or "" if it
// throws none.
func typeError(t *testing.T, f func()) (msg string) {
	t.Helper()
	Try(f, func(e any) {
		err, ok := e.(*Error)
		if !ok || err.kind != kindTypeError {
			t.Errorf("threw %v; want a TypeError", e)
			return
		}
		msg = err.Message
	}, nil)
	return msg
}

func TestNeed(t *testing.T) {
	x := new(float64)
	d := NewDict[float64]()
	d.Set("a", 1)
	for _, c := range []struct {
		name string
		f    func()
		want string
	}{
		{"Need", func() { Need(x, "m") }, ""},
		{"Need nil", func() { Need[*float64](nil, "m") }, "m"},
		{"NeedFunc", func() { NeedFunc(func() {}, "m") }, ""},
		{"NeedFunc nil", func() { NeedFunc[func()](nil, "m") }, "m"},
		{"NeedOpt", func() { NeedOpt(Some(1.0), "m") }, ""},
		{"NeedOpt none", func() { NeedOpt(None[float64](), "m") }, "m"},
		{"NeedNullish", func() { NeedNullish(NullishOf(1.0), "u", "n") }, ""},
		{"NeedNullish undefined", func() { NeedNullish(NullishUndefined[float64](), "u", "n") }, "u"},
		{"NeedNullish null", func() { NeedNullish(NullishNull[float64](), "u", "n") }, "n"},
		{"NeedAny", func() { NeedAny[string]("s", "u", "n", "o") }, ""},
		{"NeedAny undefined", func() { NeedAny[string](nil, "u", "n", "o") }, "u"},
		{"NeedAny null", func() { NeedAny[string](Null, "u", "n", "o") }, "n"},
		{"NeedAny other", func() { NeedAny[string](1.0, "u", "n", "o") }, "o"},
		{"NeedAt", func() { NeedAt(x, 1.0, "undefined", false) }, ""},
		{"NeedAt read", func() { NeedAt[*float64](nil, 1.0, "undefined", false) }, "Cannot read properties of undefined (reading '1')"},
		{"NeedAt set", func() { NeedAt[*float64](nil, "a", "null", true) }, "Cannot set properties of null (setting 'a')"},
		{"NeedNullishAt read", func() { NeedNullishAt(NullishNull[*float64](), "a", false) }, "Cannot read properties of null (reading 'a')"},
		{"NeedNullishAt set", func() { NeedNullishAt(NullishUndefined[*float64](), 0.0, true) }, "Cannot set properties of undefined (setting '0')"},
		{"InMaybe", func() { InMaybe("a", d, "undefined") }, ""},
		{"InMaybe nil", func() { InMaybe[float64]("a", nil, "null") }, "Cannot use 'in' operator to search for 'a' in null"},
		{"InNullish", func() { InNullish("b", NullishUndefined[*Dict[float64]]()) }, "Cannot use 'in' operator to search for 'b' in undefined"},
	} {
		if got := typeError(t, c.f); got != c.want {
			t.Errorf("%s: TypeError %q, want %q", c.name, got, c.want)
		}
	}
	if !InMaybe("a", d, "null") || InNullish("b", NullishOf(d)) {
		t.Error("InMaybe or InNullish on a dictionary")
	}
}

func TestHeld(t *testing.T) {
	x := new(float64)
	same := func(p *float64) *float64 { return p }
	other := func(*float64) *float64 { return nil }
	const absent = "read of an absent value"
	for _, c := range []struct {
		name string
		f    func()
		want string
	}{
		{"Held", func() { Held(x) }, ""},
		{"Held nil", func() { Held[*float64](nil) }, absent},
		{"HeldAs", func() { HeldAs(x, same) }, ""},
		{"HeldAs nil", func() { HeldAs(nil, other) }, ""},
		{"HeldAs other", func() { HeldAs(x, other) }, staleMsg},
		{"HeldNullish", func() { HeldNullish(NullishNull[float64](), false) }, ""},
		{"HeldNullish null", func() { HeldNullish(NullishNull[float64](), true) }, absent},
		{"HeldNullish undefined", func() { HeldNullish(NullishUndefined[float64](), false) }, absent},
		{"HeldAny", func() { HeldAny(Null, "number", "null") }, ""},
		{"HeldAny other", func() { HeldAny(nil, "number", "null") }, staleMsg},
		{"Lost", func() { Lost[float64](nil) }, absent},
	} {
		if got, _ := trapMessage(c.f); got != c.want {
			t.Errorf("%s: trap %q, want %q", c.name, got, c.want)
		}
	}
}

func TestCompareAny(t *testing.T) {
	for _, c := range []struct {
		x, y           any
		lt, le, gt, ge bool
	}{
		{1.0, 2.0, true, true, false, false},
		{2.0, 2.0, false, true, false, true},
		{nil, 1.0, false, false, false, false},
		{nil, nil, false, false, false, false},
		{Null, 0.0, false, true, false, true},
		{Null, nil, false, false, false, false},
		{"10", "9", true, true, false, false},
		{"10", 9.0, false, false, true, true},
		{"x", 1.0, false, false, false, false},
		{true, 0.0, false, false, true, true},
		{"\U0001F600", "\uFFFD", true, true, false, false}, // UTF-16 order
	} {
		if LessAny(c.x, c.y) != c.lt || LessEqualAny(c.x, c.y) != c.le || GreaterAny(c.x, c.y) != c.gt || GreaterEqualAny(c.x, c.y) != c.ge {
			t.Errorf("comparing %v and %v: %v %v %v %v", c.x, c.y, LessAny(c.x, c.y), LessEqualAny(c.x, c.y), GreaterAny(c.x, c.y), GreaterEqualAny(c.x, c.y))
		}
	}
}

func TestAbsentArguments(t *testing.T) {
	if IndexAny(1.0) != 1 || !math.IsNaN(IndexAny(nil)) || !math.IsNaN(IndexAny(Null)) {
		t.Error("IndexAny")
	}
	if !math.IsInf(EndIndexAny(nil), 1) || EndIndexAny(Null) != 0 || EndIndexAny(2.0) != 2 {
		t.Error("EndIndexAny")
	}
	if SeparatorAny(nil) != "," || SeparatorAny(Null) != "null" || SeparatorAny("-") != "-" {
		t.Error("SeparatorAny")
	}
	if MessageAny(nil) != "" || MessageAny(Null) != "null" {
		t.Error("MessageAny")
	}
}
