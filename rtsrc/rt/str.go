package rt

import (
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
