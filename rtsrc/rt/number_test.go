package rt

import (
	"math"
	"strings"
	"testing"
)

func TestNumberToStringTable(t *testing.T) {
	type numberCase struct {
		Bits    bitsNumber
		String  string
		Inspect string
		Int32   int32
		Uint32  uint32
	}
	cases := readTable[numberCase](t, "numbers.json")
	for _, c := range cases {
		f := c.Bits.float(t)
		if got := NumberToString(f); got != c.String {
			t.Errorf("NumberToString(%v [%s]) = %q, want %q", f, c.Bits, got, c.String)
		}
		if got := inspectNumber(f); got != c.Inspect {
			t.Errorf("inspectNumber(%v [%s]) = %q, want %q", f, c.Bits, got, c.Inspect)
		}
		if got := ToInt32(f); got != c.Int32 {
			t.Errorf("ToInt32(%v [%s]) = %d, want %d", f, c.Bits, got, c.Int32)
		}
		if got := ToUint32(f); got != c.Uint32 {
			t.Errorf("ToUint32(%v [%s]) = %d, want %d", f, c.Bits, got, c.Uint32)
		}
	}
	if len(cases) < 500 {
		t.Errorf("numbers.json has %d cases, want at least 500", len(cases))
	}
}

// TestNumberToStringRequired checks that the table covers the values the
// acceptance criteria of WSL-T-0008 name, and spot-checks them.
func TestNumberToStringRequired(t *testing.T) {
	// Variables, so that Go computes 0.1 + 0.2 and 1 / 3 in float64 rather
	// than exactly as constants.
	tenth, fifth, one, three := 0.1, 0.2, 1.0, 3.0
	for _, c := range []struct {
		f    float64
		want string
	}{
		{0, "0"},
		{math.Copysign(0, -1), "0"},
		{math.NaN(), "NaN"},
		{math.Inf(1), "Infinity"},
		{math.Inf(-1), "-Infinity"},
		{1, "1"},
		{-1, "-1"},
		{123456789, "123456789"},
		{1 << 53, "9007199254740992"},
		{1<<53 + 2, "9007199254740994"},
		{1 << 64, "18446744073709552000"},
		{1e21, "1e+21"},
		{1e20, "100000000000000000000"},
		{1e-7, "1e-7"},
		{1.5e-7, "1.5e-7"},
		{-1e-7, "-1e-7"},
		{0.000001, "0.000001"},
		{0.1, "0.1"},
		{tenth + fifth, "0.30000000000000004"},
		{one / three, "0.3333333333333333"},
		{123e-20, "1.23e-18"},
		{1e300, "1e+300"},
		{5e-324, "5e-324"},
		{math.MaxFloat64, "1.7976931348623157e+308"},
		{123456789012345680000, "123456789012345680000"},
		{100, "100"},
		{1.5, "1.5"},
		{-1234.5678, "-1234.5678"},
	} {
		if got := NumberToString(c.f); got != c.want {
			t.Errorf("NumberToString(%v) = %q, want %q", c.f, got, c.want)
		}
	}
}

func TestToInt32(t *testing.T) {
	for _, c := range []struct {
		f    float64
		i    int32
		u    uint32
		name string
	}{
		{0, 0, 0, "0"},
		{math.Copysign(0, -1), 0, 0, "-0"},
		{math.NaN(), 0, 0, "NaN"},
		{math.Inf(1), 0, 0, "Infinity"},
		{math.Inf(-1), 0, 0, "-Infinity"},
		{1.9, 1, 1, "1.9"},
		{-1.9, -1, 4294967295, "-1.9"},
		{1 << 31, -1 << 31, 1 << 31, "2^31"},
		{-1 << 31, -1 << 31, 1 << 31, "-2^31"},
		{-1<<31 - 1, 1<<31 - 1, 1<<31 - 1, "-2^31-1"},
		{1 << 32, 0, 0, "2^32"},
		{1<<32 + 5, 5, 5, "2^32+5"},
		{-(1 << 32) - 5, -5, 4294967291, "-2^32-5"},
		{1e21, -559939584, 3735027712, "1e21"},
		{math.MaxFloat64, 0, 0, "MAX_VALUE"},
	} {
		if got := ToInt32(c.f); got != c.i {
			t.Errorf("ToInt32(%s) = %d, want %d", c.name, got, c.i)
		}
		if got := ToUint32(c.f); got != c.u {
			t.Errorf("ToUint32(%s) = %d, want %d", c.name, got, c.u)
		}
	}
}

func TestStringToNumber(t *testing.T) {
	negZero := math.Copysign(0, -1)
	for _, c := range []struct {
		s          string
		num, i, fl float64 // Number(s), parseInt(s), parseFloat(s)
	}{
		{"", 0, math.NaN(), math.NaN()},
		{"  ", 0, math.NaN(), math.NaN()},
		{"12", 12, 12, 12},
		{" 12 ", 12, 12, 12},
		{"\u00a0\u2028\ufeff12\u3000", 12, 12, 12},
		{"-0", negZero, negZero, negZero},
		{"0x10", 16, 16, 0},
		{"-0x10", math.NaN(), -16, negZero},
		{"0b101", 5, 0, 0},
		{"0o17", 15, 0, 0},
		{"1e3", 1000, 1, 1000},
		{"1e", math.NaN(), 1, 1},
		{".5", 0.5, math.NaN(), 0.5},
		{"5.", 5, 5, 5},
		{".", math.NaN(), math.NaN(), math.NaN()},
		{"-Infinity", math.Inf(-1), math.NaN(), math.Inf(-1)},
		{"Infinityx", math.NaN(), math.NaN(), math.Inf(1)},
		{"1e400", math.Inf(1), 1, math.Inf(1)},
		{"3.7x", math.NaN(), 3, 3.7},
		{"0x20000000000001", 1 << 53, 1 << 53, 0},
		{"0x20000000000003", 1<<53 + 4, 1<<53 + 4, 0},
	} {
		check := func(name string, got, want float64) {
			t.Helper()
			if !(got == want && math.Signbit(got) == math.Signbit(want)) && !(got != got && want != want) {
				t.Errorf("%s(%q) = %v, want %v", name, c.s, got, want)
			}
		}
		check("StringToNumber", StringToNumber(c.s), c.num)
		check("ParseInt", ParseInt(c.s, 0), c.i)
		check("ParseFloat", ParseFloat(c.s), c.fl)
	}
}

func BenchmarkNumberToString(b *testing.B) {
	tenth, fifth := 0.1, 0.2
	for _, f := range []float64{42, tenth + fifth, 1e21} {
		b.Run(strings.ReplaceAll(NumberToString(f), ".", "_"), func(b *testing.B) {
			for b.Loop() {
				NumberToString(f)
			}
		})
	}
}

func TestTruthy(t *testing.T) {
	for _, c := range []struct {
		x    float64
		want bool
	}{
		{0, false}, {math.Copysign(0, -1), false}, {math.NaN(), false},
		{1, true}, {-1, true}, {math.Inf(1), true}, {math.Inf(-1), true},
		{5e-324, true}, {-5e-324, true}, {math.MaxFloat64, true},
	} {
		if got := Truthy(c.x); got != c.want {
			t.Errorf("Truthy(%v) = %v, want %v", c.x, got, c.want)
		}
	}
}
