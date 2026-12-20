package rt

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// UndefinedType is the type of Undefined.
type UndefinedType struct{}

// Undefined is the JavaScript value undefined where it is passed as a value
// of its own, for example as an argument to ConsoleLog. Where undefined is
// one state of a typed value, it is represented by an empty Opt or by nil.
var Undefined UndefinedType

// ConsoleLog writes its arguments to standard output as JavaScript's
// console.log does in Node.js: formatted by util.format and followed by a
// newline.
//
// The arguments are primitives: float64 (number), string, bool, Undefined, or
// an Opt of one of these (printed as its value or as undefined). See format
// for the formatting rules.
func ConsoleLog(args ...any) { stdio.writeLine(stdio.out, format(args)) }

// ConsoleError is ConsoleLog for standard error: JavaScript's console.error.
func ConsoleError(args ...any) { stdio.writeLine(stdio.err, format(args)) }

// format formats args as Node.js's util.format does (formatWithOptions in
// lib/internal/util/inspect.js), for primitive arguments:
//
//   - Arguments are joined with single spaces. Strings are written as they
//     are and other values as util.inspect writes them; numbers as
//     NumberToString does, except that -0 is "-0".
//   - If the first argument is a string and there are more arguments, the
//     string is a format: %s (String(), but -0 is "-0"), %d (Number()), %i
//     (parseInt()), %f (parseFloat()), %j (JSON.stringify()), %o and %O
//     (util.inspect(), which quotes strings) and %c (consumes an argument,
//     writes nothing) each take the next argument, and %% is %. A specifier
//     with no argument left, and any other % sequence, stays as it is.
//     Arguments that no specifier takes follow, joined with spaces.
func format(args []any) string {
	if len(args) == 0 {
		return ""
	}
	for i, a := range args {
		if _, ok := a.(optional); ok {
			args = unwrapOpts(args, i)
			break
		}
	}
	first, isStr := args[0].(string)
	if isStr && len(args) == 1 {
		return first
	}
	var b strings.Builder
	a := 0 // index of the last argument consumed
	join := ""
	if isStr {
		lastPos := 0
		for i := 0; i < len(first)-1; i++ {
			if first[i] != '%' {
				continue
			}
			i++
			next := first[i]
			if a+1 == len(args) {
				if next == '%' {
					b.WriteString(first[lastPos:i])
					lastPos = i + 1
				}
				continue
			}
			var s string
			switch next {
			case 's':
				a++
				if f, ok := args[a].(float64); ok {
					s = inspectNumber(f)
				} else {
					s = toJSString(args[a])
				}
			case 'j':
				a++
				s = jsonStringify(args[a])
			case 'd':
				a++
				s = inspectNumber(toNumber(args[a]))
			case 'O', 'o':
				a++
				s = inspect(args[a])
			case 'i':
				a++
				s = inspectNumber(parseInt(toJSString(args[a])))
			case 'f':
				a++
				s = inspectNumber(parseFloat(toJSString(args[a])))
			case 'c':
				a++
			case '%':
				b.WriteString(first[lastPos:i])
				lastPos = i + 1
				continue
			default:
				continue
			}
			b.WriteString(first[lastPos : i-1])
			b.WriteString(s)
			lastPos = i + 1
		}
		if lastPos != 0 {
			a++
			join = " "
			b.WriteString(first[lastPos:])
		}
	}
	for ; a < len(args); a++ {
		b.WriteString(join)
		if s, ok := args[a].(string); ok {
			b.WriteString(s)
		} else {
			b.WriteString(inspect(args[a]))
		}
		join = " "
	}
	return b.String()
}

// unwrapOpts returns a copy of args in which every Opt, from index i on, is
// replaced by its value or Undefined.
func unwrapOpts(args []any, i int) []any {
	args = append([]any(nil), args...)
	for ; i < len(args); i++ {
		if o, ok := args[i].(optional); ok {
			args[i] = o.boxed()
		}
	}
	return args
}

// badArg panics on an argument that is not a primitive the runtime knows. The
// compiler emits only primitives, so this is a compiler bug, not a trap.
func badArg(v any) {
	panic(fmt.Sprintf("rt: unsupported console argument of Go type %T", v))
}

// toJSString converts a primitive to a string as JavaScript's String(v) does.
func toJSString(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case float64:
		return NumberToString(v)
	case bool:
		return strconv.FormatBool(v)
	case UndefinedType:
		return "undefined"
	}
	badArg(v)
	return ""
}

// toNumber converts a primitive to a number as JavaScript's Number(v) does.
func toNumber(v any) float64 {
	switch v := v.(type) {
	case float64:
		return v
	case string:
		return stringToNumber(v)
	case bool:
		if v {
			return 1
		}
		return 0
	case UndefinedType:
		return math.NaN()
	}
	badArg(v)
	return 0
}

// inspectNumber formats a number as util.inspect does: NumberToString, except
// that -0 is "-0".
func inspectNumber(f float64) string {
	if f == 0 && 1/f < 0 {
		return "-0"
	}
	return NumberToString(f)
}

// Limits of util.inspect's default options.
const (
	inspectMaxStringLength = 10000 // maxStringLength
	inspectBreakLength     = 80    // breakLength
	inspectMinLineLength   = 16    // kMinLineLength
)

// inspect formats a primitive as util.inspect does with the default options.
func inspect(v any) string {
	switch v := v.(type) {
	case float64:
		return inspectNumber(v)
	case string:
		return inspectString(v)
	case bool, UndefinedType:
		return toJSString(v)
	}
	badArg(v)
	return ""
}

// inspectString formats a string as util.inspect does (formatPrimitive): quoted
// and escaped, cut after 10000 UTF-16 code units, and, if it is long, split
// after each newline into quoted pieces joined by " +\n  ".
//
// JavaScript cuts in UTF-16 code units, so the cut can split a character
// above U+FFFF and leave the high half of its surrogate pair at the end.
// util.inspect escapes such a lone surrogate, so Node.js writes it as the
// six characters \ud83d (for U+1F600); the cut string ends with that escape
// here too.
func inspectString(s string) string {
	trailer := ""
	split := "" // the escape of the lone high surrogate that the cut leaves
	length := utf16Len(s)
	if length > inspectMaxStringLength {
		remaining := length - inspectMaxStringLength
		var hi rune
		s, hi = strPrefix(s, inspectMaxStringLength)
		if hi != 0 {
			split = `\u` + strconv.FormatInt(int64(hi), 16)
		}
		length = inspectMaxStringLength
		trailer = "... " + strconv.Itoa(remaining) + " more character"
		if remaining > 1 {
			trailer += "s"
		}
	}
	if length > inspectMinLineLength && length > inspectBreakLength-4 {
		var b strings.Builder
		piece := func(line, tail string) {
			if b.Len() > 0 {
				b.WriteString(" +\n  ")
			}
			b.WriteString(quoteString(line, tail))
		}
		for len(s) > 0 {
			line := s
			if i := strings.IndexByte(s, '\n'); i >= 0 {
				line = s[:i+1]
			}
			s = s[len(line):]
			if len(s) == 0 && line[len(line)-1] != '\n' {
				// The split surrogate ends the last line.
				piece(line, split)
				split = ""
			} else {
				piece(line, "")
			}
		}
		if split != "" {
			// The split surrogate follows a newline: a piece of its own.
			piece("", split)
		}
		return b.String() + trailer
	}
	return quoteString(s, split) + trailer
}

// utf16Len returns the length of s in UTF-16 code units, the length
// JavaScript would give the same text: a code point above U+FFFF counts 2.
// A byte that is not valid UTF-8 counts 1, as the U+FFFD it is read as.
func utf16Len(s string) int {
	n := len(s)
	for i := 0; i < len(s); {
		if s[i] < utf8.RuneSelf {
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		// size-1 continuation bytes are not units of their own; a code
		// point above U+FFFF (four bytes) is two units.
		n -= size - 1
		if r > 0xFFFF {
			n++
		}
		i += size
	}
	return n
}

// strPrefix returns the first n UTF-16 code units of s, for n < utf16Len(s).
// If the cut splits a character above U+FFFF, the prefix ends before that
// character and hi is the high surrogate of its pair, which JavaScript's
// prefix ends with; otherwise hi is 0.
func strPrefix(s string, n int) (prefix string, hi rune) {
	u := 0
	for i := 0; i < len(s); {
		if u == n {
			return s[:i], 0
		}
		r, size := rune(s[i]), 1
		if r >= utf8.RuneSelf {
			r, size = utf8.DecodeRuneInString(s[i:])
		}
		if r > 0xFFFF {
			if u+1 == n {
				hi, _ = utf16.EncodeRune(r)
				return s[:i], hi
			}
			u++
		}
		u++
		i += size
	}
	return s, 0
}

// inspectEscapes are the escapes of util.inspect (its table meta) for the code
// points below U+00A0 that it escapes; the single quote is handled apart.
var inspectEscapes = func() [0xA0]string {
	var t [0xA0]string
	for c := range 0x20 {
		t[c] = fmt.Sprintf(`\x%02X`, c)
	}
	for c := 0x7F; c < 0xA0; c++ {
		t[c] = fmt.Sprintf(`\x%02X`, c)
	}
	t['\b'], t['\t'], t['\n'], t['\f'], t['\r'] = `\b`, `\t`, `\n`, `\f`, `\r`
	t['\\'] = `\\`
	return t
}()

// quoteString quotes and escapes a string as util.inspect does (strEscape). It
// uses single quotes, unless the string contains a single quote: then double
// quotes if it has none, else backquotes if it has no backquote and no "${",
// else single quotes with the single quotes escaped. A byte that is not valid
// UTF-8 is written as U+FFFD. tail, already escaped and holding no quote, is
// written before the closing quote.
func quoteString(s, tail string) string {
	quote := byte('\'')
	if strings.IndexByte(s, '\'') >= 0 {
		switch {
		case strings.IndexByte(s, '"') < 0:
			quote = '"'
		case strings.IndexByte(s, '`') < 0 && !strings.Contains(s, "${"):
			quote = '`'
		}
	}
	b := make([]byte, 0, len(s)+len(tail)+2)
	b = append(b, quote)
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == '\'' && quote == '\'':
			b = append(b, `\'`...)
		case r < 0xA0 && inspectEscapes[r] != "":
			b = append(b, inspectEscapes[r]...)
		case r == utf8.RuneError && size == 1:
			b = utf8.AppendRune(b, r)
		default:
			b = append(b, s[i:i+size]...)
		}
		i += size
	}
	b = append(b, tail...)
	return string(append(b, quote))
}

// jsonStringify formats a primitive as JSON.stringify does; undefined, for
// which JSON.stringify returns undefined, gives "undefined".
func jsonStringify(v any) string {
	switch v := v.(type) {
	case float64:
		if v != v || v-v != 0 { // NaN or an infinity
			return "null"
		}
		return NumberToString(v)
	case string:
		return quoteJSON(v)
	case bool, UndefinedType:
		return toJSString(v)
	}
	badArg(v)
	return ""
}

// quoteJSON quotes a string as JSON.stringify does (QuoteJSONString). A byte
// that is not valid UTF-8 is written as U+FFFD.
func quoteJSON(s string) string {
	b := make([]byte, 0, len(s)+2)
	b = append(b, '"')
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == '"':
			b = append(b, `\"`...)
		case r == '\\':
			b = append(b, `\\`...)
		case r == '\b':
			b = append(b, `\b`...)
		case r == '\f':
			b = append(b, `\f`...)
		case r == '\n':
			b = append(b, `\n`...)
		case r == '\r':
			b = append(b, `\r`...)
		case r == '\t':
			b = append(b, `\t`...)
		case r < 0x20:
			b = append(b, fmt.Sprintf(`\u%04x`, r)...)
		case r == utf8.RuneError && size == 1:
			b = utf8.AppendRune(b, r)
		default:
			b = append(b, s[i:i+size]...)
		}
		i += size
	}
	return string(append(b, '"'))
}
