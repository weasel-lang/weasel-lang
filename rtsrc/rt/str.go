package rt

import (
	"unicode/utf8"
)

// Strings are Go strings that hold WTF-8; see the package documentation. The
// functions here give them JavaScript's UTF-16 semantics.

// Surrogate code points.
const (
	surrHigh = 0xD800 // first high (leading) surrogate
	surrLow  = 0xDC00 // first low (trailing) surrogate
	surrEnd  = 0xE000 // first code point after the surrogates
)

// decodeWTF8 decodes the code point that starts at s[i]. Unlike
// utf8.DecodeRuneInString it accepts a surrogate encoded on its own as three
// bytes (ED A0..BF 80..BF) and returns the surrogate's value. A byte that
// starts no valid sequence decodes as U+FFFD with size 1.
func decodeWTF8(s string, i int) (r rune, size int) {
	if c := s[i]; c < utf8.RuneSelf {
		return rune(c), 1
	}
	r, size = utf8.DecodeRuneInString(s[i:])
	if r != utf8.RuneError || size > 1 {
		return r, size
	}
	if s[i] == 0xED && i+2 < len(s) && s[i+1] >= 0xA0 && s[i+1] <= 0xBF && s[i+2]&0xC0 == 0x80 {
		return surrHigh | rune(s[i+1]&0x3F)<<6 | rune(s[i+2]&0x3F), 3
	}
	return utf8.RuneError, 1
}

// codePointAt decodes the code point that starts at s[i] as decodeWTF8 does,
// except that a high surrogate encoded on its own and directly followed by a
// low surrogate encoded on its own decodes as the pair's code point (size 6).
// That way a string that holds a pair as two separate halves still behaves
// as the same JavaScript string.
func codePointAt(s string, i int) (r rune, size int) {
	r, size = decodeWTF8(s, i)
	if size == 3 && r >= surrHigh && r < surrLow && i+3 < len(s) && s[i+3] == 0xED {
		if lo, n := decodeWTF8(s, i+3); n == 3 && lo >= surrLow && lo < surrEnd {
			return 0x10000 + (r-surrHigh)<<10 + (lo - surrLow), 6
		}
	}
	return r, size
}

// isASCII reports whether s holds only ASCII bytes.
func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// appendSurrogate appends the three-byte WTF-8 encoding of the surrogate u.
func appendSurrogate(dst []byte, u rune) []byte {
	return append(dst, 0xED, byte(0x80|(u>>6)&0x3F), byte(0x80|u&0x3F))
}

// surrogateString returns the WTF-8 string holding only the surrogate u.
func surrogateString(u rune) string {
	var b [3]byte
	return string(appendSurrogate(b[:0], u))
}

// StrLen returns the length of s in UTF-16 code units, the JavaScript
// property length. A code point above U+FFFF counts 2; a lone surrogate
// counts 1. An ASCII string costs one pass over its bytes and no allocation.
func StrLen(s string) float64 {
	i := 0
	for i < len(s) && s[i] < utf8.RuneSelf {
		i++
	}
	n := i
	for i < len(s) {
		if s[i] < utf8.RuneSelf {
			n++
			i++
			continue
		}
		r, size := codePointAt(s, i)
		n++
		if r > 0xFFFF {
			n++
		}
		i += size
	}
	return float64(n)
}

// StrAt returns the UTF-16 code unit at index i of s as a one-unit string,
// the JavaScript read s[i]. The result is empty (undefined) if i is out of
// range, negative, not an integer or NaN. An index into the middle of a
// surrogate pair gives that half as a lone surrogate.
//
// The result shares the memory of s, so StrAt does not allocate except when
// it splits a surrogate pair. Finding index i costs O(i) for a string that
// is not ASCII before i.
func StrAt(s string, i float64) Opt[string] {
	// The UTF-16 length is at most the byte length.
	n, ok := index(i, len(s))
	if !ok {
		return None[string]()
	}
	j := 0
	for j <= n && s[j] < utf8.RuneSelf {
		j++
	}
	if j > n {
		return Some(s[n : n+1])
	}
	u := j // UTF-16 units before byte j
	for j < len(s) {
		r, size := codePointAt(s, j)
		switch {
		case r > 0xFFFF:
			if u == n || u+1 == n {
				if size == 6 { // the halves are stored separately
					return Some(s[j+3*(n-u) : j+3*(n-u)+3])
				}
				r -= 0x10000
				if u == n {
					return Some(surrogateString(surrHigh + r>>10))
				}
				return Some(surrogateString(surrLow + r&0x3FF))
			}
			u += 2
		case u == n:
			if r == utf8.RuneError && size == 1 {
				return Some("\uFFFD")
			}
			return Some(s[j : j+size])
		default:
			u++
		}
		j += size
	}
	return None[string]()
}

// StrConcat returns the concatenation of parts, the JavaScript a + b on
// strings (and the assembly of a template literal). It differs from Go
// concatenation only where one part ends with a lone high surrogate and the
// next non-empty part starts with a lone low surrogate: the two halves join
// into one four-byte sequence, so that the result is the same Go string as
// the code point written whole.
func StrConcat(parts ...string) string {
	switch len(parts) {
	case 0:
		return ""
	case 1:
		return parts[0]
	case 2:
		if !joins(parts[0], parts[1]) {
			return parts[0] + parts[1]
		}
	}
	n := 0
	for _, p := range parts {
		n += len(p)
	}
	buf := make([]byte, 0, n)
	for _, p := range parts {
		if la := len(buf); la >= 3 && buf[la-3] == 0xED && joins(string(buf[la-3:]), p) {
			la := len(buf)
			hi, _ := decodeWTF8(string(buf[la-3:]), 0)
			lo, _ := decodeWTF8(p, 0)
			buf = utf8.AppendRune(buf[:la-3], 0x10000+(hi-surrHigh)<<10+(lo-surrLow))
			p = p[3:]
		}
		buf = append(buf, p...)
	}
	return string(buf)
}

// joins reports whether a ends with a lone high surrogate and b starts with a
// lone low surrogate, which StrConcat joins.
func joins(a, b string) bool {
	la := len(a)
	if la < 3 || len(b) < 3 || a[la-3] != 0xED || b[0] != 0xED {
		return false
	}
	hi, n1 := decodeWTF8(a, la-3)
	lo, n2 := decodeWTF8(b, 0)
	return n1 == 3 && n2 == 3 && hi >= surrHigh && hi < surrLow && lo >= surrLow && lo < surrEnd
}

// BoolToString converts a boolean to a string as JavaScript's String(b)
// does: "true" or "false".
func BoolToString(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// StrToUTF16 returns the UTF-16 code units of s. A byte of s that starts no
// valid WTF-8 sequence becomes U+FFFD.
func StrToUTF16(s string) []uint16 {
	units := make([]uint16, 0, len(s))
	for i := 0; i < len(s); {
		r, size := codePointAt(s, i)
		if r > 0xFFFF {
			r -= 0x10000
			units = append(units, uint16(surrHigh+r>>10), uint16(surrLow+r&0x3FF))
		} else {
			units = append(units, uint16(r))
		}
		i += size
	}
	return units
}

// StrFromUTF16 returns the WTF-8 string holding the UTF-16 code units: a
// surrogate pair becomes its code point, and a lone surrogate keeps its
// three-byte encoding.
func StrFromUTF16(units []uint16) string {
	buf := make([]byte, 0, len(units))
	for i := 0; i < len(units); i++ {
		u := rune(units[i])
		switch {
		case u >= surrHigh && u < surrLow && i+1 < len(units) && units[i+1] >= surrLow && units[i+1] < surrEnd:
			buf = utf8.AppendRune(buf, 0x10000+(u-surrHigh)<<10+(rune(units[i+1])-surrLow))
			i++
		case u >= surrHigh && u < surrEnd:
			buf = appendSurrogate(buf, u)
		default:
			buf = utf8.AppendRune(buf, u)
		}
	}
	return string(buf)
}

// appendUTF8 appends s to dst as valid UTF-8, the way Node.js encodes a
// string for output: a lone surrogate becomes U+FFFD, and a surrogate pair
// stored as two halves becomes its code point.
func appendUTF8(dst []byte, s string) []byte {
	if utf8.ValidString(s) {
		return append(dst, s...)
	}
	for i := 0; i < len(s); {
		r, size := codePointAt(s, i)
		if r >= surrHigh && r < surrEnd {
			r = utf8.RuneError
		}
		dst = utf8.AppendRune(dst, r)
		i += size
	}
	return dst
}
