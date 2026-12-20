// Command mandelbrot is the hand-written Go version of
// bench/ts/mandelbrot.wsl.ts. Products are converted with float64(...) where a
// sum follows, so that Go does not fuse them into one multiply-add, which
// JavaScript never does.
package main

import "fmt"

const N = 2000

func mandelbrot(n int) int {
	inside := 0
	for y := range n {
		ci := 2*float64(y)/float64(n) - 1
		for x := range n {
			cr := 2*float64(x)/float64(n) - 1.5
			var zr, zi float64
			escaped := false
			for range 50 {
				tr := float64(zr*zr) - float64(zi*zi) + cr
				zi = float64(2*zr*zi) + ci
				zr = tr
				if float64(zr*zr)+float64(zi*zi) > 4 {
					escaped = true
					break
				}
			}
			if !escaped {
				inside++
			}
		}
	}
	return inside
}

func main() {
	fmt.Println(mandelbrot(N))
}
