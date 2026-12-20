package rt

import (
	"bytes"
	"math"
	"math/big"
	"runtime"
	"strconv"
	"strings"
	"unicode/utf8"
)

// NumberToString converts a number to a string as JavaScript's String(x)
// does: the ECMAScript algorithm Number::toString(x, 10).
//
// NaN gives "NaN", both zeros give "0", and the infinities give "Infinity"
// and "-Infinity". Other values use the shortest decimal digits that read back
// as the same number, written as an integer or a decimal fraction when the
// decimal exponent is in -6..20, and in exponent form ("1e+21", "1.5e-7")
// otherwise.
func NumberToString(f float64) string {
	var buf [32]byte
	return string(appendNumber(buf[:0], f))
}

// appendNumber appends NumberToString(f) to dst.
func appendNumber(dst []byte, f float64) []byte {
	switch {
	case f != f:
		return append(dst, "NaN"...)
	case f == 0:
		return append(dst, '0')
	case math.IsInf(f, 1):
		return append(dst, "Infinity"...)
	case math.IsInf(f, -1):
		return append(dst, "-Infinity"...)
	}
	// Integers below 2^53 are their own shortest representation.
	if math.Abs(f) < 1<<53 && f == math.Trunc(f) {
		return strconv.AppendInt(dst, int64(f), 10)
	}
	if f < 0 {
		dst = append(dst, '-')
		f = -f
	}

	// The shortest round-trip digits, formatted as "d.ddde±x" or "de±x".
	var buf [32]byte
	e := strconv.AppendFloat(buf[:0], f, 'e', -1, 64)
	ePos := bytes.IndexByte(e, 'e')
	exp := 0
	for _, c := range e[ePos+2:] {
		exp = exp*10 + int(c-'0')
	}
	if e[ePos+1] == '-' {
		exp = -exp
	}
	// The k significant digits: drop the decimal point.
	digits := e[:ePos]
	if len(digits) > 1 {
		digits = append(digits[:1], digits[2:]...)
	}
	k := len(digits)
	n := exp + 1 // the value is 0.digits × 10^n

	switch {
	case k <= n && n <= 21:
		dst = append(dst, digits...)
		for range n - k {
			dst = append(dst, '0')
		}
	case 0 < n && n <= 21:
		dst = append(dst, digits[:n]...)
		dst = append(dst, '.')
		dst = append(dst, digits[n:]...)
	case -6 < n && n <= 0:
		dst = append(dst, "0."...)
		for range -n {
			dst = append(dst, '0')
		}
		dst = append(dst, digits...)
	default:
		dst = append(dst, digits[0])
		if k > 1 {
			dst = append(dst, '.')
			dst = append(dst, digits[1:]...)
		}
		dst = append(dst, 'e')
		if n-1 >= 0 {
			dst = append(dst, '+')
		}
		dst = strconv.AppendInt(dst, int64(n-1), 10)
	}
	return dst
}

// ToUint32 converts a number to an unsigned 32-bit integer, the ECMAScript
// abstract operation ToUint32 used by >>>: NaN and the infinities become 0,
// and other values are truncated towards zero and taken modulo 2^32.
func ToUint32(f float64) uint32 {
	if f != f || math.IsInf(f, 0) {
		return 0
	}
	t := math.Trunc(f)
	if t >= 0 && t < 1<<32 {
		return uint32(t)
	}
	if t < 0 && t >= -(1<<31) {
		return uint32(int32(t))
	}
	m := math.Mod(t, 1<<32) // exact
	if m < 0 {
		m += 1 << 32
	}
	return uint32(m)
}

// ToInt32 converts a number to a signed 32-bit integer, the ECMAScript
// abstract operation ToInt32 used by the bitwise operators: ToUint32,
// reinterpreted as two's complement.
func ToInt32(f float64) int32 { return int32(ToUint32(f)) }

// isJSSpace reports whether r is a StrWhiteSpaceChar: JavaScript white space
// or a line terminator, the characters that Number() and parseInt() skip.
func isJSSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xA0, 0x1680, 0x2028, 0x2029, 0x202F, 0x205F, 0x3000, 0xFEFF:
		return true
	}
	return r >= 0x2000 && r <= 0x200A
}

// trimJSSpaceLeft removes leading StrWhiteSpaceChars from s.
func trimJSSpaceLeft(s string) string {
	for len(s) > 0 {
		r, size := utf8.DecodeRuneInString(s)
		if !isJSSpace(r) {
			break
		}
		s = s[size:]
	}
	return s
}

// trimJSSpace removes leading and trailing StrWhiteSpaceChars from s.
func trimJSSpace(s string) string {
	s = trimJSSpaceLeft(s)
	for len(s) > 0 {
		r, size := utf8.DecodeLastRuneInString(s)
		if !isJSSpace(r) {
			break
		}
		s = s[:len(s)-size]
	}
	return s
}

// digitVal returns the value of the ASCII digit or letter c, or 99.
func digitVal(c byte) int {
	switch {
	case '0' <= c && c <= '9':
		return int(c - '0')
	case 'a' <= c && c <= 'z':
		return int(c-'a') + 10
	case 'A' <= c && c <= 'Z':
		return int(c-'A') + 10
	}
	return 99
}

// radixDigits returns the length of the longest prefix of s made of digits in
// the given radix.
func radixDigits(s string, radix int) int {
	i := 0
	for i < len(s) && digitVal(s[i]) < radix {
		i++
	}
	return i
}

// radixValue returns the value of the non-empty digit string s in the
// given radix, a power of two, rounded to the nearest number (ties to even),
// as V8 computes it for a binary, octal or hexadecimal literal in Number(s)
// and for parseInt with a radix that is a power of two.
func radixValue(s string, radix int) float64 {
	var v uint64
	for i := 0; i < len(s); i++ {
		v = v*uint64(radix) + uint64(digitVal(s[i]))
		if v >= 1<<53 { // more bits than a double holds: round exactly
			b, _ := new(big.Int).SetString(s, radix)
			f, _ := new(big.Float).SetInt(b).Float64()
			return f
		}
	}
	return float64(v)
}

// decimalPrefix returns the length of the longest prefix of s that is a
// StrUnsignedDecimalLiteral other than Infinity: digits with an optional
// fraction and exponent, with at least one digit before the exponent.
func decimalPrefix(s string) int {
	i := radixDigits(s, 10)
	mantDigits := i
	if i < len(s) && s[i] == '.' {
		f := radixDigits(s[i+1:], 10)
		mantDigits += f
		if mantDigits > 0 {
			i += 1 + f
		}
	}
	if mantDigits == 0 {
		return 0
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		j := i + 1
		if j < len(s) && (s[j] == '+' || s[j] == '-') {
			j++
		}
		if d := radixDigits(s[j:], 10); d > 0 {
			i = j + d
		}
	}
	return i
}

// parseDecimal parses a string accepted by decimalPrefix, with an optional
// sign, to the nearest number, as V8 does. Overflow gives an infinity and
// underflow zero, as in JavaScript.
func parseDecimal(s string) float64 {
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

// StringToNumber converts a string to a number as JavaScript's Number(s)
// does (the abstract operation StringToNumber): white space and line
// terminators are trimmed, the empty string is 0, a binary, octal or
// hexadecimal literal (0b, 0o, 0x, without a sign) is an integer,
// Infinity may have a sign, and anything that is not entirely a numeric
// literal is NaN ("1_000", "1e", "0x" and "infinity" included).
func StringToNumber(s string) float64 {
	s = trimJSSpace(s)
	if s == "" {
		return 0
	}
	if len(s) > 2 && s[0] == '0' {
		radix := 0
		switch s[1] {
		case 'x', 'X':
			radix = 16
		case 'o', 'O':
			radix = 8
		case 'b', 'B':
			radix = 2
		}
		if radix != 0 {
			if radixDigits(s[2:], radix) != len(s)-2 {
				return math.NaN()
			}
			return radixValue(s[2:], radix)
		}
	}
	body := s
	if s[0] == '+' || s[0] == '-' {
		body = s[1:]
	}
	if body == "Infinity" {
		if s[0] == '-' {
			return math.Inf(-1)
		}
		return math.Inf(1)
	}
	if decimalPrefix(body) != len(body) || len(body) == 0 {
		return math.NaN()
	}
	return parseDecimal(s)
}

// ParseInt is JavaScript's parseInt(s, radix); generated code passes 0 for
// an omitted radix, which the specification treats alike (ToInt32 of
// undefined is 0). Leading white space is skipped, a sign is allowed, a
// radix of 0 means 10, or 16 if the digits start with 0x or 0X (which a
// radix of 16 also allows), a radix outside 2 to 36 gives NaN, and parsing
// stops at the first character that is not a digit in the radix; no digit
// at all gives NaN. "-0" gives -0.
//
// The value of the digits is computed as V8 computes it. For radix 10 and
// the powers of two it is the nearest number (V8 reads decimal digits with
// its strtod). For the other radixes the specification allows an
// approximation beyond 20 significant digits, and V8 accumulates the digits
// in chunks (see parseIntOther), which this does exactly as V8 does.
func ParseInt(s string, radix float64) float64 {
	return parseIntFor(s, radix, fusedParseInt)
}

// parseIntFor is ParseInt for an architecture on which V8 does (fused) or
// does not use a fused multiply-add in parseIntOther.
func parseIntFor(s string, radix float64, fused bool) float64 {
	r := ToInt32(radix)
	s = trimJSSpaceLeft(s)
	neg := false
	if s != "" && (s[0] == '+' || s[0] == '-') {
		neg = s[0] == '-'
		s = s[1:]
	}
	stripPrefix := true
	if r != 0 {
		if r < 2 || r > 36 {
			return math.NaN()
		}
		stripPrefix = r == 16
	} else {
		r = 10
	}
	if stripPrefix && len(s) >= 2 && s[0] == '0' && (s[1] == 'x' || s[1] == 'X') {
		s = s[2:]
		r = 16
	}
	n := radixDigits(s, int(r))
	if n == 0 {
		return math.NaN()
	}
	digits := s[:n]
	var f float64
	switch r {
	case 10:
		f = parseDecimal(digits)
	case 2, 4, 8, 16, 32:
		f = radixValue(digits, int(r))
	default:
		f = parseIntOther(digits, int(r), fused)
	}
	if neg {
		f = -f
	}
	return f
}

// fusedParseInt reports whether V8, as Node.js is built for this
// architecture, computes result*multiplier + part in parseIntOther with a
// fused multiply-add. The C++ source has no fused operation, but the
// compilers Node.js is built with contract the expression into one where
// the instruction set has one in its baseline: on arm64 (Node.js 26 on
// macOS, checked against a table of long digit strings) the result is the
// fused one, on x64 (Node.js 26 for darwin-x64, run under Rosetta 2) the
// plain one. The results differ only for values above 2^53.
const fusedParseInt = runtime.GOARCH != "amd64" && runtime.GOARCH != "386"

// parseIntOther returns the value of the non-empty digit string s in the
// given radix, which is neither 10 nor a power of two, as V8 computes it
// (NumberParseIntHelper::HandleGenericCase in src/numbers/conversions.cc):
// the digits are taken in chunks whose multiplier radix^k stays below
// 0xFFFFFFFF / 36, each chunk's value is computed exactly in 32 bits, and
// the chunks are accumulated in a double, result = result * multiplier +
// part, which rounds once per chunk beyond 2^53 (twice, without a fused
// multiply-add; see fusedParseInt).
func parseIntOther(s string, radix int, fused bool) float64 {
	const maxMultiplier = 0xFFFFFFFF / 36
	result := 0.0
	for i := 0; i < len(s); {
		part, multiplier := uint32(0), uint32(1)
		for ; i < len(s); i++ {
			m := multiplier * uint32(radix)
			if m > maxMultiplier {
				break
			}
			part = part*uint32(radix) + uint32(digitVal(s[i]))
			multiplier = m
		}
		if fused {
			result = math.FMA(result, float64(multiplier), float64(part))
		} else {
			// The conversion rounds the product, so that Go does not fuse
			// the operations either.
			result = float64(result*float64(multiplier)) + float64(part)
		}
	}
	return result
}

// ParseFloat is JavaScript's parseFloat(s): leading white space is skipped,
// and the longest prefix that is a decimal literal (with a sign, a
// fraction and an exponent, but no 0x, 0o or 0b prefix and no separators)
// or Infinity, with a sign, is read; without one the result is NaN. "-0"
// gives -0.
func ParseFloat(s string) float64 {
	s = trimJSSpaceLeft(s)
	body := s
	if body != "" && (body[0] == '+' || body[0] == '-') {
		body = body[1:]
	}
	if len(body) >= len("Infinity") && body[:len("Infinity")] == "Infinity" {
		if s[0] == '-' {
			return math.Inf(-1)
		}
		return math.Inf(1)
	}
	n := decimalPrefix(body)
	if n == 0 {
		return math.NaN()
	}
	return parseDecimal(s[:len(s)-len(body)+n])
}

// BoolToNumber converts a boolean to a number as JavaScript's Number(b)
// does: 1 or 0.
func BoolToNumber(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// ToFixed is JavaScript's x.toFixed(digits) (Number.prototype.toFixed):
// x with digits digits after the decimal point. digits is converted with
// ToIntegerOrInfinity (truncated; NaN is 0), and must then be from 0 to 100:
// anything else is a RangeError in JavaScript, and traps with its message.
// NaN and the infinities give "NaN", "Infinity" and "-Infinity", and a
// magnitude of 10^21 or more gives String(x).
//
// Otherwise the result is the integer n for which n / 10^digits is closest
// to the exact binary value of x, the larger n at a tie, written with the
// decimal point and the sign of x: 1.005 is a little below 1.005, so
// (1.005).toFixed(2) is "1.00", and 2.5 is exactly halfway, so
// (2.5).toFixed(0) is "3" and (-2.5).toFixed(0) "-3" (Go's strconv rounds
// such ties to even). -0 gives "0.00", but -0.0001 "-0.00".
func ToFixed(x, digits float64) string {
	f := math.Trunc(digits)
	if f != f {
		f = 0
	}
	if f < 0 || f > 100 {
		Trapf("RangeError: toFixed() digits argument must be between 0 and 100")
	}
	if x != x || math.IsInf(x, 0) {
		return NumberToString(x)
	}
	sign := ""
	if x < 0 {
		sign, x = "-", -x
	}
	if x >= 1e21 {
		return sign + NumberToString(x)
	}
	d := int(f)
	// x = mant · 2^exp exactly; n = floor(x · 10^d + 1/2).
	frac, exp := math.Frexp(x)
	mant := int64(math.Ldexp(frac, 53))
	exp -= 53
	n := new(big.Int).Mul(big.NewInt(mant), new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(d)), nil))
	if exp >= 0 {
		n.Lsh(n, uint(exp))
	} else {
		half := new(big.Int).Lsh(big.NewInt(1), uint(-exp-1))
		n.Add(n, half).Rsh(n, uint(-exp))
	}
	m := n.String()
	if d == 0 {
		return sign + m
	}
	if len(m) <= d {
		m = strings.Repeat("0", d+1-len(m)) + m
	}
	return sign + m[:len(m)-d] + "." + m[len(m)-d:]
}

// Num returns x. Generated code wraps a numeric constant in Num where Go
// would otherwise evaluate a constant expression at compile time, exactly
// and with compile-time checks, rather than at run time with float64
// arithmetic as JavaScript does: 0.1 + 0.2 is written rt.Num(0.1) + 0.2, 1 / 0
// is rt.Num(1) / 0, and -0 is -rt.Num(0). It also wraps a variable read that
// must happen before a later call in the same expression (see Val). The call
// is inlined: it costs nothing at run time.
func Num(x float64) float64 { return x }

// Val returns v. Generated code wraps a variable read in Val where JavaScript
// reads the variable before a call later in the same expression that may
// assign it: Go evaluates the calls of an expression in order, but may read
// a variable after them (in x + f(), gc reads x after calling f). As a call,
// Val(x) is evaluated in order. The call is inlined.
func Val[T any](v T) T { return v }

// Truthy reports whether the number x is truthy in JavaScript: it is unless
// it is 0, -0 or NaN. Generated code tests a number held in a variable
// inline (x != 0 && x == x) and calls Truthy for any other expression, which
// must be evaluated once. The call is inlined.
func Truthy(x float64) bool { return x != 0 && x == x }
