package rt

import (
	"strings"
	"unicode/utf8"
)

// Strings are plain Go strings holding UTF-8; see the package documentation.

// BoolToString converts a boolean to a string as JavaScript's String(b)
// does: "true" or "false".
func BoolToString(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// appendUTF8 appends s to dst as valid UTF-8: each byte of s that is not
// valid UTF-8 becomes U+FFFD, as Go reads it.
func appendUTF8(dst []byte, s string) []byte {
	if utf8.ValidString(s) {
		return append(dst, s...)
	}
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			dst = utf8.AppendRune(dst, r)
		} else {
			dst = append(dst, s[i:i+size]...)
		}
		i += size
	}
	return dst
}

// CompareUTF16 compares the strings a and b in the order of their UTF-16
// code units, as JavaScript compares strings (with <, and in the default
// order of Array.prototype.sort), and returns -1, 0 or +1. It works on the
// UTF-8 directly: at the first code point that differs, the order of the
// first UTF-16 code units of the two decides, which differs from the order
// of the code points (and of Go's byte order) only for a code point above
// U+FFFF (a surrogate pair, from U+D800) against one from U+E000 to U+FFFF.
// A string that is a prefix of the other comes first. A byte that is not
// valid UTF-8 counts as U+FFFD, as Go reads it; two such bytes that differ
// are ordered by their values, so that only equal strings compare equal.
func CompareUTF16(a, b string) int {
	for len(a) > 0 && len(b) > 0 {
		ra, na := utf8.DecodeRuneInString(a)
		rb, nb := utf8.DecodeRuneInString(b)
		if ra != rb {
			ua, ub := firstUTF16(ra), firstUTF16(rb)
			if ua == ub { // two code points above U+FFFF
				ua, ub = ra, rb
			}
			if ua < ub {
				return -1
			}
			return 1
		}
		if na != nb || a[:na] != b[:nb] {
			// Bytes that are not valid UTF-8 both read as U+FFFD.
			return strings.Compare(a[:na], b[:nb])
		}
		a, b = a[na:], b[nb:]
	}
	switch {
	case len(a) > 0:
		return 1
	case len(b) > 0:
		return -1
	}
	return 0
}

// firstUTF16 returns the first UTF-16 code unit of r: r itself up to U+FFFF,
// else the high surrogate of its pair.
func firstUTF16(r rune) rune {
	if r <= 0xFFFF {
		return r
	}
	return 0xD800 + (r-0x10000)>>10
}
