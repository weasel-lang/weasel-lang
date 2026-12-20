// Copyright (c) 2001, 2002, 2003, 2004, 2005, 2006, 2007, 2008, 2009, 2010,
// 2011, 2012, 2013, 2014, 2015, 2016, 2017, 2018 Python Software Foundation;
// All Rights Reserved
//
// This file is a Go port of V8's Array.prototype.sort, the file
// third_party/v8/builtins/array-sort.tq of V8 14.6 (the V8 of Node.js 26),
// which implements TimSort after CPython's Objects/listobject.c and is
// licensed under the PSF License Agreement below. Summary of the changes
// made in the port: translated from Torque to Go, generic over the element
// type; the elements are always sorted in a work array of their own (V8's
// pre-processing, which removes undefined, and its write-back are in
// Array.sort, arraymethods.go); the comparison is a Go function; the
// pending-runs stack is a slice; the temporary array is sized as needed.
// The algorithm, and with it the order of the comparisons, is unchanged.
//
// PYTHON SOFTWARE FOUNDATION LICENSE VERSION 2
// --------------------------------------------
//
// 1. This LICENSE AGREEMENT is between the Python Software Foundation
// ("PSF"), and the Individual or Organization ("Licensee") accessing and
// otherwise using this software ("Python") in source or binary form and
// its associated documentation.
//
// 2. Subject to the terms and conditions of this License Agreement, PSF hereby
// grants Licensee a nonexclusive, royalty-free, world-wide license to reproduce,
// analyze, test, perform and/or display publicly, prepare derivative works,
// distribute, and otherwise use Python alone or in any derivative version,
// provided, however, that PSF's License Agreement and PSF's notice of copyright,
// i.e., "Copyright (c) 2001, 2002, 2003, 2004, 2005, 2006, 2007, 2008, 2009, 2010,
// 2011, 2012, 2013, 2014, 2015, 2016, 2017, 2018 Python Software Foundation; All
// Rights Reserved" are retained in Python alone or in any derivative version
// prepared by Licensee.
//
// 3. In the event Licensee prepares a derivative work that is based on
// or incorporates Python or any part thereof, and wants to make
// the derivative work available to others as provided herein, then
// Licensee hereby agrees to include in any such work a brief summary of
// the changes made to Python.
//
// 4. PSF is making Python available to Licensee on an "AS IS"
// basis.  PSF MAKES NO REPRESENTATIONS OR WARRANTIES, EXPRESS OR
// IMPLIED.  BY WAY OF EXAMPLE, BUT NOT LIMITATION, PSF MAKES NO AND
// DISCLAIMS ANY REPRESENTATION OR WARRANTY OF MERCHANTABILITY OR FITNESS
// FOR ANY PARTICULAR PURPOSE OR THAT THE USE OF PYTHON WILL NOT
// INFRINGE ANY THIRD PARTY RIGHTS.
//
// 5. PSF SHALL NOT BE LIABLE TO LICENSEE OR ANY OTHER USERS OF PYTHON
// FOR ANY INCIDENTAL, SPECIAL, OR CONSEQUENTIAL DAMAGES OR LOSS AS
// A RESULT OF MODIFYING, DISTRIBUTING, OR OTHERWISE USING PYTHON,
// OR ANY DERIVATIVE THEREOF, EVEN IF ADVISED OF THE POSSIBILITY THEREOF.
//
// 6. This License Agreement will automatically terminate upon a material
// breach of its terms and conditions.
//
// 7. Nothing in this License Agreement shall be deemed to create any
// relationship of agency, partnership, or joint venture between PSF and
// Licensee.  This License Agreement does not grant permission to use PSF
// trademarks or trade name in a trademark sense to endorse or promote
// products or services of Licensee, or any third party.
//
// 8. By copying, installing or otherwise using Python, Licensee
// agrees to be bound by the terms and conditions of this License
// Agreement.

package rt

// timSort sorts work in place with V8's TimSort, comparing elements with
// cmp: x goes before y if cmp(x, y) is negative; a result of NaN counts as
// 0. It makes exactly the comparisons V8 makes, in the same order, so a
// comparator with side effects, or one that is not a consistent order,
// behaves as on Node.js.
func timSort[T any](work []T, cmp func(x, y T) float64) {
	s := &sortState[T]{work: work, cmp: cmp, minGallop: minGallopWins}
	n := len(work)
	if n < 8 {
		// Faster for small arrays (ArrayTimSort).
		s.binaryInsertionSort(0, 0, n)
		return
	}
	s.timSortImpl(n)
}

// minGallopWins is kMinGallopWins: galloping starts after a run wins this
// many times in a row.
const minGallopWins = 7

// sortRun is a pending run: work[base : base+length].
type sortRun struct{ base, length int }

// sortState is V8's SortState.
type sortState[T any] struct {
	work      []T
	tmp       []T
	cmp       func(x, y T) float64
	minGallop int
	runs      []sortRun
}

// compare is SortState.Compare: the comparator's result, NaN as 0.
func (s *sortState[T]) compare(x, y T) float64 {
	if v := s.cmp(x, y); v == v {
		return v
	}
	return 0
}

// tempArray returns a temporary array of at least size elements.
func (s *sortState[T]) tempArray(size int) []T {
	if len(s.tmp) < size {
		s.tmp = make([]T, max(size, 32))
	}
	return s.tmp
}

// binaryInsertionSort sorts work[low:high], of which work[low:start] is
// sorted, by binary insertion.
func (s *sortState[T]) binaryInsertionSort(low, startArg, high int) {
	w := s.work
	start := startArg
	if low == startArg {
		start++
	}
	for ; start < high; start++ {
		left, right := low, start
		pivot := w[right]
		// pivot >= all in [low, left), pivot < all in [right, start).
		for left < right {
			mid := left + (right-left)>>1
			if s.compare(pivot, w[mid]) < 0 {
				right = mid
			} else {
				left = mid + 1
			}
		}
		copy(w[left+1:start+1], w[left:start])
		w[left] = pivot
	}
}

// countAndMakeRun returns the length of the run that starts at low, in
// work[low:high]: the longest ascending sequence (a[low] <= a[low+1] <= …) or
// strictly descending one (a[low] > a[low+1] > …), which it reverses.
func (s *sortState[T]) countAndMakeRun(lowArg, high int) int {
	w := s.work
	low := lowArg + 1
	if low == high {
		return 1
	}
	runLength := 2
	elementLow := w[low]
	order := s.compare(elementLow, w[low-1])
	descending := order < 0
	previous := elementLow
	for idx := low + 1; idx < high; idx++ {
		current := w[idx]
		order = s.compare(current, previous)
		if descending {
			if order >= 0 {
				break
			}
		} else if order < 0 {
			break
		}
		previous = current
		runLength++
	}
	if descending {
		reverseRange(w, lowArg, lowArg+runLength)
	}
	return runLength
}

func reverseRange[T any](w []T, from, to int) {
	for low, high := from, to-1; low < high; low, high = low+1, high-1 {
		w[low], w[high] = w[high], w[low]
	}
}

// mergeAt merges the runs at stack indices i and i+1.
func (s *sortState[T]) mergeAt(i int) {
	stackSize := len(s.runs)
	w := s.work
	baseA, lengthA := s.runs[i].base, s.runs[i].length
	baseB, lengthB := s.runs[i+1].base, s.runs[i+1].length

	s.runs[i].length = lengthA + lengthB
	if i == stackSize-3 {
		s.runs[i+1] = s.runs[i+2]
	}
	s.runs = s.runs[:stackSize-1]

	// Where does b start in a? Elements in a before that are in place.
	k := s.gallopRight(w, w[baseB], baseA, lengthA, 0)
	baseA += k
	lengthA -= k
	if lengthA == 0 {
		return
	}
	// Where does a end in b? Elements in b after that are in place.
	lengthB = s.gallopLeft(w, w[baseA+lengthA-1], baseB, lengthB, lengthB-1)
	if lengthB == 0 {
		return
	}
	if lengthA <= lengthB {
		s.mergeLow(baseA, lengthA, baseB, lengthB)
	} else {
		s.mergeHigh(baseA, lengthA, baseB, lengthB)
	}
}

// gallopLeft returns the offset in 0..length at which key belongs in the
// sorted array[base:base+length], to the left of any equal elements,
// starting the search at hint.
func (s *sortState[T]) gallopLeft(array []T, key T, base, length, hint int) int {
	lastOfs, offset := 0, 1
	if s.compare(array[base+hint], key) < 0 {
		// a[base+hint] < key: gallop right.
		maxOfs := length - hint
		for offset < maxOfs {
			if s.compare(array[base+hint+offset], key) >= 0 {
				break
			}
			lastOfs = offset
			offset = offset<<1 + 1
			if offset <= 0 {
				offset = maxOfs
			}
		}
		if offset > maxOfs {
			offset = maxOfs
		}
		lastOfs += hint
		offset += hint
	} else {
		// key <= a[base+hint]: gallop left.
		maxOfs := hint + 1
		for offset < maxOfs {
			if s.compare(array[base+hint-offset], key) < 0 {
				break
			}
			lastOfs = offset
			offset = offset<<1 + 1
			if offset <= 0 {
				offset = maxOfs
			}
		}
		if offset > maxOfs {
			offset = maxOfs
		}
		lastOfs, offset = hint-offset, hint-lastOfs
	}
	// a[base+lastOfs] < key <= a[base+offset]: binary search.
	lastOfs++
	for lastOfs < offset {
		m := lastOfs + (offset-lastOfs)>>1
		if s.compare(array[base+m], key) < 0 {
			lastOfs = m + 1
		} else {
			offset = m
		}
	}
	return offset
}

// gallopRight is gallopLeft, except that key goes to the right of any equal
// elements.
func (s *sortState[T]) gallopRight(array []T, key T, base, length, hint int) int {
	lastOfs, offset := 0, 1
	if s.compare(key, array[base+hint]) < 0 {
		// key < a[base+hint]: gallop left.
		maxOfs := hint + 1
		for offset < maxOfs {
			if s.compare(key, array[base+hint-offset]) >= 0 {
				break
			}
			lastOfs = offset
			offset = offset<<1 + 1
			if offset <= 0 {
				offset = maxOfs
			}
		}
		if offset > maxOfs {
			offset = maxOfs
		}
		lastOfs, offset = hint-offset, hint-lastOfs
	} else {
		// a[base+hint] <= key: gallop right.
		maxOfs := length - hint
		for offset < maxOfs {
			if s.compare(key, array[base+hint+offset]) < 0 {
				break
			}
			lastOfs = offset
			offset = offset<<1 + 1
			if offset <= 0 {
				offset = maxOfs
			}
		}
		if offset > maxOfs {
			offset = maxOfs
		}
		lastOfs += hint
		offset += hint
	}
	// a[base+lastOfs] <= key < a[base+offset]: binary search.
	lastOfs++
	for lastOfs < offset {
		m := lastOfs + (offset-lastOfs)>>1
		if s.compare(key, array[base+m]) < 0 {
			offset = m
		} else {
			lastOfs = m + 1
		}
	}
	return offset
}

// mergeLow merges the runs work[baseA:baseA+lengthA] and
// work[baseB:baseB+lengthB] (lengthA <= lengthB) from the left, with run A
// in the temporary array.
func (s *sortState[T]) mergeLow(baseA, lengthA, baseB, lengthB int) {
	w := s.work
	tmp := s.tempArray(lengthA)
	copy(tmp[:lengthA], w[baseA:baseA+lengthA])

	dest, cursorTemp, cursorB := baseA, 0, baseB
	w[dest] = w[cursorB]
	dest++
	cursorB++

	// merge returns true to finish with CopyB, false with Succeed.
	merge := func() bool {
		lengthB--
		if lengthB == 0 {
			return false
		}
		if lengthA == 1 {
			return true
		}
		minGallop := s.minGallop
		for {
			winsA, winsB := 0, 0
			// The straightforward merge, until one run wins consistently.
			for {
				if s.compare(w[cursorB], tmp[cursorTemp]) < 0 {
					w[dest] = w[cursorB]
					dest++
					cursorB++
					winsB++
					lengthB--
					winsA = 0
					if lengthB == 0 {
						return false
					}
					if winsB >= minGallop {
						break
					}
				} else {
					w[dest] = tmp[cursorTemp]
					dest++
					cursorTemp++
					winsA++
					lengthA--
					winsB = 0
					if lengthA == 1 {
						return true
					}
					if winsA >= minGallop {
						break
					}
				}
			}
			// Gallop while one run keeps winning.
			minGallop++
			for first := true; winsA >= minGallopWins || winsB >= minGallopWins || first; first = false {
				minGallop = max(1, minGallop-1)
				s.minGallop = minGallop

				winsA = s.gallopRight(tmp, w[cursorB], cursorTemp, lengthA, 0)
				if winsA > 0 {
					copy(w[dest:dest+winsA], tmp[cursorTemp:cursorTemp+winsA])
					dest += winsA
					cursorTemp += winsA
					lengthA -= winsA
					if lengthA == 1 {
						return true
					}
					// Impossible for a consistent comparator, but possible.
					if lengthA == 0 {
						return false
					}
				}
				w[dest] = w[cursorB]
				dest++
				cursorB++
				lengthB--
				if lengthB == 0 {
					return false
				}

				winsB = s.gallopLeft(w, tmp[cursorTemp], cursorB, lengthB, 0)
				if winsB > 0 {
					copy(w[dest:dest+winsB], w[cursorB:cursorB+winsB])
					dest += winsB
					cursorB += winsB
					lengthB -= winsB
					if lengthB == 0 {
						return false
					}
				}
				w[dest] = tmp[cursorTemp]
				dest++
				cursorTemp++
				lengthA--
				if lengthA == 1 {
					return true
				}
			}
			minGallop++ // penalize leaving galloping mode
			s.minGallop = minGallop
		}
	}
	if merge() {
		// CopyB: the last element of run A belongs at the end.
		copy(w[dest:dest+lengthB], w[cursorB:cursorB+lengthB])
		w[dest+lengthB] = tmp[cursorTemp]
	} else if lengthA > 0 {
		// Succeed.
		copy(w[dest:dest+lengthA], tmp[cursorTemp:cursorTemp+lengthA])
	}
}

// mergeHigh merges the runs work[baseA:baseA+lengthA] and
// work[baseB:baseB+lengthB] (lengthA >= lengthB) from the right, with run B
// in the temporary array.
func (s *sortState[T]) mergeHigh(baseA, lengthA, baseB, lengthB int) {
	w := s.work
	tmp := s.tempArray(lengthB)
	copy(tmp[:lengthB], w[baseB:baseB+lengthB])

	dest, cursorTemp, cursorA := baseB+lengthB-1, lengthB-1, baseA+lengthA-1
	w[dest] = w[cursorA]
	dest--
	cursorA--

	// merge returns true to finish with CopyA, false with Succeed.
	merge := func() bool {
		lengthA--
		if lengthA == 0 {
			return false
		}
		if lengthB == 1 {
			return true
		}
		minGallop := s.minGallop
		for {
			winsA, winsB := 0, 0
			for {
				if s.compare(tmp[cursorTemp], w[cursorA]) < 0 {
					w[dest] = w[cursorA]
					dest--
					cursorA--
					winsA++
					lengthA--
					winsB = 0
					if lengthA == 0 {
						return false
					}
					if winsA >= minGallop {
						break
					}
				} else {
					w[dest] = tmp[cursorTemp]
					dest--
					cursorTemp--
					winsB++
					lengthB--
					winsA = 0
					if lengthB == 1 {
						return true
					}
					if winsB >= minGallop {
						break
					}
				}
			}
			minGallop++
			for first := true; winsA >= minGallopWins || winsB >= minGallopWins || first; first = false {
				minGallop = max(1, minGallop-1)
				s.minGallop = minGallop

				k := s.gallopRight(w, tmp[cursorTemp], baseA, lengthA, lengthA-1)
				winsA = lengthA - k
				if winsA > 0 {
					dest -= winsA
					cursorA -= winsA
					copy(w[dest+1:dest+1+winsA], w[cursorA+1:cursorA+1+winsA])
					lengthA -= winsA
					if lengthA == 0 {
						return false
					}
				}
				w[dest] = tmp[cursorTemp]
				dest--
				cursorTemp--
				lengthB--
				if lengthB == 1 {
					return true
				}

				k = s.gallopLeft(tmp, w[cursorA], 0, lengthB, lengthB-1)
				winsB = lengthB - k
				if winsB > 0 {
					dest -= winsB
					cursorTemp -= winsB
					copy(w[dest+1:dest+1+winsB], tmp[cursorTemp+1:cursorTemp+1+winsB])
					lengthB -= winsB
					if lengthB == 1 {
						return true
					}
					// Impossible for a consistent comparator, but possible.
					if lengthB == 0 {
						return false
					}
				}
				w[dest] = w[cursorA]
				dest--
				cursorA--
				lengthA--
				if lengthA == 0 {
					return false
				}
			}
			minGallop++
			s.minGallop = minGallop
		}
	}
	if merge() {
		// CopyA: the first element of run B belongs at the front.
		dest -= lengthA
		cursorA -= lengthA
		copy(w[dest+1:dest+1+lengthA], w[cursorA+1:cursorA+1+lengthA])
		w[dest] = tmp[cursorTemp]
	} else if lengthB > 0 {
		// Succeed.
		copy(w[dest-(lengthB-1):dest+1], tmp[:lengthB])
	}
}

// minRunLength is ComputeMinRunLength: n if n < 64, else a k from 32 to 64
// such that n/k is close to, but strictly less than, a power of 2.
func minRunLength(n int) int {
	r := 0
	for n >= 64 {
		r |= n & 1
		n >>= 1
	}
	return n + r
}

// runInvariantEstablished reports whether the run lengths at n-2, n-1 and n
// satisfy run(n-2) > run(n-1) + run(n).
func (s *sortState[T]) runInvariantEstablished(n int) bool {
	if n < 2 {
		return true
	}
	return s.runs[n-2].length > s.runs[n-1].length+s.runs[n].length
}

// mergeCollapse merges adjacent runs until the stack invariants hold.
func (s *sortState[T]) mergeCollapse() {
	for len(s.runs) > 1 {
		n := len(s.runs) - 2
		if !s.runInvariantEstablished(n+1) || !s.runInvariantEstablished(n) {
			if s.runs[n-1].length < s.runs[n+1].length {
				n--
			}
			s.mergeAt(n)
		} else if s.runs[n].length <= s.runs[n+1].length {
			s.mergeAt(n)
		} else {
			break
		}
	}
}

// mergeForceCollapse merges all runs into one.
func (s *sortState[T]) mergeForceCollapse() {
	for len(s.runs) > 1 {
		n := len(s.runs) - 2
		if n > 0 && s.runs[n-1].length < s.runs[n+1].length {
			n--
		}
		s.mergeAt(n)
	}
}

// timSortImpl is ArrayTimSortImpl, for length >= 8.
func (s *sortState[T]) timSortImpl(length int) {
	remaining := length
	low := 0
	minRun := minRunLength(remaining)
	for remaining != 0 {
		run := s.countAndMakeRun(low, low+remaining)
		// Extend a short run to min(minRun, remaining).
		if run < minRun {
			forced := min(minRun, remaining)
			s.binaryInsertionSort(low, low+run, low+forced)
			run = forced
		}
		s.runs = append(s.runs, sortRun{base: low, length: run})
		s.mergeCollapse()
		low += run
		remaining -= run
	}
	s.mergeForceCollapse()
}
