package rt

import (
	"iter"
	"math"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// The methods of String.prototype that WSL-A-0004 puts in class 1: their
// results are the same over UTF-8 as over UTF-16 for every string that a
// weasel-ts string can hold (WSL-T-0024). includes, startsWith and endsWith
// need no runtime support: generated code calls strings.Contains,
// strings.HasPrefix and strings.HasSuffix, which agree with JavaScript
// because a match of one well-formed string in another starts and ends on
// code point boundaries in both encodings.
//
// Where JavaScript's result would split a surrogate pair, which only an
// empty search string or separator does, the result cannot be a weasel-ts
// string, and the operation traps.

// maxStringLength is V8's longest string, in UTF-16 code units: longer
// results throw a RangeError ("Invalid string length"), as StrRepeat does.
const maxStringLength = 1<<29 - 24

// StrValues returns an iterator over the code points of s, each as a
// string, as JavaScript's string iterator yields them (for (const ch of s)):
// a character above U+FFFF is one value, a combining mark is a value of its
// own. A byte that is not valid UTF-8 is yielded as U+FFFD, as Go reads it.
func StrValues(s string) iter.Seq[string] {
	return func(yield func(string) bool) {
		for i := 0; i < len(s); {
			r, size := utf8.DecodeRuneInString(s[i:])
			ch := s[i : i+size]
			if r == utf8.RuneError && size == 1 {
				ch = "\uFFFD"
			}
			if !yield(ch) {
				return
			}
			i += size
		}
	}
}

// StrRepeat returns s repeated count times, String.prototype.repeat: count
// is truncated toward zero, and a negative or infinite count, or a result
// longer than V8's longest string, throws a RangeError with V8's message.
func StrRepeat(s string, count float64) string {
	n := toIntegerOrInfinity(count)
	if n < 0 || math.IsInf(n, 1) {
		Throw(NewRangeError("Invalid count value: " + NumberToString(count)))
	}
	if n == 0 || s == "" {
		return ""
	}
	if float64(utf16Len(s))*n > maxStringLength {
		Throw(NewRangeError("Invalid string length"))
	}
	return strings.Repeat(s, int(n))
}

// StrReplace returns s with the first occurrence of the string pattern
// replaced by replacement, String.prototype.replace with a string pattern.
// The replacement's $ patterns are substituted as JavaScript substitutes
// them (see substitute). An empty pattern matches at the start.
func StrReplace(s, pattern, replacement string) string {
	i := strings.Index(s, pattern)
	if i < 0 {
		return s
	}
	var b strings.Builder
	b.WriteString(s[:i])
	substitute(&b, s, i, len(pattern), replacement)
	b.WriteString(s[i+len(pattern):])
	return b.String()
}

// StrReplaceAll returns s with every occurrence of the string pattern
// replaced by replacement, String.prototype.replaceAll with a string
// pattern: the occurrences found from left to right without overlapping,
// with the $ patterns of the replacement substituted for each (see
// substitute). An empty pattern matches before every UTF-16 code unit and
// at the end, so for a string with a character above U+FFFF it matches
// between the two halves of a surrogate pair too (see replaceEmptyUTF16).
func StrReplaceAll(s, pattern, replacement string) string {
	if pattern == "" {
		if r, ok := supplementary(s); ok {
			return replaceEmptyUTF16(s, replacement, r)
		}
	}
	var b strings.Builder
	last := 0
	for from := 0; from <= len(s); {
		i := strings.Index(s[from:], pattern)
		if i < 0 {
			break
		}
		i += from
		b.WriteString(s[last:i])
		substitute(&b, s, i, len(pattern), replacement)
		last = i + len(pattern)
		from = last
		if pattern == "" {
			if i == len(s) {
				break
			}
			_, size := utf8.DecodeRuneInString(s[i:])
			from += size
		}
	}
	b.WriteString(s[last:])
	return b.String()
}

// replaceEmptyUTF16 is StrReplaceAll(s, "", replacement) for a string s
// with a character above U+FFFF, the first of which is r. It works on
// UTF-16 code units, as JavaScript does, since the replacement goes between
// the two halves of each surrogate pair too. The result is almost always
// ill-formed, which a weasel-ts string cannot hold, and then it traps; it is
// well-formed where the replacement comes to nothing (as "" and "$&" do), and
// where it joins the halves again (a replacement that starts with $' and
// ends with $`).
func replaceEmptyUTF16(s, replacement string, r rune) string {
	u := utf16.Encode([]rune(s))
	rep := utf16.Encode([]rune(replacement))
	var out []uint16
	for pos := 0; pos <= len(u); pos++ {
		for i := 0; i < len(rep); i++ {
			if rep[i] != '$' || i+1 == len(rep) {
				out = append(out, rep[i])
				continue
			}
			switch rep[i+1] {
			case '$':
				out = append(out, '$')
			case '&': // the empty match
			case '`':
				out = append(out, u[:pos]...)
			case '\'':
				out = append(out, u[pos:]...)
			default:
				out = append(out, '$')
				continue
			}
			i++
		}
		if pos < len(u) {
			out = append(out, u[pos])
		}
	}
	for i := 0; i < len(out); i++ {
		switch {
		case utf16.IsSurrogate(rune(out[i])) && i+1 < len(out) && utf16.DecodeRune(rune(out[i]), rune(out[i+1])) != utf8.RuneError:
			i++
		case utf16.IsSurrogate(rune(out[i])):
			Trapf("replaceAll with an empty search string inserts the replacement between the two UTF-16 code units of a character above U+FFFF, such as U+%04X, which leaves a lone surrogate here, and a weasel-ts string cannot hold one: weasel-ts strings are UTF-8", r)
		}
	}
	return string(utf16.Decode(out))
}

// substitute writes replacement to b for the match of length n at byte
// offset pos in s, with the substitutions of the specification's
// GetSubstitution for a string pattern, which has no captures: $$ is $, $&
// the match, $` the text before it and $' the text after it. Any other $,
// $1 and $<name> included, is itself.
func substitute(b *strings.Builder, s string, pos, n int, replacement string) {
	for {
		i := strings.IndexByte(replacement, '$')
		if i < 0 || i == len(replacement)-1 {
			b.WriteString(replacement)
			return
		}
		b.WriteString(replacement[:i])
		switch replacement[i+1] {
		case '$':
			b.WriteByte('$')
		case '&':
			b.WriteString(s[pos : pos+n])
		case '`':
			b.WriteString(s[:pos])
		case '\'':
			b.WriteString(s[pos+n:])
		default:
			b.WriteByte('$')
			replacement = replacement[i+1:]
			continue
		}
		replacement = replacement[i+2:]
	}
}

// StrSplit splits s at every occurrence of the separator sep into a new
// array, String.prototype.split with a string separator and no limit:
// occurrences found from left to right without overlapping, with empty
// strings where separators are adjacent or at an end; an empty s gives
// [""]. An empty separator splits s into its UTF-16 code units (and an
// empty s into no element), which for a string with a character above
// U+FFFF would make lone surrogates, which a weasel-ts string cannot hold,
// so it traps.
func StrSplit(s, sep string) *Array[string] {
	if sep != "" {
		return NewArray(strings.Split(s, sep)...)
	}
	if r, ok := supplementary(s); ok {
		Trapf("split with an empty separator would split the character U+%04X into its two UTF-16 code units, which a weasel-ts string cannot hold: weasel-ts strings are UTF-8", r)
	}
	elems := make([]string, 0, len(s))
	for ch := range StrValues(s) {
		elems = append(elems, ch)
	}
	return NewArray(elems...)
}

// supplementary returns the first character of s above U+FFFF, which is two
// UTF-16 code units, and reports whether there is one.
func supplementary(s string) (rune, bool) {
	for _, r := range s {
		if r > 0xFFFF {
			return r, true
		}
	}
	return 0, false
}

// StrTrim, StrTrimStart and StrTrimEnd remove JavaScript's white space and
// line terminators (see isJSSpace) from both ends of s, its start or its
// end: String.prototype.trim, trimStart and trimEnd.
func StrTrim(s string) string      { return strings.TrimFunc(s, isJSSpace) }
func StrTrimStart(s string) string { return strings.TrimLeftFunc(s, isJSSpace) }
func StrTrimEnd(s string) string   { return strings.TrimRightFunc(s, isJSSpace) }
