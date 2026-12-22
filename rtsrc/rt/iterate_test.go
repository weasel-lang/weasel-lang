package rt

import (
	"fmt"
	"math"
	"slices"
	"testing"
)

func TestArrayIteratorsAreLive(t *testing.T) {
	xs := NewArray[float64](1, 2, 3)
	var got []string
	for i, x := range xs.Entries() {
		if i == 0 {
			xs.Push(4)
			xs.Set(1, 20)
		}
		got = append(got, fmt.Sprint(i, x))
	}
	if want := []string{"0 1", "1 20", "2 3", "3 4"}; !slices.Equal(got, want) {
		t.Errorf("Entries: got %v, want %v", got, want)
	}
	var keys []float64
	for i := range xs.Keys() {
		xs.Pop()
		keys = append(keys, i)
	}
	if want := []float64{0, 1}; !slices.Equal(keys, want) {
		t.Errorf("Keys: got %v, want %v", keys, want)
	}
}

func TestArrayFromInterleaves(t *testing.T) {
	m := MapOf(Entry[float64, string]{1, "a"}, Entry[float64, string]{2, "b"})
	got := ArrayFromPairs(m.Entries(), func(k float64, v string, i float64) string {
		m.Delete(2)
		if k < 5 {
			m.Set(k+4, v+"+")
		}
		return fmt.Sprint(k, v, i)
	})
	if want := []string{"1a0", "5a+1"}; !slices.Equal(got.elems, want) {
		t.Errorf("got %v, want %v", got.elems, want)
	}
}

func TestArrayFromLength(t *testing.T) {
	for _, c := range []struct {
		length float64
		want   int
	}{{3, 3}, {2.9, 2}, {0.5, 0}, {-3, 0}, {math.NaN(), 0}, {math.Copysign(0, -1), 0}, {math.Inf(-1), 0}} {
		if got := ArrayFromLength(c.length, func(i float64) float64 { return i }); len(got.elems) != c.want {
			t.Errorf("length %v: got %d elements, want %d", c.length, len(got.elems), c.want)
		}
	}
}

func TestSetCopyCapacity(t *testing.T) {
	// The capacities V8 gives new Set(set), measured on Node.js by the size
	// at which the copy throws: the next power of two from n + n/2.
	for _, c := range []struct{ n, want int }{{0, 4}, {2, 4}, {3, 4}, {4, 8}, {11, 16}, {12, 32}, {1 << 24, 1 << 25}} {
		var v v8Table
		v.reserve(c.n + c.n/2)
		if int(v.capacity) != c.want {
			t.Errorf("a copy of %d values has capacity %d, want %d", c.n, v.capacity, c.want)
		}
	}
	s := NewSet[float64](1, 2, 3)
	copied := SetCopyFunc(s, func(v float64) string { return fmt.Sprint(v) })
	s.Add(4)
	if got := Collect(copied.Values()); !slices.Equal(got, []string{"1", "2", "3"}) {
		t.Errorf("SetCopyFunc: got %v", got)
	}
}
