package rt

import (
	"errors"
	"math"
	"testing"
)

func TestMixed(t *testing.T) {
	type point struct{ x float64 }
	for _, c := range []struct {
		v    any
		want string
	}{
		{1.5, "number"}, {nan(), "number"}, {"", "string"}, {false, "boolean"},
		{nil, "undefined"}, {Undefined, "undefined"}, {Null, "object"},
		{func() {}, "function"}, {Function{Name: "m"}, "function"},
		{NewArray(1.0), "object"}, {&point{}, "object"}, {NewError("m"), "object"},
		{errors.New("go"), "object"},
	} {
		if got := TypeOf(c.v); got != c.want {
			t.Errorf("TypeOf(%#v) = %q, want %q", c.v, got, c.want)
		}
	}
	if TypeOfNullish(NullishNull[float64](), "number") != "object" || TypeOfNullish(NullishUndefined[float64](), "number") != "undefined" ||
		TypeOfNullish(NullishOf(1.0), "number") != "number" || TypeOfPresent(false, "string", "undefined") != "undefined" {
		t.Error("TypeOfNullish or TypeOfPresent")
	}

	// == on values of a mixed union is ===.
	vals := []any{1.0, "1", true, nil, Null, nan(), negZero(), 0.0}
	for i, a := range vals {
		for j, b := range vals {
			want := i == j && i != 5 || i+j == 13 && (i == 6 || i == 7)
			if got := a == b; got != want {
				t.Errorf("%#v == %#v is %v", a, b, got)
			}
		}
	}

	if Unbox[string]("s") != "s" || UnboxOpt[float64](nil) != None[float64]() || UnboxOpt[float64](Null) != None[float64]() ||
		UnboxOpt[float64](2.0) != Some(2.0) || UnboxNullish[bool](Null) != NullishNull[bool]() ||
		UnboxNullish[bool](nil) != NullishUndefined[bool]() || UnboxNullish[bool](true) != NullishOf(true) {
		t.Error("Unbox")
	}
	if got, _ := trapMessage(func() { Unbox[string](1.0) }); got != "a value narrowed by its type does not have that type" {
		t.Errorf("Unbox trap %q", got)
	}
	if OptAny(None[float64]()) != nil || OptAny(Some(1.0)) != 1.0 || NullOptAny(None[string]()) != Null ||
		NullishAny(NullishNull[string]()) != Null || NullishAny(NullishUndefined[string]()) != nil || NullishAny(NullishOf("a")) != "a" {
		t.Error("OptAny, NullOptAny or NullishAny")
	}
	for v, want := range map[any]string{nil: "undefined", Null: "null", 1e21: "1e+21", "s": "s", false: "false"} {
		if got := AnyToString(v); got != want {
			t.Errorf("AnyToString(%#v) = %q", v, got)
		}
	}
	for _, v := range []any{nil, Null, 0.0, negZero(), nan(), "", false} {
		if TruthyAny(v) {
			t.Errorf("%#v is truthy", v)
		}
	}
	for _, v := range []any{1.0, "0", true, math.Inf(-1)} {
		if !TruthyAny(v) {
			t.Errorf("%#v is falsy", v)
		}
	}
	if !IsNullish(nil) || !IsNullish(Null) || IsNullish(0.0) || IsNullish("") {
		t.Error("IsNullish")
	}
}
