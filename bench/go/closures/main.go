// Command closures is the hand-written Go version of bench/ts/closures.wsl.ts.
package main

import (
	"fmt"
	"strconv"
)

const N = 1000000

func mapf(xs []float64, f func(float64) float64) []float64 {
	out := make([]float64, 0, len(xs))
	for _, x := range xs {
		out = append(out, f(x))
	}
	return out
}

func reduce(xs []float64, f func(acc, x float64) float64, init float64) float64 {
	acc := init
	for _, x := range xs {
		acc = f(acc, x)
	}
	return acc
}

func makeAdder(k float64) func(float64) float64 {
	return func(x float64) float64 { return x + k }
}

func main() {
	xs := make([]float64, 0, N)
	for i := range N {
		xs = append(xs, float64(i%1000))
	}
	total := 0.0
	for round := range 10 {
		ys := mapf(xs, makeAdder(float64(round)))
		total += reduce(ys, func(acc, x float64) float64 { return acc + x }, 0)
	}
	fmt.Println(strconv.FormatFloat(total, 'f', -1, 64))
}
