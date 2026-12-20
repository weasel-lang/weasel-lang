// Command fib is the hand-written Go version of bench/ts/fib.wsl.ts.
package main

import (
	"fmt"
	"strconv"
)

const N = 38

func fib(n float64) float64 {
	if n < 2 {
		return n
	}
	return fib(n-1) + fib(n-2)
}

func main() {
	fmt.Println(strconv.FormatFloat(fib(N), 'f', -1, 64))
}
