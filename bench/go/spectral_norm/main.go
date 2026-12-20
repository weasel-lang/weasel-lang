// Command spectral_norm is the hand-written Go version of
// bench/ts/spectral_norm.wsl.ts. Products are converted with float64(...) where
// a sum follows, so that Go does not fuse them into one multiply-add, which
// JavaScript never does.
package main

import (
	"fmt"
	"strconv"
)

const N = 2000

func a(i, j float64) float64 {
	return 1 / (float64((i+j)*(i+j+1))/2 + i + 1)
}

func multiplyAv(v, av []float64) {
	for i := range av {
		sum := 0.0
		for j, vj := range v {
			sum += float64(a(float64(i), float64(j)) * vj)
		}
		av[i] = sum
	}
}

func multiplyAtv(v, atv []float64) {
	for i := range atv {
		sum := 0.0
		for j, vj := range v {
			sum += float64(a(float64(j), float64(i)) * vj)
		}
		atv[i] = sum
	}
}

func multiplyAtAv(v, out, tmp []float64) {
	multiplyAv(v, tmp)
	multiplyAtv(tmp, out)
}

func main() {
	u := make([]float64, N)
	for i := range u {
		u[i] = 1
	}
	v := make([]float64, N)
	tmp := make([]float64, N)
	for range 10 {
		multiplyAtAv(u, v, tmp)
		multiplyAtAv(v, u, tmp)
	}
	var vBv, vv float64
	for i := range u {
		vBv += float64(u[i] * v[i])
		vv += float64(v[i] * v[i])
	}
	fmt.Println(strconv.FormatFloat(vBv/vv, 'f', -1, 64))
}
