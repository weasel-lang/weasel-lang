// Command sieve is the hand-written Go version of bench/ts/sieve.wsl.ts.
package main

import "fmt"

const N = 10000000

func sieve(n int) int {
	composite := make([]bool, n+1)
	primes := 0
	for i := 2; i <= n; i++ {
		if composite[i] {
			continue
		}
		primes++
		for j := i * i; j <= n; j += i {
			composite[j] = true
		}
	}
	return primes
}

func main() {
	fmt.Println(sieve(N))
}
