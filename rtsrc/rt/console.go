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
// The arguments are float64 (number), string, bool, Undefined, Null, an
// *Array of these or of arrays, an Opt or Nullish of any of these, or such
// a value marked by WithNulls. An empty Opt and a nil array print as
// undefined, unless WithNulls marks them as null. See format for the
// formatting rules.
func ConsoleLog(args ...any) { stdio.writeLine(stdio.out, format(args)) }

// ConsoleError is ConsoleLog for standard error: JavaScript's console.error.
func ConsoleError(args ...any) { stdio.writeLine(stdio.err, format(args)) }

// format formats args as Node.js's util.format does (formatWithOptions in
// lib/internal/util/inspect.js), for arguments that are primitives, null,
// undefined and arrays (see jsValue):
//
//   - Arguments are joined with single spaces. Strings are written as they
//     are and other values as util.inspect writes them; numbers as
//     NumberToString does, except that -0 is "-0"; arrays as inspect does.
//   - If the first argument is a string and there are more arguments, the
//     string is a format: %s (String(), but -0 is "-0", and an array is
//     inspected to depth 0), %d (Number()), %i (parseInt()), %f
//     (parseFloat()), %j (JSON.stringify()), %O (util.inspect(), which
//     quotes strings), %o (util.inspect() with showHidden, which lists an
//     array's length, and depth 4) and %c (consumes an argument, writes
//     nothing) each take the next argument, and %% is %. A specifier with no
//     argument left, and any other % sequence, stays as it is. Arguments
//     that no specifier takes follow, joined with spaces.
func format(args []any) string {
	if len(args) == 0 {
		return ""
	}
	vals := make([]any, len(args))
	for i, a := range args {
		vals[i] = jsValue(a)
	}
	args = vals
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
				switch v := args[a].(type) {
				case float64:
					s = inspectNumber(v)
				case jsArray, jsObject, jsCollection:
					s = inspectDepthZero(v)
				default:
					s = toJSString(v)
				}
			case 'j':
				a++
				s = jsonStringify(args[a])
			case 'd':
				a++
				s = inspectNumber(toNumber(args[a]))
			case 'O':
				a++
				s = inspect(args[a])
			case 'o':
				a++
				s = inspectHidden(args[a])
			case 'i':
				a++
				s = inspectNumber(ParseInt(toJSString(args[a]), 0))
			case 'f':
				a++
				s = inspectNumber(ParseFloat(toJSString(args[a])))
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

// badArg panics on an argument that is not a value the runtime knows. The
// compiler emits only primitives, so this is a compiler bug, not a trap.
func badArg(v any) {
	panic(fmt.Sprintf("rt: unsupported console argument of Go type %T", v))
}

// toJSString converts a JavaScript value (see jsValue) to a string as
// JavaScript's String(v) does.
func toJSString(v any) string {
	switch v := v.(type) {
	case NullType:
		return "null"
	case jsArray:
		return arrayToString(v)
	case jsObject:
		return "[object Object]"
	case jsCollection:
		return "[object " + v.c.jsKind() + "]"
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

// toNumber converts a JavaScript value (see jsValue) to a number as
// JavaScript's Number(v) does; an array converts through its string.
func toNumber(v any) float64 {
	switch v := v.(type) {
	case NullType:
		return 0
	case jsArray:
		return StringToNumber(arrayToString(v))
	case jsObject, jsCollection:
		return math.NaN()
	case float64:
		return v
	case string:
		return StringToNumber(v)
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

// inspectString formats a string as util.inspect does (formatPrimitive) at
// the indentation level indentation (2 per level of array nesting): quoted
// and escaped, cut after 10000 UTF-16 code units, and, if it is long, split
// after each newline into quoted pieces joined by " +\n" and indentation+2
// spaces.
//
// JavaScript cuts in UTF-16 code units, so the cut can split a character
// above U+FFFF and leave the high half of its surrogate pair at the end.
// util.inspect escapes such a lone surrogate, so Node.js writes it as the
// six characters \ud83d (for U+1F600); the cut string ends with that escape
// here too.
func inspectString(s string, indentation int) string {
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
	if length > inspectMinLineLength && length > inspectBreakLength-indentation-4 {
		var b strings.Builder
		join := " +\n" + strings.Repeat(" ", indentation+2)
		piece := func(line, tail string) {
			if b.Len() > 0 {
				b.WriteString(join)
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

// jsonStringify formats a JavaScript value (see jsValue) as util.format's
// %j does: JSON.stringify, or "[Circular]" where that throws because an
// array or object holds itself. undefined, for which JSON.stringify returns
// undefined, gives "undefined".
func jsonStringify(v any) string {
	if _, ok := v.(UndefinedType); ok {
		return "undefined"
	}
	var w jsonWriter
	if !w.value(v) {
		return "[Circular]"
	}
	return w.b.String()
}

// jsonWriter writes a value as JSON.stringify does (SerializeJSONProperty),
// keeping the arrays and objects it is inside (stack) to detect circular
// structures.
type jsonWriter struct {
	b     strings.Builder
	stack []any
}

// value writes v, which is not undefined. It returns false if v holds an
// array or object inside itself.
func (w *jsonWriter) value(v any) bool {
	switch v := v.(type) {
	case NullType:
		w.b.WriteString("null")
	case float64:
		if v != v || v-v != 0 { // NaN or an infinity
			w.b.WriteString("null")
		} else {
			w.b.WriteString(NumberToString(v))
		}
	case string:
		w.b.WriteString(quoteJSON(v))
	case bool:
		w.b.WriteString(strconv.FormatBool(v))
	case jsArray:
		if !w.push(v.a) {
			return false
		}
		w.b.WriteByte('[')
		for i := range v.len() {
			if i > 0 {
				w.b.WriteByte(',')
			}
			// An undefined element, and a function, is null.
			if e := v.elem(i); e == Undefined || isFunction(e) {
				w.b.WriteString("null")
			} else if !w.value(e) {
				return false
			}
		}
		w.b.WriteByte(']')
		w.stack = w.stack[:len(w.stack)-1]
	case jsObject:
		if !w.push(v.o) {
			return false
		}
		w.b.WriteByte('{')
		first := true
		for _, p := range v.props() {
			// A property holding undefined or a function is left out.
			if p.value == Undefined || isFunction(p.value) {
				continue
			}
			if !first {
				w.b.WriteByte(',')
			}
			first = false
			w.b.WriteString(quoteJSON(p.name))
			w.b.WriteByte(':')
			if !w.value(p.value) {
				return false
			}
		}
		w.b.WriteByte('}')
		w.stack = w.stack[:len(w.stack)-1]
	case jsCollection:
		// A Map or a Set has no enumerable properties.
		w.b.WriteString("{}")
	default:
		badArg(v)
	}
	return true
}

// isFunction reports whether v is a function value (see Function).
func isFunction(v any) bool {
	_, ok := v.(Function)
	return ok
}

// push enters the array or object id, unless it is already being written.
func (w *jsonWriter) push(id any) bool {
	for _, s := range w.stack {
		if s == id {
			return false
		}
	}
	w.stack = append(w.stack, id)
	return true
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
