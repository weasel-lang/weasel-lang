package rt

import (
	"strings"
	"testing"
)

func TestNullish(t *testing.T) {
	present, null, undef := NullishOf(1.5), NullishNull[float64](), NullishUndefined[float64]()
	var zero Nullish[float64]
	if zero != undef || !zero.IsUndefined() {
		t.Error("the zero Nullish must be undefined")
	}
	for _, c := range []struct {
		n                   Nullish[float64]
		present, null, unde bool
	}{{present, true, false, false}, {null, false, true, false}, {undef, false, false, true}} {
		if c.n.IsPresent() != c.present || c.n.IsNull() != c.null || c.n.IsUndefined() != c.unde {
			t.Errorf("%#v: states %v %v %v", c.n, c.n.IsPresent(), c.n.IsNull(), c.n.IsUndefined())
		}
	}
	// == is JavaScript's ===: null !== undefined, NaN !== NaN, -0 === 0.
	if null == undef || present != NullishOf(1.5) || NullishOf(nan()) == NullishOf(nan()) || NullishOf(negZero()) != NullishOf(0.0) {
		t.Error("== on Nullish differs from ===")
	}
	if present.Value() != 1.5 || null.ValueOr(7) != 7 || undef.ValueOr(7) != 7 {
		t.Error("Value or ValueOr")
	}
	if v, ok := present.Get(); !ok || v != 1.5 {
		t.Error("Get")
	}
	if present.Opt() != Some(1.5) || null.Opt() != None[float64]() || undef.Opt() != None[float64]() {
		t.Error("Opt")
	}
	if Some(2.0).OrNull() != NullishOf(2.0) || None[float64]().OrNull() != null || None[float64]().OrUndefined() != undef {
		t.Error("OrNull or OrUndefined")
	}
	if got, _ := trapMessage(func() { null.Value() }); got != "read of an absent value (null)" {
		t.Errorf("null.Value() trap %q", got)
	}
	if got, _ := trapMessage(func() { undef.Value() }); got != "read of an absent value (undefined)" {
		t.Errorf("undefined.Value() trap %q", got)
	}
}

func TestRefOrNull(t *testing.T) {
	xs := NewArray(1.0)
	var none *Array[float64]
	if RefOrNull(xs) != NullishOf(xs) || RefOrNull(none) != NullishNull[*Array[float64]]() || RefOrUndefined(none) != NullishUndefined[*Array[float64]]() {
		t.Error("RefOrNull or RefOrUndefined on arrays")
	}
	var f func()
	if !RefOrNull(f).IsNull() || !RefOrUndefined(f).IsUndefined() || !RefOrNull(func() {}).IsPresent() {
		t.Error("RefOrNull or RefOrUndefined on functions")
	}
	ys := NewArray(Some(1.0), None[float64]())
	if NullOptElem(ys.Get(0)) != NullishOf(1.0) || !NullOptElem(ys.Get(1)).IsNull() || !NullOptElem(ys.Get(2)).IsUndefined() {
		t.Error("NullOptElem")
	}
	zs := NewArray(xs, none)
	if NullRefElem(zs.Get(0)) != NullishOf(xs) || !NullRefElem(zs.Get(1)).IsNull() || !NullRefElem(zs.Get(2)).IsUndefined() {
		t.Error("NullRefElem")
	}
}

// TestConsoleNull checks how null and undefined print, alone, in Opt and
// Nullish values, in arrays, and as WithNulls marks them.
func TestConsoleNull(t *testing.T) {
	stdout, _ := captureOutput(t)
	var noArray *Array[float64]
	nested := NewArray(NewArray(Some(1.0), None[float64]()), nil)
	ConsoleLog(Null, Undefined, None[float64](), WithNulls(None[float64](), 0), NullishNull[string](), NullishUndefined[bool](), NullishOf("s"))
	ConsoleLog(noArray, WithNulls(noArray, 0), NewArray(Some(1.0), None[float64]()), WithNulls(NewArray(Some(1.0), None[float64]()), 1))
	ConsoleLog(nested, WithNulls(nested, 1), WithNulls(nested, 2), WithNulls(nested, 1, 2))
	ConsoleLog(NewArray(NullishNull[float64](), NullishUndefined[float64](), NullishOf(-0.0*negZero())))
	ConsoleLog("%s %d %i %f %j|", Null, WithNulls(None[float64](), 0), Null, Null, Null)
	ConsoleLog(NullishOf(NewArray(NullishNull[string]())), WithNulls(NullishOf(NewArray(None[string]())), 1))
	stdio.flush()
	want := strings.Join([]string{
		"null undefined undefined null null undefined s",
		"undefined null [ 1, undefined ] [ 1, null ]",
		"[ [ 1, undefined ], undefined ] [ [ 1, undefined ], null ] [ [ 1, null ], undefined ] [ [ 1, null ], null ]",
		"[ null, undefined, -0 ]",
		"null 0 NaN NaN null|",
		"[ null ] [ null ]",
	}, "\n") + "\n"
	if got := stdout.String(); got != want {
		t.Errorf("stdout:\n got %q\nwant %q", got, want)
	}
}

// TestDisplayWidthTrap checks that laying out an array of more than six
// entries with a character whose display width the runtime does not know
// traps, and that fewer entries need no width.
func TestDisplayWidthTrap(t *testing.T) {
	captureOutput(t)
	few := NewArray("日本", "a")
	if got, _ := trapMessage(func() { ConsoleLog(few) }); got != "" {
		t.Errorf("printing %d entries trapped: %s", few.jsLen(), got)
	}
	many := NewArray("a", "b", "c", "d", "e", "f", "日本")
	want := "printing an array of more than 6 elements that holds the character U+65E5 is not supported yet: Node.js lays it out by the character's display width"
	if got, _ := trapMessage(func() { ConsoleLog(many) }); got != want {
		t.Errorf("trap %q, want %q", got, want)
	}
	if got := displayWidth("e\u0301\u00ad\u00a0Ж\x7f\n"); got != 4 {
		t.Errorf("displayWidth = %d, want 4", got)
	}
}

func nan() float64 {
	z := 0.0
	return z / z
}

func negZero() float64 {
	z := 0.0
	return -z
}
