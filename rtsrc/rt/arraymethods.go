package rt

import (
	"math"
	"reflect"
	"slices"
	"strings"
)

// The methods of Array.prototype, with the semantics of the ECMAScript
// specification for dense arrays.
//
// The methods that call back (ForEach, ArrayMap, Filter, Some, Every,
// ArrayReduce, Reduce, the Find family) pass the callback the element, its
// index and the array, as JavaScript does; generated code adapts a callback
// that declares fewer parameters. As the specification says, they read the
// length once, before the first call. ForEach, ArrayMap, Filter, Some,
// Every, ArrayReduce and Reduce then visit an index only while it is still below the current
// length (the specification's HasProperty test, for an array without holes),
// so elements pushed during the iteration are not visited and elements
// popped are skipped. The Find family reads every index below the first
// length (the specification's Get), which gives the callback undefined for a
// popped element; that traps here, as does ArrayMap when an element it
// should map is gone, which leaves a hole in JavaScript's result.
//
// Methods whose result depends on the element type in a way that Go methods
// cannot express (an element type of their own, or equality, which needs
// comparable) are generic functions: ArrayMap, ArrayFilterAs, ArrayReduce,
// ArrayIndexOf, ArrayLastIndexOf and ArrayIncludes.
//
// Index arguments are numbers converted as the specification's
// ToIntegerOrInfinity does: truncated toward zero, NaN as 0, the infinities
// kept. A relative index (start and end of Slice, Fill and Splice) counts
// from the end if it is negative and is clamped to the array. Generated code
// passes an omitted or undefined start, index or count as 0 (as JavaScript
// converts undefined), and an omitted or undefined end, the omitted
// fromIndex of lastIndexOf and the omitted deleteCount of splice as
// +Infinity, which the specification treats the same.

// --- Iteration ---

// ForEach calls f for each element, the JavaScript method forEach.
func (a *Array[T]) ForEach(f func(v T, i float64, a *Array[T])) {
	n := len(a.elems)
	for k := 0; k < n; k++ {
		if k < len(a.elems) {
			f(a.elems[k], float64(k), a)
		}
	}
}

// ArrayMap returns a new array of the results of f for each element, the
// JavaScript method map. It traps if the array gets shorter during the call
// so that an element to map is gone: JavaScript's result would have a hole
// there, and arrays with holes are not supported.
func ArrayMap[T, U any](a *Array[T], f func(T, float64, *Array[T]) U) *Array[U] {
	n := len(a.elems)
	out := make([]U, n)
	for k := 0; k < n; k++ {
		if k >= len(a.elems) {
			Trapf("map: the array got shorter during the call, from %d to %d elements, which would leave a hole in the result; arrays with holes are not supported", n, len(a.elems))
		}
		out[k] = f(a.elems[k], float64(k), a)
	}
	return &Array[U]{elems: out}
}

// Filter returns a new array of the elements for which f returns true, the
// JavaScript method filter.
func (a *Array[T]) Filter(f func(T, float64, *Array[T]) bool) *Array[T] {
	return ArrayFilterAs(a, f, func(v T) T { return v })
}

// ArrayFilterAs is Filter for a predicate that narrows the element type
// (xs.filter((x): x is number => x !== undefined)): it returns the elements
// for which f returns true, converted by conv to the narrowed type.
func ArrayFilterAs[T, U any](a *Array[T], f func(T, float64, *Array[T]) bool, conv func(T) U) *Array[U] {
	n := len(a.elems)
	out := make([]U, 0)
	for k := 0; k < n; k++ {
		if k < len(a.elems) {
			if v := a.elems[k]; f(v, float64(k), a) {
				out = append(out, conv(v))
			}
		}
	}
	return &Array[U]{elems: out}
}

// Some reports whether f returns true for some element, the JavaScript
// method some. It stops at the first.
func (a *Array[T]) Some(f func(T, float64, *Array[T]) bool) bool {
	n := len(a.elems)
	for k := 0; k < n; k++ {
		if k < len(a.elems) && f(a.elems[k], float64(k), a) {
			return true
		}
	}
	return false
}

// Every reports whether f returns true for every element, the JavaScript
// method every. It stops at the first for which f returns false.
func (a *Array[T]) Every(f func(T, float64, *Array[T]) bool) bool {
	n := len(a.elems)
	for k := 0; k < n; k++ {
		if k < len(a.elems) && !f(a.elems[k], float64(k), a) {
			return false
		}
	}
	return true
}

// ArrayReduce returns the result of calling f with the result so far,
// starting with init, and each element, the JavaScript method reduce with an
// initial value.
func ArrayReduce[T, U any](a *Array[T], f func(acc U, v T, i float64, a *Array[T]) U, init U) U {
	acc := init
	n := len(a.elems)
	for k := 0; k < n; k++ {
		if k < len(a.elems) {
			acc = f(acc, a.elems[k], float64(k), a)
		}
	}
	return acc
}

// Reduce returns the result of calling f with the result so far, starting
// with the first element, and each following element, the JavaScript method
// reduce without an initial value. On an empty array it throws JavaScript's
// TypeError, with V8's message.
func (a *Array[T]) Reduce(f func(acc T, v T, i float64, a *Array[T]) T) T {
	n := len(a.elems)
	if n == 0 {
		Throw(NewTypeError("Reduce of empty array with no initial value"))
	}
	acc := a.elems[0]
	for k := 1; k < n; k++ {
		if k < len(a.elems) {
			acc = f(acc, a.elems[k], float64(k), a)
		}
	}
	return acc
}

// find returns the first index from 0 (or from the end, if last) for which f
// returns true, or -1: the Find family's FindViaPredicate.
func (a *Array[T]) find(f func(T, float64, *Array[T]) bool, last bool, method string) int {
	n := len(a.elems)
	for j := 0; j < n; j++ {
		k := j
		if last {
			k = n - 1 - j
		}
		if k >= len(a.elems) {
			Trapf("%s: the array got shorter during the call, from %d to %d elements, so the callback would get undefined for a missing element, which its type does not allow", method, n, len(a.elems))
		}
		if f(a.elems[k], float64(k), a) {
			return k
		}
	}
	return -1
}

// Find returns the first element for which f returns true, or undefined, the
// JavaScript method find.
func (a *Array[T]) Find(f func(T, float64, *Array[T]) bool) Opt[T] {
	if k := a.find(f, false, "find"); k >= 0 {
		return Some(a.elems[k])
	}
	return None[T]()
}

// FindLast returns the last element for which f returns true, or undefined,
// the JavaScript method findLast. It calls f from the last element down.
func (a *Array[T]) FindLast(f func(T, float64, *Array[T]) bool) Opt[T] {
	if k := a.find(f, true, "findLast"); k >= 0 {
		return Some(a.elems[k])
	}
	return None[T]()
}

// FindIndex returns the index of the first element for which f returns
// true, or -1, the JavaScript method findIndex.
func (a *Array[T]) FindIndex(f func(T, float64, *Array[T]) bool) float64 {
	return float64(a.find(f, false, "findIndex"))
}

// FindLastIndex returns the index of the last element for which f returns
// true, or -1, the JavaScript method findLastIndex.
func (a *Array[T]) FindLastIndex(f func(T, float64, *Array[T]) bool) float64 {
	return float64(a.find(f, true, "findLastIndex"))
}

// Predicate returns f as a predicate: a callback that tests the result of f
// with truthy, for a predicate whose result is not a boolean
// (xs.filter((s) => s), which keeps the non-empty strings).
func Predicate[T, R any](f func(T, float64, *Array[T]) R, truthy func(R) bool) func(T, float64, *Array[T]) bool {
	return func(v T, i float64, a *Array[T]) bool { return truthy(f(v, i, a)) }
}

// --- Indices ---

// toIntegerOrInfinity converts the number x to an integer as the
// specification's ToIntegerOrInfinity does: truncated toward zero, NaN and
// -0 as 0, the infinities kept.
func toIntegerOrInfinity(x float64) float64 {
	if x != x {
		return 0
	}
	return math.Trunc(x) + 0 // + 0 turns -0 into 0
}

// relativeIndex converts the relative index x of an array of length n to an
// index from 0 to n: from the end if x is negative, clamped to the array.
func relativeIndex(x float64, n int) int {
	rel := toIntegerOrInfinity(x)
	if rel < 0 {
		return int(math.Max(float64(n)+rel, 0))
	}
	return int(math.Min(rel, float64(n)))
}

// At returns the element at the index i, counted from the end if i is
// negative, or undefined if there is none: the JavaScript method at.
func (a *Array[T]) At(i float64) Opt[T] {
	rel := toIntegerOrInfinity(i)
	if rel < 0 {
		rel += float64(len(a.elems))
	}
	if rel < 0 || rel >= float64(len(a.elems)) {
		return None[T]()
	}
	return Some(a.elems[int(rel)])
}

// --- Searching ---

// ArrayIndexOf returns the first index from fromIndex on whose element is
// strictly equal (===) to v, or -1, the JavaScript method indexOf. NaN is
// equal to nothing and -0 equals 0, as with Go's ==.
func ArrayIndexOf[T comparable](a *Array[T], v T, fromIndex float64) float64 {
	for k := relativeIndex(fromIndex, len(a.elems)); k < len(a.elems); k++ {
		if a.elems[k] == v {
			return float64(k)
		}
	}
	return -1
}

// ArrayLastIndexOf returns the last index, from fromIndex down, whose
// element is strictly equal (===) to v, or -1, the JavaScript method
// lastIndexOf. A negative fromIndex counts from the end; JavaScript's
// default, when it is omitted, is +Infinity (the last element).
func ArrayLastIndexOf[T comparable](a *Array[T], v T, fromIndex float64) float64 {
	n := len(a.elems)
	rel := toIntegerOrInfinity(fromIndex)
	var k float64
	if rel >= 0 {
		k = math.Min(rel, float64(n-1))
	} else {
		k = float64(n) + rel
	}
	for i := int(math.Max(k, -1)); i >= 0; i-- {
		if a.elems[i] == v {
			return float64(i)
		}
	}
	return -1
}

// ArrayIncludes reports whether an element from fromIndex on is equal to v
// by SameValueZero, the JavaScript method includes: as ===, except that NaN
// equals NaN (an element that is not equal to itself holds a NaN).
func ArrayIncludes[T comparable](a *Array[T], v T, fromIndex float64) bool {
	vNaN := v != v
	for k := relativeIndex(fromIndex, len(a.elems)); k < len(a.elems); k++ {
		if e := a.elems[k]; e == v || vNaN && e != e {
			return true
		}
	}
	return false
}

// --- Copying ---

// Slice returns a new array of the elements from start up to end (not
// included), the JavaScript method slice. Both count from the end if
// negative.
func (a *Array[T]) Slice(start, end float64) *Array[T] {
	s, e := relativeIndex(start, len(a.elems)), relativeIndex(end, len(a.elems))
	if s >= e {
		return &Array[T]{elems: []T{}}
	}
	return &Array[T]{elems: slices.Clone(a.elems[s:e])}
}

// Concat returns a new array of the elements of a followed by those of each
// of arrays, the JavaScript method concat. Generated code passes an argument
// that is a single element as a new array of one element.
func (a *Array[T]) Concat(arrays ...*Array[T]) *Array[T] {
	n := len(a.elems)
	for _, b := range arrays {
		n += len(b.elems)
	}
	out := make([]T, 0, n)
	out = append(out, a.elems...)
	for _, b := range arrays {
		out = append(out, b.elems...)
	}
	return &Array[T]{elems: out}
}

// Join returns the elements converted to strings and separated by sep, the
// JavaScript method join (whose default separator is ","). Numbers convert as
// NumberToString does, booleans to "true" and "false", null and undefined to
// the empty string, and arrays to their elements joined with ",".
func (a *Array[T]) Join(sep string) string {
	return joinArray(jsArray{a: a}, sep)
}

// --- Changing ---

// Pop removes the last element and returns it, or undefined if the array is
// empty, the JavaScript method pop.
func (a *Array[T]) Pop() Opt[T] {
	n := len(a.elems)
	if n == 0 {
		return None[T]()
	}
	v := a.elems[n-1]
	var zero T
	a.elems[n-1] = zero // no reference from the spare capacity
	a.elems = a.elems[:n-1]
	return Some(v)
}

// Shift removes the first element and returns it, or undefined if the array
// is empty, the JavaScript method shift.
func (a *Array[T]) Shift() Opt[T] {
	if len(a.elems) == 0 {
		return None[T]()
	}
	v := a.elems[0]
	var zero T
	a.elems[0] = zero
	a.elems = a.elems[1:]
	return Some(v)
}

// Unshift inserts vs at the start and returns the new length, the
// JavaScript method unshift.
func (a *Array[T]) Unshift(vs ...T) float64 {
	a.elems = slices.Insert(a.elems, 0, vs...)
	return float64(len(a.elems))
}

// Splice removes deleteCount elements from start on, inserts items in their
// place, and returns a new array of the removed elements, the JavaScript
// method splice. start counts from the end if negative; deleteCount is
// clamped to the elements from start on (+Infinity removes them all, as
// JavaScript does when it is omitted).
func (a *Array[T]) Splice(start, deleteCount float64, items ...T) *Array[T] {
	n := len(a.elems)
	s := relativeIndex(start, n)
	dc := int(math.Min(math.Max(toIntegerOrInfinity(deleteCount), 0), float64(n-s)))
	removed := slices.Clone(a.elems[s : s+dc])
	if removed == nil {
		removed = []T{}
	}
	a.elems = slices.Replace(a.elems, s, s+dc, items...)
	return &Array[T]{elems: removed}
}

// Reverse reverses the elements in place and returns a, the JavaScript
// method reverse.
func (a *Array[T]) Reverse() *Array[T] {
	slices.Reverse(a.elems)
	return a
}

// Fill sets the elements from start up to end (not included) to v and
// returns a, the JavaScript method fill. Both count from the end if
// negative.
func (a *Array[T]) Fill(v T, start, end float64) *Array[T] {
	s, e := relativeIndex(start, len(a.elems)), relativeIndex(end, len(a.elems))
	for k := s; k < e; k++ {
		a.elems[k] = v
	}
	return a
}

// --- Sorting ---

// Sort sorts the elements in place by their string forms, in UTF-16
// code-unit order (CompareUTF16), and returns a: the JavaScript method sort
// without a comparator, so [10, 9, 1] sorts to [1, 10, 9]. The sort is
// stable (V8's TimSort), and undefined elements go last. The absent elements of an Opt or a
// reference element type are undefined; see SortNulls.
func (a *Array[T]) Sort() *Array[T] { return a.sort(nil, false) }

// SortNulls is Sort for an element type T | null whose absent value, an
// empty Opt or nil, is null: null sorts as the string "null".
func (a *Array[T]) SortNulls() *Array[T] { return a.sort(nil, true) }

// SortFunc sorts the elements in place with the comparator cmp and returns
// a, the JavaScript method sort with a comparator: x goes before y if
// cmp(x, y) is negative. A result of NaN counts as 0. The sort is V8's
// TimSort, stable, with V8's sequence of calls to cmp, and undefined
// elements go last without being passed to cmp. The absent
// elements of an Opt or a reference element type are undefined; see
// SortFuncNulls.
func (a *Array[T]) SortFunc(cmp func(x, y T) float64) *Array[T] { return a.sort(cmp, false) }

// SortFuncNulls is SortFunc for an element type T | null whose absent value,
// an empty Opt or nil, is null: null elements are passed to cmp.
func (a *Array[T]) SortFuncNulls(cmp func(x, y T) float64) *Array[T] { return a.sort(cmp, true) }

// sort implements the Sort methods as V8 does (ArrayTimSort, see
// timsort.go): it copies the elements that are not undefined (nulls: an
// absent Opt or nil element is null, not undefined) into a work array,
// counting the undefined ones, sorts the work array with V8's TimSort, which
// makes the same comparator calls in the same order, and writes it back
// followed by the undefined elements. The comparator sees the array as it
// is, unchanged by the sort until it ends; writing back as Set does gives a
// comparator that made the array shorter the array back at its old length,
// and leaves elements it pushed after the sorted ones. Without a comparator,
// the elements compare by their string forms, computed once.
func (a *Array[T]) sort(cmp func(x, y T) float64, nulls bool) *Array[T] {
	n := len(a.elems)
	items := make([]T, 0, n)
	var undefs []T
	if canBeUndefined[T](nulls) {
		for _, v := range a.elems {
			if isUndefinedElem(any(v), nulls) {
				undefs = append(undefs, v)
			} else {
				items = append(items, v)
			}
		}
	} else {
		items = append(items, a.elems...)
	}
	if cmp != nil {
		timSort(items, cmp)
	} else {
		type keyed struct {
			key string
			v   T
		}
		var mask uint64
		if nulls {
			mask = 1
		}
		ks := make([]keyed, len(items))
		for i, v := range items {
			ks[i] = keyed{key: toJSString(toJS(any(v), mask, 0)), v: v}
		}
		timSort(ks, func(x, y keyed) float64 { return float64(CompareUTF16(x.key, y.key)) })
		for i, k := range ks {
			items[i] = k.v
		}
	}
	// Write back, as Set does: a comparator that made the array shorter
	// gets it back at its old length.
	for j, v := range slices.Concat(items, undefs) {
		if j < len(a.elems) {
			a.elems[j] = v
		} else {
			a.elems = append(a.elems, v)
		}
	}
	return a
}

// canBeUndefined reports whether an element of type T can be undefined:
// whether T is an Opt, a Nullish, an array or a function, unless the absent
// value of an Opt or reference is null (nulls).
func canBeUndefined[T any](nulls bool) bool {
	var zero T
	switch any(zero).(type) {
	case float64, string, bool:
		return false
	case nullishValue:
		return true
	}
	return !nulls
}

// isUndefinedElem reports whether the element v is undefined: an empty Opt,
// a nil array or function (unless they are null, nulls), or a Nullish that
// is undefined.
func isUndefinedElem(v any, nulls bool) bool {
	switch x := v.(type) {
	case UndefinedType:
		return true
	case nil:
		// A nil Go interface: undefined in a mixed union (whose null is
		// Null), or an absent behavioural interface or union value.
		return !nulls
	case optional:
		_, ok := x.get()
		return !ok && !nulls
	case nullishValue:
		_, undefined := x.boxed().(UndefinedType)
		return undefined
	case arrayLike:
		return x.isNil() && !nulls
	}
	if rv := reflect.ValueOf(v); rv.Kind() == reflect.Func {
		return rv.IsNil() && !nulls
	}
	return false
}

// joinArray converts the array a to a string as Array.prototype.join does,
// with the separator sep: the elements as String converts them, null and
// undefined as empty strings.
//
// An array can hold itself only through a tuple. JavaScript then converts
// it, met again inside itself, to the empty string.
func joinArray(a jsArray, sep string) string { return joinInside(a, sep, nil) }

// joinInside is joinArray for an array inside those of outer.
func joinInside(a jsArray, sep string, outer []arrayLike) string {
	if slices.Contains(outer, a.a) {
		return ""
	}
	outer = append(outer, a.a)
	var b strings.Builder
	for i := range a.len() {
		if i > 0 {
			b.WriteString(sep)
		}
		switch e := a.elem(i).(type) {
		case UndefinedType, NullType:
		case jsArray:
			b.WriteString(joinInside(e, ",", outer))
		default:
			b.WriteString(toJSString(e))
		}
	}
	return b.String()
}
