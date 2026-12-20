package rt

import (
	"math"
	"testing"
)

// TestPowTable compares Pow with Node.js's x ** y (testdata/pow.json).
// Node.js calls the platform's C library, which is not always correctly
// rounded; Pow is (as far as double-double arithmetic can tell). So a case
// may differ by one ulp, as two good C libraries differ from each other,
// but only rarely, and never in a special case.
func TestPowTable(t *testing.T) {
	type powCase struct{ X, Y, Pow bitsNumber }
	cases := readTable[powCase](t, "pow.json")
	offByOne := 0
	for _, c := range cases {
		x, y, want := c.X.float(t), c.Y.float(t), c.Pow.float(t)
		got := Pow(x, y)
		if math.Float64bits(got) == math.Float64bits(want) || (got != got && want != want) {
			continue
		}
		finite := !math.IsInf(want, 0) && want == want && want != 0 && math.Abs(want) >= 0x1p-1022
		if finite && (got == math.Nextafter(want, math.Inf(1)) || got == math.Nextafter(want, math.Inf(-1))) {
			offByOne++
			t.Logf("%v ** %v: Node.js %v, Pow %v (one ulp)", x, y, want, got)
			continue
		}
		t.Errorf("%v ** %v = %v, want %v", x, y, got, want)
	}
	if limit := len(cases) / 200; offByOne > limit {
		t.Errorf("%d of %d cases differ by one ulp, want at most %d", offByOne, len(cases), limit)
	}
}

func TestPowSpecialCases(t *testing.T) {
	inf, nan := math.Inf(1), math.NaN()
	for _, c := range []struct{ x, y, want float64 }{
		// JavaScript differs from math.Pow (and from C99) here.
		{1, inf, nan}, {1, -inf, nan}, {-1, inf, nan}, {-1, -inf, nan}, {1, nan, nan},
		// Shared with IEEE 754.
		{nan, 0, 1}, {nan, math.Copysign(0, -1), 1}, {0, -1, inf}, {math.Copysign(0, -1), -1, -inf},
		{math.Copysign(0, -1), -2, inf}, {math.Copysign(0, -1), 3, math.Copysign(0, -1)}, {-inf, 3, -inf},
		{-inf, -3, math.Copysign(0, -1)}, {inf, -1, 0}, {2, inf, inf}, {0.5, inf, 0}, {0.5, -inf, inf},
		{-8, 1.0 / 3, nan}, {-2, 3, -8}, {-2, 1e300, inf}, {1e300, 2, inf}, {2, -1075, 0}, {2, -1074, 5e-324},
		// Results that math.Pow rounds differently.
		{2, 0.5, 1.4142135623730951}, {2, -0.5, 0.7071067811865476}, {2, 2.5, 5.656854249492381},
		{0.5, 1.5, 0.3535533905932738},
	} {
		got := Pow(c.x, c.y)
		if math.Float64bits(got) != math.Float64bits(c.want) && !(got != got && c.want != c.want) {
			t.Errorf("Pow(%v, %v) = %v, want %v", c.x, c.y, got, c.want)
		}
	}
}

// TestPowIntegers checks that integer powers that are exact doubles come out
// exactly.
func TestPowIntegers(t *testing.T) {
	for base := -20.0; base <= 20; base++ {
		want := 1.0
		for e := 0; e <= 12; e++ {
			if got := Pow(base, float64(e)); got != want {
				t.Errorf("Pow(%v, %d) = %v, want %v", base, e, got, want)
			}
			want *= base
		}
	}
	for e := -1074; e <= 1023; e++ {
		if got, want := Pow(2, float64(e)), math.Ldexp(1, e); got != want {
			t.Errorf("Pow(2, %d) = %v, want %v", e, got, want)
		}
	}
}

func TestNumAndVal(t *testing.T) {
	negZero := math.Copysign(0, -1)
	if got := -Num(0); math.Float64bits(got) != math.Float64bits(negZero) {
		t.Errorf("-Num(0) = %v, want -0", got)
	}
	if got := Num(1) / 0; !math.IsInf(got, 1) {
		t.Errorf("Num(1) / 0 = %v, want +Inf", got)
	}
	if got := Num(0.1) + 0.2; got != 0.30000000000000004 {
		t.Errorf("Num(0.1) + 0.2 = %v", got)
	}
	x := 1.0
	set := func() float64 { x = 10; return 0 }
	if got := Num(x) + set(); got != 1 {
		t.Errorf("Num(x) + f() read x after the call: %v", got)
	}
	s := "a"
	setS := func() string { s = "b"; return "" }
	if got := Val(s) + setS(); got != "a" {
		t.Errorf("Val(s) + f() read s after the call: %q", got)
	}
}
