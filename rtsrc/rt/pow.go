package rt

import "math"

// Pow returns x ** y, JavaScript's exponentiation (Number::exponentiate).
//
// ECMAScript leaves the accuracy of ** to the implementation. V8 calls the
// platform's C library (std::pow), whose results on current platforms (macOS
// libm, glibc 2.28 and later) are within about 0.52 ulp: almost always the
// correctly rounded result. Go's math.Pow is less accurate: it differs from
// Node.js in about half of the cases with a non-integer exponent (2 ** 0.5
// is 1.414213562373095 in Go and 1.4142135623730951 in Node.js). Pow
// therefore computes x ** y as exp(y·ln x) in double-double arithmetic
// (about 104 bits) and rounds once, which gives the correctly rounded result
// except in cases too rare to construct (and for subnormal results, which are
// rounded from the high part only). It agrees with Node.js as often as two
// good C libraries agree with each other: the reference table
// (testdata/pow.json) records the few cases where Node.js's result is not
// the correctly rounded one.
//
// The special cases are JavaScript's: x ** ±0 is 1 even for NaN, other
// operations on NaN give NaN, and 1 ** ±Infinity and (-1) ** ±Infinity are
// NaN (math.Pow gives 1).
func Pow(x, y float64) float64 {
	switch {
	case y == 0:
		return 1
	case x != x || y != y:
		return math.NaN()
	case math.IsInf(y, 0):
		ax := math.Abs(x)
		switch {
		case ax == 1:
			return math.NaN()
		case (ax > 1) == (y > 0):
			return math.Inf(1)
		}
		return 0
	case x == 0 || math.IsInf(x, 0):
		return math.Pow(x, y) // the IEEE 754 special cases, as JavaScript's
	case y == 1:
		return x
	case y == 2:
		return x * x // correctly rounded
	case y == 0.5 && x > 0:
		return math.Sqrt(x) // correctly rounded
	}
	sign := 1.0
	if x < 0 {
		if y != math.Trunc(y) {
			return math.NaN() // a negative number to a non-integer power
		}
		if math.Abs(y) < 1<<53 && math.Mod(y, 2) != 0 {
			sign = -1 // an odd power
		}
		x = -x
	}
	if x == 1 {
		return sign
	}
	t := ddMulFloat(ddLog(x), y)
	switch {
	case t.hi != t.hi:
		return math.NaN()
	case t.hi > 710:
		return sign * math.Inf(1)
	case t.hi < -746:
		return sign * 0
	}
	return sign * ddExp(t)
}

// dd is a double-double number: the unevaluated sum hi + lo, with
// |lo| <= ulp(hi)/2, which carries about 106 bits of precision. The
// algorithms are the classic ones (Dekker, Knuth; see Hida, Li and Bailey,
// "Library for Double-Double and Quad-Double Arithmetic", 2007).
//
// They rely on every operation being rounded as written. Go may fuse a
// multiplication and an addition into one FMA instruction (it does on
// arm64), possibly differently where the same expression is used twice
// after inlining; the explicit float64 conversions forbid that.
type dd struct{ hi, lo float64 }

// ddLn2 is ln 2 as a double-double.
var ddLn2 = dd{6.93147180559945286227e-01, 2.31904681384629955842e-17}

// twoSum returns a + b exactly, as the rounded sum and its error.
func twoSum(a, b float64) dd {
	s := a + b
	bb := s - a
	return dd{s, (a - (s - bb)) + (b - bb)}
}

// quickTwoSum is twoSum for |a| >= |b|.
func quickTwoSum(a, b float64) dd {
	s := a + b
	return dd{s, b - (s - a)}
}

// twoProd returns a * b exactly, as the rounded product and its error.
func twoProd(a, b float64) dd {
	p := float64(a * b)
	return dd{p, math.FMA(a, b, -p)}
}

func ddAdd(a, b dd) dd {
	s := twoSum(a.hi, b.hi)
	t := twoSum(a.lo, b.lo)
	s = quickTwoSum(s.hi, s.lo+t.hi)
	return quickTwoSum(s.hi, s.lo+t.lo)
}

func ddMul(a, b dd) dd {
	p := twoProd(a.hi, b.hi)
	return quickTwoSum(p.hi, p.lo+(float64(a.hi*b.lo)+float64(a.lo*b.hi)))
}

func ddMulFloat(a dd, b float64) dd {
	p := twoProd(a.hi, b)
	return quickTwoSum(p.hi, p.lo+float64(a.lo*b))
}

func ddDivFloat(a dd, b float64) dd {
	q1 := a.hi / b
	p := twoProd(q1, b)
	s := twoSum(a.hi, -p.hi)
	q2 := (s.hi + (s.lo - p.lo + a.lo)) / b
	return quickTwoSum(q1, q2)
}

func ddDiv(a, b dd) dd {
	q1 := a.hi / b.hi
	r := ddAdd(a, ddMulFloat(b, -q1))
	q2 := r.hi / b.hi
	r = ddAdd(r, ddMulFloat(b, -q2))
	q3 := r.hi / b.hi
	return ddAdd(quickTwoSum(q1, q2), dd{q3, 0})
}

// ddLog returns ln x for a finite x > 0: x = m·2^e with m in [√½, √2), and
// ln m = 2·atanh(s) = 2·(s + s³/3 + s⁵/5 + …) with s = (m-1)/(m+1),
// |s| <= 0.172.
func ddLog(x float64) dd {
	m, e := math.Frexp(x)
	if m < math.Sqrt2/2 {
		m *= 2
		e--
	}
	s := ddDiv(dd{m - 1, 0}, twoSum(m, 1)) // m - 1 is exact
	s2 := ddMul(s, s)
	sum, term := s, s
	for k := 3; k < 100; k += 2 {
		term = ddMul(term, s2)
		add := ddDivFloat(term, float64(k))
		sum = ddAdd(sum, add)
		if math.Abs(add.hi) <= 0x1p-110*math.Abs(sum.hi) {
			break
		}
	}
	return ddAdd(ddMulFloat(sum, 2), ddMulFloat(ddLn2, float64(e)))
}

// ddExp returns e^t rounded to a float64, for -746 <= t <= 710:
// t = k·ln 2 + r with |r| <= (ln 2)/2, and e^r by its Taylor series.
func ddExp(t dd) float64 {
	k := math.Round(t.hi / ddLn2.hi)
	r := ddAdd(t, ddMulFloat(ddLn2, -k))
	sum, term := dd{1, 0}, dd{1, 0}
	for n := 1; n < 100; n++ {
		term = ddDivFloat(ddMul(term, r), float64(n))
		sum = ddAdd(sum, term)
		if math.Abs(term.hi) <= 0x1p-110 {
			break
		}
	}
	// sum.hi is sum rounded to a float64; scaling by 2^k is exact unless
	// the result is subnormal.
	return math.Ldexp(sum.hi, int(k))
}
