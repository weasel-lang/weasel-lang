// Command strings is the hand-written Go version of bench/ts/strings.wsl.ts. A
// Go programmer builds each string with a strings.Builder: from pieces, with
// fmt.Fprintf for the template literal, and from chunks built the same way.
package main

import (
	"fmt"
	"strconv"
	"strings"
)

const N = 50000

func build(n int) string {
	var b strings.Builder
	b.WriteString("é")
	for i := range n {
		b.WriteString("ab")
		b.WriteString(strconv.Itoa(i % 10))
	}
	return b.String()
}

func buildTemplate(n int) string {
	var b strings.Builder
	b.WriteString("é")
	for i := range n {
		fmt.Fprintf(&b, "ab%d", i%10)
	}
	return b.String()
}

func buildChunked(n int) string {
	var b, chunk strings.Builder
	b.WriteString("é")
	for i := range n {
		chunk.WriteString("ab")
		chunk.WriteString(strconv.Itoa(i % 10))
		if i%100 == 99 {
			b.WriteString(chunk.String())
			chunk.Reset()
		}
	}
	b.WriteString(chunk.String())
	return b.String()
}

func main() {
	a, b, c := build(N), buildTemplate(N), buildChunked(N)
	fmt.Println(a == b, a == c, a == c+"!")
}
