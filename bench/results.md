# weasel-ts benchmarks

- Date: 2026-12-20
- Machine: Apple M4, darwin/arm64, 10 CPUs
- weasel-ts: 60d1d4a (with uncommitted changes)
- Go: 1.27.5
- Node.js: 26.15.1
- Bun: 1.4.5
- Runs: 10 timed runs of each version, after one untimed run that checks its output

## Time

The median wall-clock time of the runs, process start to exit. Node.js ÷ weasel is how many times longer Node.js takes; weasel ÷ Go is what weasel's generated Go costs over the hand-written Go.

| Program | Size | weasel | Go | Node.js | Bun | Node.js ÷ weasel | weasel ÷ Go |
|---|---|--:|--:|--:|--:|--:|--:|
| closures | small (N=10000) | 4.5 ms | 3.4 ms | 48 ms | 8.9 ms | 10.7× | 1.3× |
| closures | large (N=1000000) | 98 ms | 15 ms | 139 ms | 46 ms | 1.4× | 6.7× |
| fib | small (N=20) | 3.5 ms | 3.2 ms | 45 ms | 7.7 ms | 12.9× | 1.1× |
| fib | large (N=38) | 95 ms | 95 ms | 250 ms | 144 ms | 2.6× | 1.00× |
| hello | – | 3.5 ms | 3.2 ms | 46 ms | 7.5 ms | 13.0× | 1.1× |
| mandelbrot | small (N=200) | 5.6 ms | 5.2 ms | 48 ms | 10 ms | 8.5× | 1.1× |
| mandelbrot | large (N=2000) | 187 ms | 184 ms | 174 ms | 177 ms | 0.93× | 1.0× |
| sieve | small (N=100000) | 4.3 ms | 3.3 ms | 48 ms | 8.8 ms | 11.2× | 1.3× |
| sieve | large (N=10000000) | 65 ms | 19 ms | 182 ms | 93 ms | 2.8× | 3.4× |
| spectral_norm | small (N=100) | 4.2 ms | 3.7 ms | 47 ms | 9.4 ms | 11.2× | 1.2× |
| spectral_norm | large (N=2000) | 200 ms | 141 ms | 205 ms | 219 ms | 1.0× | 1.4× |
| strings | small (N=10000) | 23 ms | 3.8 ms | 47 ms | 8.6 ms | 2.0× | 6.0× |
| strings | large (N=50000) | 389 ms | 5.9 ms | 53 ms | 10 ms | 0.14× | 65.8× |

## Memory

The largest peak resident set size of the runs.

| Program | Size | weasel | Go | Node.js | Bun | Node.js ÷ weasel | weasel ÷ Go |
|---|---|--:|--:|--:|--:|--:|--:|
| closures | small (N=10000) | 9.1 MiB | 5.2 MiB | 47.8 MiB | 22.5 MiB | 5.2× | 1.8× |
| closures | large (N=1000000) | 69.7 MiB | 36.1 MiB | 269.0 MiB | 118.8 MiB | 3.9× | 1.9× |
| fib | small (N=20) | 4.5 MiB | 4.4 MiB | 39.6 MiB | 15.7 MiB | 8.8× | 1.0× |
| fib | large (N=38) | 4.5 MiB | 4.2 MiB | 42.0 MiB | 19.0 MiB | 9.3× | 1.1× |
| hello | – | 4.4 MiB | 4.3 MiB | 39.4 MiB | 13.1 MiB | 8.9× | 1.0× |
| mandelbrot | small (N=200) | 4.5 MiB | 4.3 MiB | 43.5 MiB | 20.6 MiB | 9.6× | 1.1× |
| mandelbrot | large (N=2000) | 4.6 MiB | 4.4 MiB | 44.6 MiB | 20.7 MiB | 9.8× | 1.0× |
| sieve | small (N=100000) | 5.2 MiB | 4.5 MiB | 45.5 MiB | 22.9 MiB | 8.8× | 1.2× |
| sieve | large (N=10000000) | 44.4 MiB | 14.4 MiB | 339.1 MiB | 287.7 MiB | 7.6× | 3.1× |
| spectral_norm | small (N=100) | 4.7 MiB | 4.3 MiB | 45.2 MiB | 21.1 MiB | 9.7× | 1.1× |
| spectral_norm | large (N=2000) | 4.8 MiB | 4.4 MiB | 45.1 MiB | 23.5 MiB | 9.5× | 1.1× |
| strings | small (N=10000) | 16.8 MiB | 5.1 MiB | 45.6 MiB | 18.9 MiB | 2.7× | 3.3× |
| strings | large (N=50000) | 80.8 MiB | 7.2 MiB | 57.9 MiB | 27.1 MiB | 0.72× | 11.3× |

## Build

`weasel build` time, with a warm Go build cache, and the size of the executables.

| Program | Size | weasel build | weasel executable | Go executable |
|---|---|--:|--:|--:|
| closures | small (N=10000) | 648 ms | 2.5 MiB | 2.3 MiB |
| closures | large (N=1000000) | 450 ms | 2.5 MiB | 2.3 MiB |
| fib | small (N=20) | 442 ms | 2.5 MiB | 2.3 MiB |
| fib | large (N=38) | 444 ms | 2.5 MiB | 2.3 MiB |
| hello | – | 449 ms | 2.5 MiB | 2.3 MiB |
| mandelbrot | small (N=200) | 447 ms | 2.5 MiB | 2.3 MiB |
| mandelbrot | large (N=2000) | 456 ms | 2.5 MiB | 2.3 MiB |
| sieve | small (N=100000) | 442 ms | 2.6 MiB | 2.3 MiB |
| sieve | large (N=10000000) | 447 ms | 2.6 MiB | 2.3 MiB |
| spectral_norm | small (N=100) | 445 ms | 2.6 MiB | 2.3 MiB |
| spectral_norm | large (N=2000) | 451 ms | 2.6 MiB | 2.3 MiB |
| strings | small (N=10000) | 448 ms | 2.5 MiB | 2.3 MiB |
| strings | large (N=50000) | 448 ms | 2.5 MiB | 2.3 MiB |
