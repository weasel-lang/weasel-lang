package rt

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// modelMap is a simple model of a JavaScript Map, as the specification
// describes it: a list that only grows, in which deleting marks an entry.
type modelMap struct {
	keys []any // nil: deleted
	vals []int
}

func (m *modelMap) find(k any) int {
	for i, x := range m.keys {
		if x == nil {
			continue
		}
		if f, ok := x.(float64); ok && f != f {
			if g, ok := k.(float64); ok && g != g {
				return i
			}
		}
		if x == k {
			return i
		}
	}
	return -1
}

func (m *modelMap) set(k any, v int) {
	if i := m.find(k); i >= 0 {
		m.vals[i] = v
		return
	}
	m.keys, m.vals = append(m.keys, k), append(m.vals, v)
}

func (m *modelMap) remove(k any) bool {
	i := m.find(k)
	if i >= 0 {
		m.keys[i] = nil
	}
	return i >= 0
}

func (m *modelMap) clear() {
	for i := range m.keys {
		m.keys[i] = nil
	}
}

func (m *modelMap) String() string {
	var b strings.Builder
	for i, k := range m.keys {
		if k != nil {
			fmt.Fprintf(&b, "%v=%d ", k, m.vals[i])
		}
	}
	return b.String()
}

// modelCursor is an iterator of a modelMap.
type modelCursor struct {
	pos  int
	done bool
}

func (c *modelCursor) next(m *modelMap) (any, int, bool) {
	for !c.done && c.pos < len(m.keys) {
		i := c.pos
		c.pos++
		if m.keys[i] != nil {
			return m.keys[i], m.vals[i], true
		}
	}
	c.done = true
	return nil, 0, false
}

func mapString[K comparable](m *Map[K, int]) string {
	var b strings.Builder
	for k, v := range m.Entries() {
		fmt.Fprintf(&b, "%v=%d ", k, v)
	}
	return b.String()
}

// TestMapModel runs random operations on a map and its model, with several
// iterators live at different positions, which must see the same entries.
func TestMapModel(t *testing.T) {
	compactions := 0
	for seed := range uint64(400) {
		r := rand.New(rand.NewPCG(seed, 46))
		m, model := NewMap[any, int](), &modelMap{}
		type pair struct {
			c cursor[any, int]
			m modelCursor
		}
		var its []*pair
		nkeys := 4 + r.IntN(120)
		// Phases that mostly add, then mostly delete, make compactions.
		for op := range 1500 {
			adding := op/200%2 == 0
			var k any = float64(r.IntN(nkeys))
			switch r.IntN(12) {
			case 0:
				k = math.NaN()
			case 1:
				k = "s" + fmt.Sprint(r.IntN(5))
			case 2:
				k = r.IntN(2) == 0
			}
			gen := m.t.gen
			switch x := r.IntN(100); {
			case x < 45 && adding, x < 10:
				m.Set(k, op)
				model.set(k, op)
			case x < 55:
				if got, want := m.Delete(k), model.remove(k); got != want {
					t.Fatalf("seed %d op %d: Delete(%v) = %v, want %v", seed, op, k, got, want)
				}
			case x == 55 && r.IntN(4) == 0:
				m.Clear()
				model.clear()
			case x < 62:
				its = append(its, &pair{c: m.t.cursor()})
			case x < 64 && len(its) > 0:
				its = slices.Delete(its, 0, 1)
			case x < 90 && len(its) > 0:
				it := its[r.IntN(len(its))]
				wk, wv, ok := it.m.next(model)
				e := it.c.next()
				if ok != (e != nil) || ok && (e.val != wv || fmt.Sprint(e.key) != fmt.Sprint(wk)) {
					t.Fatalf("seed %d op %d: iterator gives %v, want %v %v %v", seed, op, e, wk, wv, ok)
				}
			default:
				i := model.find(k)
				v, ok := m.Get(k).Get()
				if ok != (i >= 0) || ok != m.Has(k) || ok && v != model.vals[i] {
					t.Fatalf("seed %d op %d: Get(%v) = %v %v", seed, op, k, v, ok)
				}
			}
			if gen.next != nil && !gen.cleared {
				compactions++
			}
		}
		if got, want := mapString(m), model.String(); got != want {
			t.Fatalf("seed %d:\n got %s\nwant %s", seed, got, want)
		}
	}
	if compactions < 400 {
		t.Errorf("only %d compactions", compactions)
	}
}

func setString[T comparable](s *Set[T]) string {
	var parts []string
	for v := range s.Values() {
		parts = append(parts, fmt.Sprint(v))
	}
	return strings.Join(parts, " ")
}

func TestMapKeys(t *testing.T) {
	negZero := math.Copysign(0, -1)
	nan2 := math.Float64frombits(math.Float64bits(math.NaN()) ^ 1)
	floats := NewSet(negZero, 0, math.NaN(), nan2, 1)
	if got := setString(floats); got != "0 NaN 1" {
		t.Errorf("floats: %s", got)
	}
	for v := range floats.Values() {
		if v == 0 && math.Signbit(v) {
			t.Error("-0 is stored as -0")
		}
	}
	if !floats.Has(negZero) || !floats.Has(nan2) || !floats.Delete(nan2) || floats.Has(math.NaN()) {
		t.Error("floats: lookup of -0 or NaN")
	}
	mixed := NewSet[any](negZero, 0.0, math.NaN(), nan2, "0", false, "NaN")
	if got := setString(mixed); got != "0 NaN 0 false NaN" {
		t.Errorf("mixed: %s", got)
	}
	for v := range mixed.Values() {
		if f, ok := v.(float64); ok && math.Signbit(f) && f == 0 {
			t.Error("-0 is stored as -0 in any")
		}
	}
	a, b := NewArray(1.0), NewArray(1.0)
	refs := NewSet(a, b, a)
	if refs.Size() != 2 || !refs.Has(b) || refs.Has(NewArray(1.0)) {
		t.Error("references are not compared by identity")
	}
}

// TestMapCompaction compacts under iterators at every position, and nested.
func TestMapCompaction(t *testing.T) {
	const n = 200
	for from := range n {
		s := NewSet[int]()
		for i := range n {
			s.Add(i)
		}
		c := s.t.cursor()
		for range from {
			c.next()
		}
		// Leave the multiples of 5: several compactions.
		for i := range n {
			if i%5 != 0 {
				s.Delete(i)
			}
		}
		s.Add(1000)
		s.Delete(from - from%5)
		s.Add(from - from%5) // moves to the end
		var got, want []int
		for e := c.next(); e != nil; e = c.next() {
			got = append(got, e.key)
		}
		for i := from; i < n; i++ {
			if i%5 == 0 && i != from-from%5 {
				want = append(want, i)
			}
		}
		want = append(want, 1000, from-from%5)
		if !slices.Equal(got, want) {
			t.Fatalf("from %d: got %v, want %v", from, got, want)
		}
		s.Add(2000)
		if c.next() != nil {
			t.Fatal("a finished iterator went on")
		}
	}
}

func TestMapClearDuringIteration(t *testing.T) {
	m := NewMap[string, int]()
	m.Set("a", 1).Set("b", 2).Set("c", 3)
	var got []string
	for k, v := range m.Entries() {
		got = append(got, fmt.Sprint(k, v))
		if k == "b" {
			m.Clear()
			m.Clear()
			m.Set("c", 4).Set("a", 5)
		}
	}
	if s := strings.Join(got, " "); s != "a1 b2 c4 a5" {
		t.Errorf("got %s", s)
	}
}

func TestSetMethods(t *testing.T) {
	a, b := NewSet(1, 2, 3, 4), NewSet(5, 4, 2)
	for _, c := range []struct {
		name string
		got  *Set[int]
		want string
	}{
		{"union", a.Union(b), "1 2 3 4 5"},
		{"intersection", a.Intersection(b), "4 2"},
		{"intersection the other way", b.Intersection(a), "4 2"},
		{"intersection of one size", NewSet(1, 2).Intersection(NewSet(2, 1)), "1 2"},
		{"difference", a.Difference(b), "1 3"},
		{"symmetricDifference", a.SymmetricDifference(b), "1 3 5"},
		{"union with itself", a.Union(a), "1 2 3 4"},
		{"symmetricDifference with itself", a.SymmetricDifference(a), ""},
	} {
		if s := setString(c.got); s != c.want {
			t.Errorf("%s: got %s, want %s", c.name, s, c.want)
		}
	}
	if a.IsSubsetOf(b) || !NewSet(2, 4).IsSubsetOf(a) || !a.IsSupersetOf(NewSet(1)) || a.IsDisjointFrom(b) || !a.IsDisjointFrom(NewSet(9)) {
		t.Error("isSubsetOf, isSupersetOf or isDisjointFrom")
	}
}

// TestV8Table checks when V8 throws "maximum size exceeded", as observed on
// Node.js 26 at the limit of 2^24, on the accounting alone.
func TestV8Table(t *testing.T) {
	var v v8Table
	live := 0
	add := func() bool {
		if !v.add(live) {
			return false
		}
		live++
		return true
	}
	remove := func(n int) {
		for range n {
			live--
			v.remove(live)
		}
	}
	for add() {
	}
	if live != 1<<24 {
		t.Fatalf("full at %d", live)
	}
	remove(1<<23 - 1)
	if add() {
		t.Error("added with less than half of the full table deleted")
	}
	remove(1)
	n := 0
	for add() {
		n++
	}
	if live != 1<<24 || n != 1<<23 {
		t.Errorf("full again at %d, after %d", live, n)
	}
}
