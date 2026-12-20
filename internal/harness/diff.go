package harness

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// diffContext is the number of unchanged lines shown around each change.
const diffContext = 3

// maxDiffCells bounds the size of the table the line diff fills in. Beyond
// it, the differing middle of the two texts is shown as one replacement.
const maxDiffCells = 4 << 20

// Diff returns a unified diff of two texts, line by line, from oldName (lines
// prefixed with "-") to newName (lines prefixed with "+"), or "" if the texts
// are equal.
//
// Lines are compared with their line endings, so "a" and "a\n" differ, and a
// last line without a newline is marked as in diff(1). A line that holds
// control characters, invalid UTF-8 or trailing white space is shown quoted
// as a Go string, so that differences that do not show as text still show.
func Diff(oldName, old, newName, new string) string {
	if old == new {
		return ""
	}
	a, b := splitLines(old), splitLines(new)
	ops := diffLines(a, b)

	var out strings.Builder
	fmt.Fprintf(&out, "--- %s\n+++ %s\n", oldName, newName)
	for start := 0; start < len(ops); {
		// Find the next change and the extent of its hunk: changes closer
		// together than twice the context share a hunk.
		first := start
		for first < len(ops) && ops[first].kind == opEqual {
			first++
		}
		if first == len(ops) {
			break
		}
		last := first // the last change in the hunk
		for i := first; i < len(ops); i++ {
			if ops[i].kind != opEqual {
				last = i
				continue
			}
			if i-last > 2*diffContext {
				break
			}
		}
		lo := max(first-diffContext, start)
		hi := min(last+diffContext+1, len(ops))

		aStart, bStart := ops[lo].a, ops[lo].b
		aLen, bLen := 0, 0
		for _, op := range ops[lo:hi] {
			if op.kind != opInsert {
				aLen++
			}
			if op.kind != opDelete {
				bLen++
			}
		}
		fmt.Fprintf(&out, "@@ -%s +%s @@\n", hunkRange(aStart, aLen), hunkRange(bStart, bLen))
		for _, op := range ops[lo:hi] {
			switch op.kind {
			case opEqual:
				writeDiffLine(&out, ' ', a[op.a])
			case opDelete:
				writeDiffLine(&out, '-', a[op.a])
			case opInsert:
				writeDiffLine(&out, '+', b[op.b])
			}
		}
		start = hi
	}
	return out.String()
}

// hunkRange formats a hunk's line range as diff -u does: 1-based start and
// length, with an empty range given as the line before it.
func hunkRange(start, n int) string {
	if n == 0 {
		return fmt.Sprintf("%d,0", start)
	}
	if n == 1 {
		return strconv.Itoa(start + 1)
	}
	return fmt.Sprintf("%d,%d", start+1, n)
}

// splitLines splits s into lines, each with its "\n" except perhaps the
// last.
func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	lines := strings.SplitAfter(s, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func writeDiffLine(out *strings.Builder, prefix byte, line string) {
	text, newline := strings.CutSuffix(line, "\n")
	out.WriteByte(prefix)
	if plain(text) {
		out.WriteString(text)
	} else {
		out.WriteString(strconv.Quote(text))
	}
	out.WriteByte('\n')
	if !newline {
		out.WriteString("\\ No newline at end of file\n")
	}
}

// plain reports whether a line can be shown as it is: valid UTF-8 without
// control characters other than tab, and without trailing white space.
func plain(s string) bool {
	if !utf8.ValidString(s) || strings.TrimRightFunc(s, unicode.IsSpace) != s {
		return false
	}
	for _, r := range s {
		if r != '\t' && (unicode.IsControl(r) || r == utf8.RuneError) {
			return false
		}
	}
	return true
}

type opKind int

const (
	opEqual opKind = iota
	opDelete
	opInsert
)

// diffOp is one step of an edit script: a line of a kept (opEqual), a line
// of a removed (opDelete) or a line of b added (opInsert). a and b are the
// positions in each text at that step.
type diffOp struct {
	kind opKind
	a, b int
}

// diffLines returns an edit script from a to b that keeps a longest common
// subsequence of lines.
func diffLines(a, b []string) []diffOp {
	// Common prefix and suffix first: they are usually most of the text.
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	var ops []diffOp
	for i := range pre {
		ops = append(ops, diffOp{opEqual, i, i})
	}
	ma, mb := a[pre:len(a)-suf], b[pre:len(b)-suf]
	ops = append(ops, lcsOps(ma, mb, pre)...)
	for i := range suf {
		ops = append(ops, diffOp{opEqual, len(a) - suf + i, len(b) - suf + i})
	}
	return ops
}

// lcsOps diffs a and b, which start at line off of both texts, with the
// textbook longest-common-subsequence table, or as a plain replacement if
// the table would be too large.
func lcsOps(a, b []string, off int) []diffOp {
	n, m := len(a), len(b)
	var ops []diffOp
	if n*m > maxDiffCells {
		for i := range n {
			ops = append(ops, diffOp{opDelete, off + i, off})
		}
		for j := range m {
			ops = append(ops, diffOp{opInsert, off + n, off + j})
		}
		return ops
	}
	// lcs[i][j] is the length of the LCS of a[i:] and b[j:].
	lcs := make([][]int32, n+1)
	for i := range lcs {
		lcs[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i < n && j < m && a[i] == b[j]:
			ops = append(ops, diffOp{opEqual, off + i, off + j})
			i++
			j++
		case j < m && (i == n || lcs[i][j+1] > lcs[i+1][j]):
			ops = append(ops, diffOp{opInsert, off + i, off + j})
			j++
		default:
			ops = append(ops, diffOp{opDelete, off + i, off + j})
			i++
		}
	}
	return ops
}
