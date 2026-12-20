package rt

import (
	"math"
	"slices"
	"strings"
	"testing"
)

// trapMessage runs f and returns the message of the trap it raises, or ""
// with ok false if it returns normally.
func trapMessage(f func()) (msg string, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			trap, isTrap := r.(*Trap)
			if !isTrap {
				panic(r)
			}
			msg, ok = trap.Msg, true
		}
	}()
	f()
	return "", false
}

func TestOpt(t *testing.T) {
	s := Some(1.5)
	if !s.IsSome() || s.Value() != 1.5 || s.ValueOr(2) != 1.5 {
		t.Errorf("Some(1.5) = %+v", s)
	}
	if v, ok := s.Get(); !ok || v != 1.5 {
		t.Errorf("Some(1.5).Get() = %v, %v", v, ok)
	}
	n := None[string]()
	if n.IsSome() || n.ValueOr("d") != "d" {
		t.Errorf("None() = %+v", n)
	}
	if v, ok := n.Get(); ok || v != "" {
		t.Errorf("None().Get() = %q, %v", v, ok)
	}
	if (Opt[bool]{}) != None[bool]() {
		t.Error("the zero Opt is not None")
	}
	if Some(0.0) == None[float64]() {
		t.Error("Some(0) == None()")
	}
	msg, trapped := trapMessage(func() { n.Value() })
	if !trapped || !strings.Contains(msg, "undefined") {
		t.Errorf("None().Value() trap = %q, %v", msg, trapped)
	}
}

func TestArrayBasics(t *testing.T) {
	a := NewArray(1.0, 2.0, 3.0)
	if a.Len() != 3 {
		t.Errorf("Len = %v, want 3", a.Len())
	}
	if got := a.Push(4, 5); got != 5 {
		t.Errorf("Push returned %v, want 5", got)
	}
	if got := a.Push(); got != 5 {
		t.Errorf("Push() returned %v, want 5", got)
	}
	if got := slices.Collect(a.Values()); !slices.Equal(got, []float64{1, 2, 3, 4, 5}) {
		t.Errorf("elements = %v", got)
	}
	if e := NewArray[string](); e.Len() != 0 || e.Get(0).IsSome() {
		t.Errorf("empty array: Len = %v, Get(0) = %+v", e.Len(), e.Get(0))
	}
}

func TestArrayShared(t *testing.T) {
	a := NewArray("x")
	alias := a
	add := func(xs *Array[string]) { xs.Push("y") }
	add(a)
	alias.Set(0, "z")
	if a.Len() != 2 || a.Get(0).Value() != "z" || a.Get(1).Value() != "y" {
		t.Errorf("mutations through aliases are not shared: %v", slices.Collect(a.Values()))
	}
}

func TestArrayGet(t *testing.T) {
	a := NewArray(10.0, 20.0, 30.0)
	for _, c := range []struct {
		i    float64
		want Opt[float64]
	}{
		{0, Some(10.0)},
		{2, Some(30.0)},
		{math.Copysign(0, -1), Some(10.0)},
		{3, None[float64]()},
		{-1, None[float64]()},
		{1.5, None[float64]()},
		{math.NaN(), None[float64]()},
		{math.Inf(1), None[float64]()},
		{math.Inf(-1), None[float64]()},
		{1e300, None[float64]()},
	} {
		if got := a.Get(c.i); got != c.want {
			t.Errorf("Get(%v) = %+v, want %+v", c.i, got, c.want)
		}
	}
}

func TestArraySet(t *testing.T) {
	a := NewArray(true)
	a.Set(0, false)
	a.Set(1, true) // append at exactly length
	a.Set(math.Copysign(0, -1), true)
	if got := slices.Collect(a.Values()); !slices.Equal(got, []bool{true, true}) {
		t.Errorf("elements = %v", got)
	}
	for _, c := range []struct {
		i    float64
		want string
	}{
		{3, "array index 3 out of range for a write (length 2)"},
		{-1, "array index -1 out of range for a write (length 2)"},
		{0.5, "array index 0.5 out of range for a write (length 2)"},
		{math.NaN(), "array index NaN out of range for a write (length 2)"},
		{math.Inf(1), "array index Infinity out of range for a write (length 2)"},
		{1e21, "array index 1e+21 out of range for a write (length 2)"},
	} {
		msg, trapped := trapMessage(func() { a.Set(c.i, true) })
		if !trapped || msg != c.want {
			t.Errorf("Set(%v): trap %v, message %q, want %q", c.i, trapped, msg, c.want)
		}
	}
	if a.Len() != 2 {
		t.Errorf("Len after failed writes = %v, want 2", a.Len())
	}
}

// TestArrayValuesLive checks that for…of reads the length on every step, as
// in JavaScript:
//
//	const xs = [1, 2, 3];
//	for (const x of xs) { if (x < 3) xs.push(x + 10); }  // visits 1 2 3 11 12
func TestArrayValuesLive(t *testing.T) {
	xs := NewArray(1.0, 2.0, 3.0)
	var visited []float64
	for x := range xs.Values() {
		visited = append(visited, x)
		if x < 3 {
			xs.Push(x + 10)
		}
	}
	if want := []float64{1, 2, 3, 11, 12}; !slices.Equal(visited, want) {
		t.Errorf("visited %v, want %v", visited, want)
	}
	// Writes during the iteration are seen too.
	ys := NewArray(1.0, 2.0)
	visited = nil
	for y := range ys.Values() {
		visited = append(visited, y)
		ys.Set(1, 7)
	}
	if want := []float64{1, 7}; !slices.Equal(visited, want) {
		t.Errorf("visited %v, want %v", visited, want)
	}
	// break stops the iteration.
	visited = nil
	for x := range xs.Values() {
		if x == 3 {
			break
		}
		visited = append(visited, x)
	}
	if want := []float64{1, 2}; !slices.Equal(visited, want) {
		t.Errorf("visited %v before break, want %v", visited, want)
	}
}

func TestSpread(t *testing.T) {
	a := NewArray(1.0, 2, 3)
	s := a.Spread()
	a.Set(0, 9)
	a.Push(4)
	if !slices.Equal(s, []float64{1, 2, 3}) {
		t.Errorf("Spread must copy the elements: got %v", s)
	}
	if got := SpreadMap(a, func(v float64) Opt[float64] { return Some(v) }); len(got) != 4 || got[0].Value() != 9 || got[3].Value() != 4 {
		t.Errorf("SpreadMap = %v", got)
	}
	if got := SpreadAny(NewArray("x", "y")); !slices.Equal(got, []any{"x", "y"}) {
		t.Errorf("SpreadAny = %v", got)
	}
	if got := NewArray[float64]().Spread(); len(got) != 0 {
		t.Errorf("Spread of an empty array = %v", got)
	}
	one := []float64{1}
	if got := Concat(one); &got[0] != &one[0] {
		t.Error("Concat of one part must return it")
	}
	if got := Concat([]float64{1}, nil, []float64{2, 3}, []float64{}); !slices.Equal(got, []float64{1, 2, 3}) {
		t.Errorf("Concat = %v", got)
	}
	if got := Concat[string](); len(got) != 0 {
		t.Errorf("Concat() = %v", got)
	}
}

func TestArrayRestAndIter(t *testing.T) {
	xs := NewArray[float64](1, 2, 3)
	if r := xs.Rest(1); !slices.Equal(r.elems, []float64{2, 3}) || &r.elems[0] == &xs.elems[1] {
		t.Errorf("Rest(1) = %v, want a new [2 3]", r.elems)
	}
	if r := xs.Rest(5); r.Len() != 0 {
		t.Errorf("Rest(5) = %v, want []", r.elems)
	}
	// The iterator reads the length at each step and stays done once it
	// has found the end, as JavaScript's array iterator does.
	ys := NewArray[float64]()
	it := ys.Iter()
	if _, ok := it.Next().Get(); ok {
		t.Error("Next on an empty array is not undefined")
	}
	ys.Push(1, 2)
	if _, ok := it.Next().Get(); ok {
		t.Error("Next after the end is not undefined after a push")
	}
	if r := it.Rest(); r.Len() != 0 {
		t.Errorf("Rest of a finished iterator = %v", r.elems)
	}
	it = ys.Iter()
	if v, _ := it.Next().Get(); v != 1 {
		t.Errorf("Next = %v, want 1", v)
	}
	ys.Push(3)
	if r := it.Rest(); !slices.Equal(r.elems, []float64{2, 3}) {
		t.Errorf("Rest = %v, want [2 3]", r.elems)
	}
}

func TestOrderAddMapped(t *testing.T) {
	o := Order("\x02")
	// The source's properties 0, 1, 2 are the new object's 1, (none), 2.
	o.AddMapped(Order("\x02\x00\x01"), "\x01\uffff\x02")
	if o != Order("\x02\x01") {
		t.Errorf("AddMapped = %q, want %q", o, "\x02\x01")
	}
}

func TestNarrow(t *testing.T) {
	type a struct{ x int }
	type b struct{ y int }
	if got := Narrow[*a](nil); got != nil {
		t.Errorf("Narrow(nil) = %v, want nil", got)
	}
	p := &a{1}
	if got := Narrow[*a](any(p)); got != p {
		t.Errorf("Narrow(p) = %v, want %v", got, p)
	}
	if msg, ok := trapMessage(func() { Narrow[*a](any(&b{2})) }); !ok || msg != "a value narrowed by its type does not have that type" {
		t.Errorf("Narrow of the wrong type: trap %q, %v", msg, ok)
	}
}
