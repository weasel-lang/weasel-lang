package rt

import (
	"math"
	"testing"
)

// numCase is a case of testdata/numconv.json.
type numCase struct {
	Op    string
	Args  []jsArg
	Out   *jsArg
	Error string
	Arch  string
}

// sameNumber reports whether a and b are the same number: the same bits,
// or both NaN.
func sameNumber(a, b float64) bool {
	return math.Float64bits(a) == math.Float64bits(b) || a != a && b != b
}

// TestNumConvTable applies the conversions and Math functions of
// testdata/numconv.json as generated code calls them (Math.floor, ceil,
// trunc, abs and sqrt are the functions of package math, Math.min and
// Math.max with arguments Go's min and max as well as MathMin and MathMax)
// and compares the result with Node.js's, to the bit. Where Node.js throws
// a RangeError, the function must throw one with the same message.
func TestNumConvTable(t *testing.T) {
	for i, c := range readTable[numCase](t, "numconv.json") {
		args := make([]any, len(c.Args))
		nums := make([]float64, 0, len(c.Args))
		for j, a := range c.Args {
			args[j] = a.value(t)
			if f, ok := args[j].(float64); ok {
				nums = append(nums, f)
			}
		}
		var out any
		thrown, threw := thrownError(func() {
			switch c.Op {
			case "Number":
				out = StringToNumber(args[0].(string))
			case "parseFloat":
				out = ParseFloat(args[0].(string))
			case "parseInt":
				radix := 0.0
				if len(args) > 1 {
					radix = args[1].(float64)
				}
				if c.Arch != "" {
					// Node.js's result depends on its architecture; compute
					// the one of the architecture that made the table.
					out = parseIntFor(args[0].(string), radix, c.Arch != "x64" && c.Arch != "ia32")
				} else {
					out = ParseInt(args[0].(string), radix)
				}
			case "toFixed":
				out = ToFixed(nums[0], nums[1])
			case "round":
				out = MathRound(nums[0])
			case "floor":
				out = math.Floor(nums[0])
			case "ceil":
				out = math.Ceil(nums[0])
			case "trunc":
				out = math.Trunc(nums[0])
			case "abs":
				out = math.Abs(nums[0])
			case "sign":
				out = MathSign(nums[0])
			case "sqrt":
				out = math.Sqrt(nums[0])
			case "min", "max":
				f := MathMin
				if c.Op == "max" {
					f = MathMax
				}
				out = f(nums...)
				if len(nums) > 0 {
					builtin := nums[0]
					for _, x := range nums[1:] {
						if c.Op == "min" {
							builtin = min(builtin, x)
						} else {
							builtin = max(builtin, x)
						}
					}
					if !sameNumber(builtin, out.(float64)) {
						t.Errorf("case %d: Go's %s%v = %v, MathMin/MathMax %v", i, c.Op, nums, builtin, out)
					}
				}
			case "hypot":
				out = MathHypot(nums...)
			default:
				t.Fatalf("case %d: unknown op %q", i, c.Op)
			}
		})
		switch {
		case c.Error != "":
			if !threw || thrown.String() != c.Error {
				t.Errorf("case %d: %s%v: got %v (exception %v), want the exception %q", i, c.Op, args, out, thrown, c.Error)
			}
		case threw:
			t.Errorf("case %d: %s%v threw %s", i, c.Op, args, thrown)
		case c.Out == nil:
			t.Errorf("case %d: no result", i)
		default:
			want := c.Out.value(t)
			if w, ok := want.(float64); ok {
				if got, ok := out.(float64); !ok || !sameNumber(got, w) {
					t.Errorf("case %d: %s%v = %v, want %v", i, c.Op, args, out, w)
				}
			} else if out != want {
				t.Errorf("case %d: %s%v = %q, want %q", i, c.Op, args, out, want)
			}
		}
	}
}

func TestMathRandom(t *testing.T) {
	seen := map[float64]bool{}
	for range 1000 {
		x := MathRandom()
		if !(x >= 0 && x < 1) {
			t.Fatalf("MathRandom() = %v, not in [0, 1)", x)
		}
		seen[x] = true
	}
	if len(seen) < 990 {
		t.Errorf("MathRandom gave only %d distinct values in 1000 calls", len(seen))
	}
}

func TestNumberPredicates(t *testing.T) {
	negZero := math.Copysign(0, -1)
	for _, c := range []struct {
		x                                   float64
		isNaN, finite, integer, safeInteger bool
	}{
		{0, false, true, true, true},
		{negZero, false, true, true, true},
		{1.5, false, true, false, false},
		{math.NaN(), true, false, false, false},
		{math.Inf(1), false, false, false, false},
		{math.Inf(-1), false, false, false, false},
		{1<<53 - 1, false, true, true, true},
		{-(1<<53 - 1), false, true, true, true},
		{1 << 53, false, true, true, false},
		{1e300, false, true, true, false},
		{5e-324, false, true, false, false},
		{math.MaxFloat64, false, true, true, false},
	} {
		if IsNaN(c.x) != c.isNaN || IsFinite(c.x) != c.finite || IsInteger(c.x) != c.integer || IsSafeInteger(c.x) != c.safeInteger {
			t.Errorf("%v: IsNaN %v, IsFinite %v, IsInteger %v, IsSafeInteger %v; want %v %v %v %v", c.x,
				IsNaN(c.x), IsFinite(c.x), IsInteger(c.x), IsSafeInteger(c.x), c.isNaN, c.finite, c.integer, c.safeInteger)
		}
	}
}
