package rt

import (
	"bytes"
	"math"
	"math/big"
	"strconv"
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

// radixValue returns the value of the non-empty digit string s in the given
// radix (at most 16), rounded to the nearest number (ties to even).
func radixValue(s string, radix int) float64 {
	if len(s) <= 13 { // below 16^13 = 2^52: exact in a uint64 and a float64
		var v uint64
		for i := 0; i < len(s); i++ {
			v = v*uint64(radix) + uint64(digitVal(s[i]))
		}
		return float64(v)
	}
	v, _ := new(big.Int).SetString(s, radix)
	f, _ := new(big.Float).SetInt(v).Float64()
	return f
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
// sign. Overflow gives an infinity and underflow zero, as in JavaScript.
func parseDecimal(s string) float64 {
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

// stringToNumber converts a string to a number as JavaScript's Number(s)
// does (the abstract operation StringToNumber): white space is trimmed, the
// empty string is 0, and anything that is not entirely a numeric literal is
// NaN.
func stringToNumber(s string) float64 {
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

// parseInt is JavaScript's parseInt(s) with no radix argument.
func parseInt(s string) float64 {
	s = trimJSSpaceLeft(s)
	neg := false
	if s != "" && (s[0] == '+' || s[0] == '-') {
		neg = s[0] == '-'
		s = s[1:]
	}
	radix := 10
	if len(s) >= 2 && s[0] == '0' && (s[1] == 'x' || s[1] == 'X') {
		radix = 16
		s = s[2:]
	}
	n := radixDigits(s, radix)
	if n == 0 {
		return math.NaN()
	}
	var f float64
	if radix == 10 {
		f = parseDecimal(s[:n])
	} else {
		f = radixValue(s[:n], radix)
	}
	if neg {
		f = -f
	}
	return f
}

// parseFloat is JavaScript's parseFloat(s).
func parseFloat(s string) float64 {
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
