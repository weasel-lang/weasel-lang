// Command strings is the hand-written Go version of bench/ts/strings.ts. A
// Go programmer builds the string with a strings.Builder and scans its
// bytes; the length printed is still JavaScript's, in UTF-16 code units.
package main

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"
)

const N = 10000

func build(n int) string {
	var b strings.Builder
	b.WriteString("é")
	for i := range n {
		b.WriteString("ab")
		b.WriteString(strconv.Itoa(i % 10))
	}
	return b.String()
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

func main() {
	s := build(N)
	fmt.Println(utf16Len(s), strings.Count(s, "7"))
}
