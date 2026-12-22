package rt

import (
	"fmt"
	"hash/fnv"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// arrayCase is a case of testdata/arrays.json.
type arrayCase struct {
	Op    string
	A     jsArg
	Args  []jsArg
	Out   jsArg
	After jsArg
}

// TestArrayTable applies the methods of testdata/arrays.json as generated
// code calls them, with the omitted arguments given as the lowering gives
// them (0 for a start, +Infinity for an end, the fromIndex of lastIndexOf and
// the deleteCount of splice, "," for the separator of join), and compares
// the result and the array afterwards with Node.js's.
func TestArrayTable(t *testing.T) {
	inf := math.Inf(1)
	for i, c := range readTable[arrayCase](t, "arrays.json") {
		a := c.A.value(t).(*Array[any])
		args := make([]any, len(c.Args))
		for j, arg := range c.Args {
			args[j] = arg.value(t)
		}
		num := func(j int, def float64) float64 {
			if j < len(args) {
				return args[j].(float64)
			}
			return def
		}
		var out any
		switch c.Op {
		case "at":
			out = a.At(num(0, 0))
		case "indexOf":
			out = ArrayIndexOf(a, args[0], num(1, 0))
		case "lastIndexOf":
			out = ArrayLastIndexOf(a, args[0], num(1, inf))
		case "includes":
			out = ArrayIncludes(a, args[0], num(1, 0))
		case "slice":
			out = a.Slice(num(0, 0), num(1, inf))
		case "fill":
			out = a.Fill(args[0], num(1, 0), num(2, inf))
		case "splice":
			out = a.Splice(num(0, 0), num(1, inf), args[min(2, len(args)):]...)
		case "join":
			sep := ","
			if len(args) > 0 {
				sep = args[0].(string)
			}
			out = a.Join(sep)
		case "sort":
			out = a.Sort()
		default:
			t.Fatalf("case %d: unknown op %q", i, c.Op)
		}
		if o, ok := out.(Opt[any]); ok {
			out = o.ValueOr(Undefined)
		}
		if got, want := format([]any{"%j", out}), format([]any{"%j", c.Out.value(t)}); !sameJS(out, c.Out.value(t)) {
			t.Errorf("case %d: %s(%s) on %s = %s, want %s", i, c.Op, describeArgs(args), describe(c.A.value(t)), got, want)
		}
		if !sameJS(a, c.After.value(t)) {
			t.Errorf("case %d: %s(%s) on %s leaves %s, want %s", i, c.Op, describeArgs(args), describe(c.A.value(t)), describe(a), describe(c.After.value(t)))
		}
	}
}

func describeArgs(args []any) string {
	var parts []string
	for _, a := range args {
		parts = append(parts, describe(a))
	}
	return strings.Join(parts, ", ")
}

// sameJS reports whether the JavaScript values a and b are the same: by
// SameValue for numbers (-0 is not 0, NaN is NaN), and element by element
// for arrays.
func sameJS(a, b any) bool {
	switch x := a.(type) {
	case float64:
		y, ok := b.(float64)
		return ok && (x == y && math.Signbit(x) == math.Signbit(y) || x != x && y != y)
	case *Array[any]:
		y, ok := b.(*Array[any])
		if !ok || len(x.elems) != len(y.elems) {
			return false
		}
		for i := range x.elems {
			if !sameJS(x.elems[i], y.elems[i]) {
				return false
			}
		}
		return true
	}
	return a == b
}

func TestToIntegerOrInfinity(t *testing.T) {
	for _, c := range []struct{ x, want float64 }{
		{0, 0}, {math.Copysign(0, -1), 0}, {2.9, 2}, {-2.9, -2}, {-0.5, 0}, {math.NaN(), 0},
		{math.Inf(1), math.Inf(1)}, {math.Inf(-1), math.Inf(-1)}, {1e300, 1e300},
	} {
		got := toIntegerOrInfinity(c.x)
		if got != c.want || got == 0 && math.Signbit(got) {
			t.Errorf("toIntegerOrInfinity(%v) = %v, want %v", c.x, got, c.want)
		}
	}
	for _, c := range []struct {
		x    float64
		n    int
		want int
	}{
		{0, 5, 0}, {3, 5, 3}, {5, 5, 5}, {6, 5, 5}, {-1, 5, 4}, {-5, 5, 0}, {-6, 5, 0}, {-0.9, 5, 0},
		{2.5, 5, 2}, {math.NaN(), 5, 0}, {math.Inf(1), 5, 5}, {math.Inf(-1), 5, 0}, {-1e300, 5, 0}, {1, 0, 0},
	} {
		if got := relativeIndex(c.x, c.n); got != c.want {
			t.Errorf("relativeIndex(%v, %d) = %d, want %d", c.x, c.n, got, c.want)
		}
	}
}

// TestIterationReadsLengthOnce checks that the methods that call back read
// the length once and skip the elements removed during the iteration.
func TestIterationReadsLengthOnce(t *testing.T) {
	// Elements pushed during forEach are not visited; popped ones are
	// skipped, and visited again if the array grows back.
	a := NewArray(1.0, 2, 3)
	var seen []float64
	a.ForEach(func(v, i float64, arr *Array[float64]) {
		seen = append(seen, v)
		arr.Push(v * 10)
	})
	if want := []float64{1, 2, 3}; !slices.Equal(seen, want) || a.Len() != 6 {
		t.Errorf("forEach with push saw %v (length %v), want %v", seen, a.Len(), want)
	}
	a = NewArray(1.0, 2, 3, 4)
	seen = nil
	a.ForEach(func(v, i float64, arr *Array[float64]) {
		seen = append(seen, v)
		if i == 0 {
			arr.Pop()
			arr.Pop()
			arr.Push(9)
		}
	})
	if want := []float64{1, 2, 9}; !slices.Equal(seen, want) {
		t.Errorf("forEach with pop saw %v, want %v", seen, want)
	}

	b := NewArray(1.0, 2, 3)
	if got := b.Filter(func(v, i float64, arr *Array[float64]) bool { arr.Pop(); return true }); !slices.Equal(got.elems, []float64{1, 2}) {
		t.Errorf("filter with pop = %v, want [1 2]", got.elems)
	}
	c := NewArray(1.0, 2, 3)
	n := 0
	if c.Every(func(v, i float64, arr *Array[float64]) bool { n++; arr.Pop(); return true }) != true || n != 2 {
		t.Errorf("every with pop called back %d times, want 2", n)
	}
	d := NewArray(1.0, 2, 3)
	if got := ArrayReduce(d, func(acc, v, i float64, arr *Array[float64]) float64 { arr.Push(100); return acc + v }, 0); got != 6 {
		t.Errorf("reduce with push = %v, want 6", got)
	}
	if got := NewArray(1.0, 2, 3).Reduce(func(acc, v, i float64, arr *Array[float64]) float64 {
		if i == 1 {
			arr.Pop()
		}
		return acc + v
	}); got != 3 {
		t.Errorf("reduce without an initial value, with pop = %v, want 3", got)
	}
	if got := NewArray(1.0, 2).Reduce(func(acc, v, i float64, arr *Array[float64]) float64 { arr.Push(9); return acc + v }); got != 3 {
		t.Errorf("reduce without an initial value, with push = %v, want 3", got)
	}
	if got := NewArray("a").Reduce(func(acc, v string, i float64, arr *Array[string]) string { return acc + v }); got != "a" {
		t.Errorf("reduce of one element = %q, want a", got)
	}
	if e, ok := thrownError(func() {
		NewArray[float64]().Reduce(func(acc, v, i float64, arr *Array[float64]) float64 { return acc + v })
	}); !ok || e.String() != "TypeError: Reduce of empty array with no initial value" {
		t.Errorf("reduce of an empty array threw %v, %v", e, ok)
	}

	// map traps where JavaScript's result would have a hole.
	msg, trapped := trapMessage(func() {
		ArrayMap(NewArray(1.0, 2, 3), func(v, i float64, arr *Array[float64]) float64 { arr.Pop(); return v })
	})
	if !trapped || !strings.Contains(msg, "map: the array got shorter") {
		t.Errorf("map with pop: trap %q, %v", msg, trapped)
	}
	// find reads every index below the first length, so a popped element
	// would be undefined: a trap.
	msg, trapped = trapMessage(func() {
		NewArray(1.0, 2, 3).Find(func(v, i float64, arr *Array[float64]) bool { arr.Pop(); return false })
	})
	if !trapped || !strings.Contains(msg, "find: the array got shorter") {
		t.Errorf("find with pop: trap %q, %v", msg, trapped)
	}
	// Elements pushed during find are not visited.
	n = 0
	if got := NewArray(1.0, 2).FindIndex(func(v, i float64, arr *Array[float64]) bool { n++; arr.Push(5); return v == 5 }); got != -1 || n != 2 {
		t.Errorf("findIndex with push = %v after %d calls, want -1 after 2", got, n)
	}
}

func TestArrayCallbacks(t *testing.T) {
	a := NewArray(3.0, 1, 4, 1, 5)
	var log []string
	a.ForEach(func(v, i float64, arr *Array[float64]) {
		if arr != a {
			t.Error("forEach passes another array")
		}
		log = append(log, NumberToString(i)+":"+NumberToString(v))
	})
	if got := strings.Join(log, " "); got != "0:3 1:1 2:4 3:1 4:5" {
		t.Errorf("forEach visits %s", got)
	}
	strs := ArrayMap(a, func(v, i float64, _ *Array[float64]) string { return NumberToString(v * i) })
	if got := strs.Join(","); got != "0,1,8,3,20" {
		t.Errorf("map = %s", got)
	}
	if got := a.Filter(func(v, _ float64, _ *Array[float64]) bool { return v > 2 }).Join(","); got != "3,4,5" {
		t.Errorf("filter = %s", got)
	}
	opts := NewArray(Some(1.0), None[float64](), Some(2.0))
	nums := ArrayFilterAs(opts, func(v Opt[float64], _ float64, _ *Array[Opt[float64]]) bool { return v.IsSome() }, Opt[float64].Value)
	if !slices.Equal(nums.elems, []float64{1, 2}) {
		t.Errorf("filter as = %v", nums.elems)
	}
	gt := func(x float64) func(float64, float64, *Array[float64]) bool {
		return func(v, _ float64, _ *Array[float64]) bool { return v > x }
	}
	if !a.Some(gt(4)) || a.Some(gt(5)) || !a.Every(gt(0)) || a.Every(gt(1)) {
		t.Error("some or every is wrong")
	}
	if NewArray[float64]().Some(gt(0)) || !NewArray[float64]().Every(gt(0)) {
		t.Error("some or every on an empty array is wrong")
	}
	if v := a.Find(gt(3)); v != Some(4.0) {
		t.Errorf("find = %v", v)
	}
	if v := a.FindLast(gt(3)); v != Some(5.0) {
		t.Errorf("findLast = %v", v)
	}
	if v := a.Find(gt(5)); v.IsSome() {
		t.Errorf("find of none = %v", v)
	}
	if a.FindIndex(gt(3)) != 2 || a.FindLastIndex(gt(3)) != 4 || a.FindIndex(gt(5)) != -1 || a.FindLastIndex(gt(5)) != -1 {
		t.Error("findIndex or findLastIndex is wrong")
	}
	var order []float64
	a.FindLastIndex(func(_, i float64, _ *Array[float64]) bool { order = append(order, i); return false })
	if !slices.Equal(order, []float64{4, 3, 2, 1, 0}) {
		t.Errorf("findLastIndex visits %v", order)
	}
	sum := ArrayReduce(a, func(acc string, v, i float64, _ *Array[float64]) string { return acc + NumberToString(v) }, ">")
	if sum != ">31415" {
		t.Errorf("reduce = %q", sum)
	}
	keep := Predicate(func(v, _ float64, _ *Array[float64]) float64 { return v - 1 }, Truthy)
	if got := a.Filter(keep).Join(","); got != "3,4,5" {
		t.Errorf("filter with a number predicate = %s", got)
	}
}

func TestArrayChanges(t *testing.T) {
	a := NewArray(1.0, 2, 3)
	if v := a.Pop(); v != Some(3.0) || a.Len() != 2 {
		t.Errorf("pop = %v, length %v", v, a.Len())
	}
	if v := a.Shift(); v != Some(1.0) || a.Len() != 1 {
		t.Errorf("shift = %v, length %v", v, a.Len())
	}
	if n := a.Unshift(7, 8); n != 3 || a.Join(",") != "7,8,2" {
		t.Errorf("unshift = %v, %s", n, a.Join(","))
	}
	if n := a.Unshift(); n != 3 {
		t.Errorf("unshift() = %v", n)
	}
	e := NewArray[string]()
	if e.Pop().IsSome() || e.Shift().IsSome() || e.Len() != 0 {
		t.Error("pop or shift of an empty array is wrong")
	}
	// shift and push keep working as a queue.
	q := NewArray[float64]()
	for i := range 100 {
		q.Push(float64(i))
		if i%3 == 0 {
			q.Shift()
		}
	}
	if q.Len() != 66 || q.At(0) != Some(34.0) || q.At(-1) != Some(99.0) {
		t.Errorf("queue: length %v, first %v, last %v", q.Len(), q.At(0), q.At(-1))
	}
	if r := a.Reverse(); r != a || a.Join(",") != "2,8,7" {
		t.Errorf("reverse gives %s", a.Join(","))
	}
	if r := a.Fill(0, 1, math.Inf(1)); r != a || a.Join(",") != "2,0,0" {
		t.Errorf("fill gives %s", a.Join(","))
	}
	c := a.Concat(NewArray(1.0), NewArray[float64](), a)
	if c == a || c.Join(",") != "2,0,0,1,2,0,0" {
		t.Errorf("concat gives %s", c.Join(","))
	}
	s := a.Slice(0, math.Inf(1))
	s.Push(5)
	if a.Len() != 3 {
		t.Error("slice shares the elements")
	}
	removed := a.Splice(1, 1, 4, 5, 6)
	if removed.Join(",") != "0" || a.Join(",") != "2,4,5,6,0" {
		t.Errorf("splice removes %s, leaves %s", removed.Join(","), a.Join(","))
	}
	removed = a.Splice(0, 0)
	if removed.Len() != 0 || removed.elems == nil {
		t.Error("splice of nothing must return an empty array")
	}
}

func TestArrayEquality(t *testing.T) {
	nan, negZero := math.NaN(), math.Copysign(0, -1)
	a := NewArray(1, nan, negZero, 2)
	if ArrayIndexOf(a, nan, 0) != -1 || ArrayLastIndexOf(a, nan, math.Inf(1)) != -1 || !ArrayIncludes(a, nan, 0) {
		t.Error("NaN: indexOf must not find it, includes must")
	}
	if ArrayIndexOf(a, 0, 0) != 2 || !ArrayIncludes(a, 0, 0) || ArrayIndexOf(a, negZero, 0) != 2 {
		t.Error("-0 must equal 0")
	}
	opts := NewArray(Some(1.0), None[float64](), Some(nan))
	if ArrayIndexOf(opts, None[float64](), 0) != 1 || !ArrayIncludes(opts, Some(nan), 0) || ArrayIndexOf(opts, Some(nan), 0) != -1 {
		t.Error("Opt elements: undefined and NaN are wrong")
	}
	inner := NewArray(1.0)
	refs := NewArray(NewArray(1.0), inner)
	if ArrayIndexOf(refs, inner, 0) != 1 || ArrayIncludes(refs, NewArray(1.0), 0) {
		t.Error("arrays must compare by identity")
	}
}

func TestSortFunc(t *testing.T) {
	type rec struct {
		k float64
		s string
	}
	// Stable, NaN results count as 0, and a descending comparator.
	recs := NewArray(rec{2, "a"}, rec{1, "b"}, rec{2, "c"}, rec{1, "d"}, rec{0, "e"})
	if r := recs.SortFunc(func(x, y rec) float64 { return x.k - y.k }); r != recs {
		t.Error("sort must return the array")
	}
	var got []string
	for _, r := range recs.elems {
		got = append(got, r.s)
	}
	if strings.Join(got, "") != "ebdac" {
		t.Errorf("stable sort gives %v", got)
	}
	nums := NewArray(3.0, 1, 2)
	nums.SortFunc(func(x, y float64) float64 { return math.NaN() })
	if nums.Join(",") != "3,1,2" {
		t.Errorf("a NaN comparator must keep the order, gives %s", nums.Join(","))
	}
	nums.SortFunc(func(x, y float64) float64 { return y - x })
	if nums.Join(",") != "3,2,1" {
		t.Errorf("descending sort gives %s", nums.Join(","))
	}
	// Undefined goes last and is not passed to the comparator; null is.
	opts := NewArray(Some(3.0), None[float64](), Some(1.0), None[float64]())
	opts.SortFunc(func(x, y Opt[float64]) float64 {
		if !x.IsSome() || !y.IsSome() {
			t.Fatal("undefined passed to the comparator")
		}
		return x.Value() - y.Value()
	})
	if opts.Join(",") != "1,3,," || opts.At(2).Value().IsSome() {
		t.Errorf("sort with undefined gives %s", opts.Join(","))
	}
	nulls := NewArray(Some(3.0), None[float64](), Some(1.0))
	calls := 0
	nulls.SortFuncNulls(func(x, y Opt[float64]) float64 {
		calls++
		return x.ValueOr(0) - y.ValueOr(0)
	})
	if calls == 0 || nulls.At(0).Value().IsSome() || nulls.Join(",") != ",1,3" {
		t.Errorf("sort with null gives %s", nulls.Join(","))
	}
	nullish := NewArray(NullishUndefined[float64](), NullishOf(2.0), NullishNull[float64](), NullishOf(1.0))
	nullish.SortFunc(func(x, y Nullish[float64]) float64 {
		if x.IsUndefined() || y.IsUndefined() {
			t.Fatal("undefined passed to the comparator")
		}
		return x.ValueOr(-1) - y.ValueOr(-1)
	})
	if !nullish.At(0).Value().IsNull() || !nullish.At(3).Value().IsUndefined() {
		t.Errorf("sort of a Nullish array gives %v", nullish.elems)
	}
	var fns *Array[func()]
	fns = NewArray[func()](nil, func() {}, nil)
	fns.SortFunc(func(x, y func()) float64 { return 0 })
	if fns.elems[0] == nil || fns.elems[1] != nil || fns.elems[2] != nil {
		t.Error("nil functions (undefined) must go last")
	}
	// Without a comparator: by string forms, undefined last, null as
	// "null" where the absent value is null.
	strs := NewArray(Some("b"), None[string](), Some("nulm"), Some("a"))
	if strs.Sort().Join(",") != "a,b,nulm," {
		t.Errorf("sort of strings with undefined gives %s", strs.Join(","))
	}
	strs = NewArray(Some("b"), None[string](), Some("nulm"), Some("a"))
	if strs.SortNulls().Join(",") != "a,b,,nulm" {
		t.Errorf("sort of strings with null gives %s", strs.Join(","))
	}
	nested := NewArray(NewArray(10.0), nil, NewArray(9.0, 1), NewArray[float64]())
	if nested.Sort().Join("|") != "|10|9,1|" || nested.elems[3] != nil {
		t.Errorf("sort of arrays gives %s", nested.Join("|"))
	}
	bools := NewArray(true, false, true)
	if bools.Sort().Join(",") != "false,true,true" {
		t.Error("sort of booleans")
	}
}

// TestSortInconsistent checks that comparators that are not a consistent
// order neither crash nor lose elements.
func TestSortInconsistent(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for n := range 200 {
		a := NewArray[float64]()
		for i := range n {
			a.Push(float64(i))
		}
		a.SortFunc(func(x, y float64) float64 { return r.Float64() - 0.5 })
		got := slices.Clone(a.elems)
		slices.Sort(got)
		for i, v := range got {
			if v != float64(i) {
				t.Fatalf("n=%d: the sort lost or duplicated elements: %v", n, a.elems)
			}
		}
	}
	// A comparator that changes the array: the sorted elements are
	// written back at the old length.
	a := NewArray(3.0, 2, 1)
	a.SortFunc(func(x, y float64) float64 {
		if a.Len() > 1 {
			a.Pop()
		}
		return x - y
	})
	if a.Len() != 3 || a.Join(",") != "1,2,3" {
		t.Errorf("a comparator that pops leaves %s", a.Join(","))
	}
}

func TestCompareUTF16(t *testing.T) {
	ordered := []string{"", "A", "B", "a", "a ", "aa", "b", "é", "ö", "\u0301", "Ω", "\uD7FF",
		"😀", "\U0001F600a", "\U0001F601", "\U0010FFFF", "\uE000", "\uFF61", "\uFFFF"}
	for i, a := range ordered {
		for j, b := range ordered {
			want := 0
			switch {
			case i < j:
				want = -1
			case i > j:
				want = 1
			}
			if got := CompareUTF16(a, b); got != want {
				t.Errorf("CompareUTF16(%q, %q) = %d, want %d", a, b, got, want)
			}
		}
	}
	if CompareUTF16("a\xff", "a\xfe") != 1 || CompareUTF16("a\xff", "a\xff") != 0 || CompareUTF16("\xff", "\uFFFD") == 0 {
		t.Error("bytes that are not valid UTF-8 are not ordered")
	}
}

// sortCase is a case of testdata/sort.json.
type sortCase struct {
	Cmp   string
	A     string
	Calls int
	Hash  string
	Out   string
}

// sortComparators are the comparators of testdata/gen.mjs, by name.
var sortComparators = map[string]func(a, b float64) float64{
	"asc":  func(a, b float64) float64 { return a - b },
	"desc": func(a, b float64) float64 { return b - a },
	"mod7": func(a, b float64) float64 { return math.Mod(a, 7) - math.Mod(b, 7) },
	"tens": func(a, b float64) float64 { return math.Trunc(a/10) - math.Trunc(b/10) },
	"neg1": func(a, b float64) float64 { return -1 },
	"pos1": func(a, b float64) float64 { return 1 },
	"gt": func(a, b float64) float64 {
		if a > b {
			return 1
		}
		return -1
	},
	"nan": func(a, b float64) float64 {
		if math.Mod(a, 3) == 0 {
			return math.NaN()
		}
		return a - b
	},
	"mix": func(a, b float64) float64 { return math.Mod(a*31+b*17, 5) - 2 },
}

// fnv1a returns the hex FNV-1a hash (32 bits) of s, as gen.mjs computes it.
func fnv1a(s string) string {
	h := fnv.New32a()
	h.Write([]byte(s))
	return fmt.Sprintf("%08x", h.Sum32())
}

// TestSortTable sorts the arrays of testdata/sort.json with SortFunc and
// checks that it calls the comparator exactly as V8 does, in the same
// order, and gives V8's result, also for inconsistent comparators.
func TestSortTable(t *testing.T) {
	for i, c := range readTable[sortCase](t, "sort.json") {
		a := NewArray[float64]()
		if c.A != "" {
			for _, f := range strings.Split(c.A, ",") {
				v, err := strconv.ParseFloat(f, 64)
				if err != nil {
					t.Fatal(err)
				}
				a.Push(v)
			}
		}
		f := sortComparators[c.Cmp]
		var calls strings.Builder
		n := 0
		a.SortFunc(func(x, y float64) float64 {
			calls.WriteString(NumberToString(x) + "," + NumberToString(y) + ";")
			n++
			return f(x, y)
		})
		if n != c.Calls || fnv1a(calls.String()) != c.Hash || fnv1a(a.Join(",")) != c.Out {
			t.Errorf("case %d: %s on %d elements: %d calls (hash %s), result hash %s; want %d calls (hash %s), result hash %s",
				i, c.Cmp, len(strings.Split(c.A, ",")), n, fnv1a(calls.String()), fnv1a(a.Join(",")), c.Calls, c.Hash, c.Out)
		}
	}
}

// TestJoinTuples checks that join converts a tuple as the array it is in
// JavaScript, and an array met again inside itself, which only a tuple can
// hold, to the empty string.
func TestJoinTuples(t *testing.T) {
	tuple := func(vals ...any) *testObject {
		return &testObject{t: &ObjectType{Tuple: true, Props: make([]Prop, len(vals))}, vals: vals}
	}
	a := NewArray(tuple("a", 1.0, Undefined), tuple(tuple(true), Null, NewArray(2.0, 3.0)))
	if got, want := a.Join("; "), "a,1,; true,,2,3"; got != want {
		t.Errorf("join = %q, want %q", got, want)
	}
	c := tuple(1.0, nil, 2.0)
	c.vals[1] = c
	if got, want := NewArray(c, c).Join("|"), "1,,2|1,,2"; got != want {
		t.Errorf("join of a circular tuple = %q, want %q", got, want)
	}
}
