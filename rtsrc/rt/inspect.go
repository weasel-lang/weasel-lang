package rt

import (
	"math"
	"strconv"
	"strings"
	"unicode"
)

// Printing arrays, objects, null and undefined: the console functions turn
// each argument into the JavaScript value it stands for (toJS), and format
// arrays and objects as Node.js's util.inspect does (inspector, after
// formatValue, formatRaw, formatProperty, reduceToSingleString and
// groupArrayElements in Node.js 26's lib/internal/util/inspect.js).

// WithNulls marks the absent values at the given depths of v as null, for
// printing: depth 0 is v itself, 1 its elements, 2 their elements, and so
// on; the keys and the values of a Map are both at the next depth, and so are
// the values of a dictionary. An empty Opt and a nil array stand for undefined or for null, as the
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

// arrayLike is implemented by every *Array instantiation, and by jsTuple.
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

func (a jsArray) elem(i int) any {
	if t, ok := a.a.(jsTuple); ok {
		// Each element of a tuple has a type, and so marks, of its own.
		return toJS(t.jsElem(i), t.t.Props[i].Nulls, 0)
	}
	return toJS(a.a.jsElem(i), a.nulls, a.depth+1)
}

// collection is implemented by every *Map and *Set instantiation.
type collection interface {
	isNil() bool
	jsKind() string // "Map" or "Set"
	jsSize() int
	// jsEntries calls yield for each entry in order, with a Set's value as
	// k, until yield returns false.
	jsEntries(yield func(k, v any) bool)
}

// jsCollection is a Map or a Set as a JavaScript value: its keys and values,
// both at depth depth+1, are converted by toJS when they are read.
type jsCollection struct {
	c     collection
	nulls uint64
	depth int
}

// jsValue returns the JavaScript value that a console argument stands for:
// a float64, string or bool, Undefined, Null, a jsArray, a jsCollection or a
// jsObject.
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
	case nil:
		// A nil Go interface: an absent value of a behavioural interface.
		return absent()
	case float64, string, bool, UndefinedType, NullType, Function:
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
	case collection:
		if x.isNil() {
			return absent()
		}
		return jsCollection{c: x, nulls: nulls, depth: depth}
	case dictLike:
		if x.isNil() {
			return absent()
		}
		return jsObject{o: x, t: x.JSObject(), nulls: nulls, depth: depth}
	case SelfObject:
		// A class's object seen as one of its base classes: the object as
		// its own class, the most-derived (see SelfObject).
		o := x.JSSelf()
		if o == nil {
			return absent()
		}
		return jsObject{o: o, t: o.JSObject()}
	case Object:
		t := x.JSObject()
		if t == nil {
			return absent()
		}
		if t.Tuple {
			return jsArray{a: jsTuple{o: x, t: t}}
		}
		return jsObject{o: x, t: t}
	}
	badArg(v)
	return nil
}

// arrayToString converts an array to a string as JavaScript's String(a)
// does: the elements joined with commas, with null and undefined as empty
// strings, and an array inside itself (see joinArray) too.
func arrayToString(a jsArray) string { return joinArray(a, ",") }

// Options of util.inspect that the console functions use.
const (
	inspectDepth          = 2   // depth
	inspectMaxArrayLength = 100 // maxArrayLength
	inspectCompact        = 3   // compact
)

// inspector holds the state of one util.inspect call (its ctx).
type inspector struct {
	depth        int  // how deep arrays and objects are shown: depth
	showHidden   bool // showHidden, which lists an array's length
	indentation  int  // indentationLvl
	currentDepth int  // currentDepth
	// seen holds the arrays and objects being formatted, outermost first
	// (their identities, see identity); circular numbers those that were
	// met again inside themselves, in the order they were met (circular).
	seen     []any
	circular map[any]int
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

// value formats v (formatValue), recurseTimes being the depth it is at. An
// array or object that is being formatted already, further out, is a
// circular reference: [Circular *n].
func (c *inspector) value(v any, recurseTimes int) string {
	switch v := v.(type) {
	case jsArray:
		if s, ok := c.circularRef(v.a); ok {
			return s
		}
		return c.array(v, recurseTimes)
	case jsCollection:
		if s, ok := c.circularRef(v.c); ok {
			return s
		}
		return c.collection(v, recurseTimes)
	case jsObject:
		if s, ok := c.circularRef(v.o); ok {
			return s
		}
		return c.object(v, recurseTimes)
	case float64:
		return inspectNumber(v)
	case string:
		return inspectString(v, c.indentation)
	case bool, UndefinedType, NullType:
		return toJSString(v)
	case Function:
		return c.function(v, recurseTimes)
	}
	badArg(v)
	return ""
}

// circularRef returns [Circular *n] if the array or object id (a pointer
// in an interface) is being formatted already, numbering it if it is the
// first time it is met so.
func (c *inspector) circularRef(id any) (string, bool) {
	found := false
	for _, s := range c.seen {
		if s == id {
			found = true
			break
		}
	}
	if !found {
		return "", false
	}
	if c.circular == nil {
		c.circular = map[any]int{}
	}
	index, ok := c.circular[id]
	if !ok {
		index = len(c.circular) + 1
		c.circular[id] = index
	}
	return "[Circular *" + strconv.Itoa(index) + "]", true
}

// ref returns the <ref *n> that is written before the array or object id
// if it was met as a circular reference inside itself, else "".
func (c *inspector) ref(id any) string {
	if index, ok := c.circular[id]; ok {
		return "<ref *" + strconv.Itoa(index) + ">"
	}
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
	c.seen = append(c.seen, a.a)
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
		output = append(output, remainingText(remaining))
	}
	if c.showHidden {
		output = append(output, "[length]: "+inspectNumber(float64(n)))
	}
	base := c.ref(a.a)
	c.seen = c.seen[:len(c.seen)-1]
	return c.reduceToSingleString(output, base, "[", "]", &a, recurseTimes)
}

// remainingText is the entry for the n elements or entries that are not
// shown.
func remainingText(n int) string {
	s := "... " + strconv.Itoa(n) + " more item"
	if n > 1 {
		s += "s"
	}
	return s
}

// collection formats a Map or a Set (formatRaw with formatMap or formatSet).
func (c *inspector) collection(v jsCollection, recurseTimes int) string {
	n, kind := v.c.jsSize(), v.c.jsKind()
	brace := kind + "(" + strconv.Itoa(n) + ") {"
	if n == 0 {
		return brace + "}"
	}
	if recurseTimes > c.depth {
		return "[" + kind + "]"
	}
	recurseTimes++
	c.seen = append(c.seen, v.c)
	c.currentDepth = recurseTimes
	output := make([]string, 0, min(n, inspectMaxArrayLength+1))
	c.indentation += 2
	v.c.jsEntries(func(key, val any) bool {
		if len(output) == inspectMaxArrayLength {
			output = append(output, remainingText(n-inspectMaxArrayLength))
			return false
		}
		s := c.value(toJS(key, v.nulls, v.depth+1), recurseTimes)
		if kind == "Map" {
			s += " => " + c.value(toJS(val, v.nulls, v.depth+1), recurseTimes)
		}
		output = append(output, s)
		return true
	})
	c.indentation -= 2
	base := c.ref(v.c)
	c.seen = c.seen[:len(c.seen)-1]
	return c.reduceToSingleString(output, base, brace, "}", nil, recurseTimes)
}

// object formats an object (formatRaw, formatProperty): its properties in
// property order, after its class name if it has one. With showHidden, the
// accessors of a class follow, as getConstructorName's protoProps.
func (c *inspector) object(o jsObject, recurseTimes int) string {
	props := o.props()
	brace := "{"
	if o.t.Name != "" {
		brace = o.t.Name + " {"
	}
	var protoProps []string
	if c.showHidden && recurseTimes <= c.depth {
		for _, a := range o.t.Accessors {
			kind := "[Getter/Setter]"
			switch {
			case !a.Set:
				kind = "[Getter]"
			case !a.Get:
				kind = "[Setter]"
			}
			protoProps = append(protoProps, "["+a.Name+"]: "+kind)
		}
	}
	if len(props) == 0 && len(protoProps) == 0 {
		return brace + "}"
	}
	if recurseTimes > c.depth {
		if o.t.Name == "" {
			return "[Object]"
		}
		return "[" + o.t.Name + "]"
	}
	recurseTimes++
	c.seen = append(c.seen, o.o)
	c.currentDepth = recurseTimes
	output := make([]string, len(props))
	for i, p := range props {
		var s string
		if _, ok := p.value.(UndefinedType); ok {
			s = "undefined"
		} else {
			c.indentation += 2
			s = c.value(p.value, recurseTimes)
			c.indentation -= 2
		}
		output[i] = inspectKey(p.name) + ": " + s
	}
	output = append(output, protoProps...)
	base := c.ref(o.o)
	c.seen = c.seen[:len(c.seen)-1]
	return c.reduceToSingleString(output, base, brace, "}", nil, recurseTimes)
}

// inspectKey writes a property name as util.inspect does: as it is if it
// is an ASCII identifier, else quoted as a string.
func inspectKey(name string) string {
	if name == "__proto__" {
		return "['__proto__']"
	}
	if isKeyIdentifier(name) {
		return name
	}
	return quoteString(name, "")
}

// isKeyIdentifier reports whether name matches util.inspect's
// /^[a-zA-Z_][a-zA-Z_0-9]*$/.
func isKeyIdentifier(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		b := name[i]
		switch {
		case b == '_' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z':
		case b >= '0' && b <= '9' && i > 0:
		default:
			return false
		}
	}
	return true
}

// reduceToSingleString lays out the entries of an array (a is the array),
// or of an object, a Map or a Set (a is nil), between the braces open and close, after base
// (a <ref *n>) if it is not "": on one line, if they fit and are not
// nested too deep, else one entry (or one group of an array's entries) per
// line.
func (c *inspector) reduceToSingleString(output []string, base, open, close string, a *jsArray, recurseTimes int) string {
	entries := len(output)
	if a != nil && entries > 6 {
		output = c.groupArrayElements(output, *a)
	}
	prefix := ""
	if base != "" {
		prefix = base + " "
	}
	if c.currentDepth-recurseTimes < inspectCompact && entries == len(output) {
		start := len(output) + c.indentation + utf16Len(open) + len(base) + 10
		if isBelowBreakLength(output, start) {
			joined := strings.Join(output, ", ")
			if !strings.Contains(joined, "\n") {
				return prefix + open + " " + joined + " " + close
			}
		}
	}
	indentation := "\n" + strings.Repeat(" ", c.indentation)
	return prefix + open + indentation + "  " + strings.Join(output, ","+indentation+"  ") + indentation + close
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
