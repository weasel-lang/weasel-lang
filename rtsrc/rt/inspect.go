package rt

import (
	"math"
	"strconv"
	"strings"
	"unicode"
)

// Printing arrays, null and undefined: the console functions turn each
// argument into the JavaScript value it stands for (toJS), and format arrays
// as Node.js's util.inspect does (inspector, after formatList,
// reduceToSingleString and groupArrayElements in Node.js 26's
// lib/internal/util/inspect.js).

// WithNulls marks the absent values at the given depths of v as null, for
// printing: depth 0 is v itself, 1 its elements, 2 their elements, and so
// on. An empty Opt and a nil array stand for undefined or for null, as the
// TypeScript type they represent says; generated code wraps a console
// argument whose type has null where its representation has an Opt or a
// reference. A Nullish knows which absent value it holds and needs no mark.
func WithNulls(v any, depths ...int) any {
	var mask uint64
	for _, d := range depths {
		mask |= 1 << d
	}
	return withNulls{v: v, mask: mask}
}

// withNulls is a console argument marked by WithNulls.
type withNulls struct {
	v    any
	mask uint64 // bit d: the absent values at depth d are null
}

// arrayLike is implemented by every *Array instantiation.
type arrayLike interface {
	isNil() bool
	jsLen() int
	jsElem(i int) any
}

// jsArray is an array as a JavaScript value: its elements, at depth depth,
// are converted by toJS when they are read.
type jsArray struct {
	a     arrayLike
	nulls uint64
	depth int
}

func (a jsArray) len() int { return a.a.jsLen() }

func (a jsArray) elem(i int) any { return toJS(a.a.jsElem(i), a.nulls, a.depth+1) }

// jsValue returns the JavaScript value that a console argument stands for:
// a float64, string or bool, Undefined, Null, or a jsArray.
func jsValue(v any) any {
	if w, ok := v.(withNulls); ok {
		return toJS(w.v, w.mask, 0)
	}
	return toJS(v, 0, 0)
}

// toJS returns the JavaScript value of v, found at depth depth of a console
// argument whose absent values are null at the depths in nulls.
func toJS(v any, nulls uint64, depth int) any {
	absent := func() any {
		if nulls&(1<<depth) != 0 {
			return Null
		}
		return Undefined
	}
	switch x := v.(type) {
	case float64, string, bool, UndefinedType, NullType:
		return v
	case optional:
		if inner, ok := x.get(); ok {
			return toJS(inner, nulls, depth)
		}
		return absent()
	case nullishValue:
		return toJS(x.boxed(), nulls, depth)
	case arrayLike:
		if x.isNil() {
			return absent()
		}
		return jsArray{a: x, nulls: nulls, depth: depth}
	}
	badArg(v)
	return nil
}

// arrayToString converts an array to a string as JavaScript's String(a)
// does: the elements joined with commas, with null and undefined as empty
// strings.
func arrayToString(a jsArray) string {
	var b strings.Builder
	for i := range a.len() {
		if i > 0 {
			b.WriteByte(',')
		}
		switch e := a.elem(i).(type) {
		case UndefinedType, NullType:
		default:
			b.WriteString(toJSString(e))
		}
	}
	return b.String()
}

// arrayToJSON formats an array as JSON.stringify does: undefined, NaN and
// the infinities are null.
func arrayToJSON(a jsArray) string {
	var b strings.Builder
	b.WriteByte('[')
	for i := range a.len() {
		if i > 0 {
			b.WriteByte(',')
		}
		if _, ok := a.elem(i).(UndefinedType); ok {
			b.WriteString("null")
			continue
		}
		b.WriteString(jsonStringify(a.elem(i)))
	}
	b.WriteByte(']')
	return b.String()
}

// Options of util.inspect that the console functions use.
const (
	inspectDepth          = 2   // depth
	inspectMaxArrayLength = 100 // maxArrayLength
	inspectCompact        = 3   // compact
)

// inspector holds the state of one util.inspect call (its ctx).
type inspector struct {
	depth        int  // how deep arrays are shown: depth
	showHidden   bool // showHidden, which lists an array's length
	indentation  int  // indentationLvl
	currentDepth int  // currentDepth
}

// inspect formats a JavaScript value (see jsValue) as util.inspect does with
// the default options.
func inspect(v any) string {
	c := inspector{depth: inspectDepth}
	return c.value(v, 0)
}

// inspectDepthZero formats v as util.format's %s does an array:
// util.inspect with depth 0.
func inspectDepthZero(v any) string {
	c := inspector{depth: 0}
	return c.value(v, 0)
}

// inspectHidden formats v as util.format's %o does: util.inspect with
// showHidden and depth 4.
func inspectHidden(v any) string {
	c := inspector{depth: 4, showHidden: true}
	return c.value(v, 0)
}

// value formats v (formatValue), recurseTimes being the depth it is at.
func (c *inspector) value(v any, recurseTimes int) string {
	switch v := v.(type) {
	case jsArray:
		return c.array(v, recurseTimes)
	case float64:
		return inspectNumber(v)
	case string:
		return inspectString(v, c.indentation)
	case bool, UndefinedType, NullType:
		return toJSString(v)
	}
	badArg(v)
	return ""
}

// array formats an array (formatRaw with formatArray).
func (c *inspector) array(a jsArray, recurseTimes int) string {
	n := a.len()
	if n == 0 && !c.showHidden {
		return "[]"
	}
	if recurseTimes > c.depth {
		return "[Array]"
	}
	recurseTimes++
	c.currentDepth = recurseTimes
	shown := min(n, inspectMaxArrayLength)
	output := make([]string, 0, shown+2)
	for i := range shown {
		e := a.elem(i)
		if _, ok := e.(UndefinedType); ok {
			output = append(output, "undefined")
			continue
		}
		c.indentation += 2
		output = append(output, c.value(e, recurseTimes))
		c.indentation -= 2
	}
	if remaining := n - shown; remaining > 0 {
		s := "... " + strconv.Itoa(remaining) + " more item"
		if remaining > 1 {
			s += "s"
		}
		output = append(output, s)
	}
	if c.showHidden {
		output = append(output, "[length]: "+inspectNumber(float64(n)))
	}
	return c.reduceToSingleString(output, recurseTimes, a)
}

// reduceToSingleString lays out the entries of an array on one line, if
// they fit and are not nested too deep, else one entry (or one group of
// entries) per line.
func (c *inspector) reduceToSingleString(output []string, recurseTimes int, a jsArray) string {
	entries := len(output)
	if entries > 6 {
		output = c.groupArrayElements(output, a)
	}
	if c.currentDepth-recurseTimes < inspectCompact && entries == len(output) {
		start := len(output) + c.indentation + len("[") + 10
		if isBelowBreakLength(output, start) {
			joined := strings.Join(output, ", ")
			if !strings.Contains(joined, "\n") {
				return "[ " + joined + " ]"
			}
		}
	}
	indentation := "\n" + strings.Repeat(" ", c.indentation)
	return "[" + indentation + "  " + strings.Join(output, ","+indentation+"  ") + indentation + "]"
}

// isBelowBreakLength reports whether the entries fit on one line of
// inspectBreakLength, counting their lengths in UTF-16 code units.
func isBelowBreakLength(output []string, start int) bool {
	total := len(output) + start
	if total+len(output) > inspectBreakLength {
		return false
	}
	for _, s := range output {
		total += utf16Len(s)
		if total > inspectBreakLength {
			return false
		}
	}
	return true
}

// groupArrayElements arranges the entries of an array of more than six
// entries in columns, if they are short enough and of similar width. The
// widths are display widths (see displayWidth).
func (c *inspector) groupArrayElements(output []string, a jsArray) []string {
	const separatorSpace = 2
	totalLength, maxLength := 0, 0
	outputLength := len(output)
	if inspectMaxArrayLength < len(output) {
		// The "... n more items" entry is not grouped.
		outputLength--
	}
	dataLen := make([]int, outputLength)
	for i := range outputLength {
		n := displayWidth(output[i])
		dataLen[i] = n
		totalLength += n + separatorSpace
		maxLength = max(maxLength, n)
	}
	actualMax := maxLength + separatorSpace
	if !(actualMax*3+c.indentation < inspectBreakLength &&
		(float64(totalLength)/float64(actualMax) > 5 || maxLength <= 6)) {
		return output
	}
	const approxCharHeights = 2.5
	averageBias := math.Sqrt(float64(actualMax) - float64(totalLength)/float64(len(output)))
	biasedMax := math.Max(float64(actualMax)-3-averageBias, 1)
	columns := math.Min(
		math.Min(
			jsRound(math.Sqrt(approxCharHeights*biasedMax*float64(outputLength))/biasedMax),
			math.Floor(float64(inspectBreakLength-c.indentation)/float64(actualMax)),
		),
		math.Min(inspectCompact*4, 15),
	)
	if columns <= 1 {
		return output
	}
	cols := int(columns)
	maxLineLength := make([]int, cols)
	for i := range cols {
		lineMax := 0
		for j := i; j < outputLength; j += cols {
			lineMax = max(lineMax, dataLen[j])
		}
		maxLineLength[i] = lineMax + separatorSpace
	}
	// Numbers are aligned to the right, anything else to the left. As in
	// JavaScript, the test reads the array at the index of every entry,
	// "... more items" and "[length]" included: past the end, an element
	// is undefined, which is not a number.
	padStart := true
	for i := range output {
		if i >= a.len() {
			padStart = false
			break
		}
		if _, ok := a.elem(i).(float64); !ok {
			padStart = false
			break
		}
	}
	var tmp []string
	for i := 0; i < outputLength; i += cols {
		last := min(i+cols, outputLength)
		var b strings.Builder
		j := i
		for ; j < last-1; j++ {
			padding := maxLineLength[j-i] + utf16Len(output[j]) - dataLen[j]
			b.WriteString(pad(output[j]+", ", padding, padStart))
		}
		if padStart {
			padding := maxLineLength[j-i] + utf16Len(output[j]) - dataLen[j] - separatorSpace
			b.WriteString(pad(output[j], padding, true))
		} else {
			b.WriteString(output[j])
		}
		tmp = append(tmp, b.String())
	}
	if inspectMaxArrayLength < len(output) {
		tmp = append(tmp, output[outputLength])
	}
	return tmp
}

// pad pads s with spaces to the length n in UTF-16 code units, at the start
// (padStart) or at the end (padEnd).
func pad(s string, n int, start bool) string {
	fill := n - utf16Len(s)
	if fill <= 0 {
		return s
	}
	if start {
		return strings.Repeat(" ", fill) + s
	}
	return s + strings.Repeat(" ", fill)
}

// jsRound is JavaScript's Math.round: halves round up, toward +Infinity.
func jsRound(x float64) float64 { return math.Floor(x + 0.5) }

// displayWidth returns the number of columns that Node.js's getStringWidth
// gives the entry s of an inspected array: one per printable ASCII
// character, none for a control character (the newlines of a nested array
// laid out on several lines). For other characters Node.js uses ICU's
// East Asian width and emoji data, which the runtime does not have; it knows
// only the code points from U+00A0 to U+052F (Latin, Greek and Cyrillic),
// where that rule gives no columns to a combining mark or format character
// other than the soft hyphen, and one to any other. A wider character traps:
// printing an array of more than six entries that holds one is not
// supported yet.
func displayWidth(s string) int {
	n := 0
	for _, r := range s {
		switch {
		case r < 0x7F:
			if r >= 0x20 {
				n++
			}
		case r < 0xA0:
			// DEL and the C1 controls (which util.inspect escapes).
		case r >= 0xA0 && r <= 0x52F:
			if r == 0xAD || !unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf, unicode.Cc) {
				n++
			}
		default:
			Trapf("printing an array of more than 6 elements that holds the character U+%04X is not supported yet: Node.js lays it out by the character's display width", r)
		}
	}
	return n
}
