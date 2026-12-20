package rt

import (
	"math"
	"math/rand/v2"
)

// The functions of JavaScript's Math and Number whose results Go
// reproduces exactly. Math.floor, ceil, trunc, abs and sqrt need no
// function here: generated code calls math.Floor, math.Ceil, math.Trunc,
// math.Abs and math.Sqrt, which give the same results, -0 and NaN included
// (sqrt is correctly rounded in both). Math.pow is Pow, the same operation
// as ** in V8. Math.min and Math.max with at least one argument and no
// spread are Go's built-in min and max, which treat NaN and -0 exactly as
// JavaScript does.

// MathRound is JavaScript's Math.round(x): the integer closest to x, the
// one toward +Infinity at a tie, keeping -0 (Math.round(-0.4) and
// Math.round(-0.5) are -0). It is computed as V8 computes it, ceil(x), less
// 1 if that is more than 1/2 above x, which is exact: floor(x + 0.5) is not,
// since x + 0.5 rounds for 0.49999999999999994 and for odd integers above
// 2^52.
func MathRound(x float64) float64 {
	r := math.Ceil(x)
	if r-0.5 > x {
		r--
	}
	return r
}

// MathSign is JavaScript's Math.sign(x): 1 for a positive x, -1 for a
// negative one, and x itself for 0, -0 and NaN.
func MathSign(x float64) float64 {
	switch {
	case x > 0:
		return 1
	case x < 0:
		return -1
	}
	return x
}

// MathMin is JavaScript's Math.min(...xs): the least of xs, NaN if any is
// NaN, with -0 less than +0, and +Infinity for no argument. Generated code
// calls it where the arguments include a spread or there are none.
func MathMin(xs ...float64) float64 {
	r := math.Inf(1)
	for _, x := range xs {
		r = min(r, x)
	}
	return r
}

// MathMax is JavaScript's Math.max(...xs): the greatest of xs, NaN if any
// is NaN, with +0 greater than -0, and -Infinity for no argument.
func MathMax(xs ...float64) float64 {
	r := math.Inf(-1)
	for _, x := range xs {
		r = max(r, x)
	}
	return r
}

// MathHypot is JavaScript's Math.hypot(...xs), the square root of the sum
// of the squares, computed as V8 computes it (MathHypot in V8's
// src/builtins/math.tq), so that the result is the same to the last bit:
// +Infinity if any argument is infinite, else NaN if any is NaN, else 0 if
// all are zero (or there are none); otherwise the arguments are divided by
// the largest magnitude, their squares are added with Kahan summation in
// argument order, and the square root of the sum is multiplied by the
// largest magnitude. Go's math.Hypot uses another formula and differs from
// it in the last bit for about one pair in a thousand.
func MathHypot(xs ...float64) float64 {
	var nan bool
	var largest float64
	for _, x := range xs {
		if x != x {
			nan = true
		} else {
			largest = max(largest, math.Abs(x))
		}
	}
	switch {
	case math.IsInf(largest, 1):
		return largest
	case nan:
		return math.NaN()
	case largest == 0:
		return 0
	}
	var sum, compensation float64
	for _, x := range xs {
		n := math.Abs(x) / largest
		// The conversion rounds the product, so that Go does not fuse it
		// with the subtraction into a multiply-add, which V8 does not use.
		summand := float64(n*n) - compensation
		preliminary := sum + summand
		compensation = (preliminary - sum) - summand
		sum = preliminary
	}
	return math.Sqrt(sum) * largest
}

// MathRandom is JavaScript's Math.random(): a pseudo-random number in
// [0, 1), uniformly distributed. Its sequence is not V8's, and its seed is
// random, so programs can only rely on its range.
func MathRandom() float64 { return rand.Float64() }

// IsNaN is JavaScript's Number.isNaN(x), and isNaN(x) for a number x.
func IsNaN(x float64) bool { return x != x }

// IsFinite is JavaScript's Number.isFinite(x), and isFinite(x) for a number
// x: false for NaN and the infinities.
func IsFinite(x float64) bool { return x == x && !math.IsInf(x, 0) }

// IsInteger is JavaScript's Number.isInteger(x) for a number x: whether it
// is finite and has no fractional part (-0 is an integer).
func IsInteger(x float64) bool { return IsFinite(x) && x == math.Trunc(x) }

// IsSafeInteger is JavaScript's Number.isSafeInteger(x) for a number x:
// whether it is an integer of magnitude at most 2^53 - 1, which a double
// holds exactly together with its neighbours.
func IsSafeInteger(x float64) bool { return IsInteger(x) && math.Abs(x) <= 1<<53-1 }
