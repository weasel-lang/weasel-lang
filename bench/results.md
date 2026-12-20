# weasel-ts benchmarks

- Date: 2026-12-20
- Machine: Apple M4, darwin/arm64, 10 CPUs
- weasel-ts: a9426be
- Go: 1.27.5
- Node.js: 26.15.1
- Bun: 1.4.5
- Runs: 10 timed runs of each version, after one untimed run that checks its output

## Time

The median wall-clock time of the runs, process start to exit. Node.js ÷ weasel is how many times longer Node.js takes; weasel ÷ Go is what weasel's generated Go costs over the hand-written Go.

| Program | Size | weasel | Go | Node.js | Bun | Node.js ÷ weasel | weasel ÷ Go |
|---|---|--:|--:|--:|--:|--:|--:|
| closures | small (N=10000) | 3.6 ms | 2.5 ms | 47 ms | 8.0 ms | 13.3× | 1.4× |
| closures | large (N=1000000) | 98 ms | 14 ms | 140 ms | 45 ms | 1.4× | 7.1× |
| fib | small (N=20) | 2.6 ms | 2.3 ms | 44 ms | 6.5 ms | 16.9× | 1.1× |
| fib | large (N=38) | 94 ms | 94 ms | 249 ms | 144 ms | 2.7× | 1.0× |
| hello | – | 2.4 ms | 2.3 ms | 44 ms | 6.4 ms | 18.3× | 1.0× |
| mandelbrot | small (N=200) | 4.5 ms | 4.3 ms | 47 ms | 9.0 ms | 10.4× | 1.1× |
| mandelbrot | large (N=2000) | 186 ms | 182 ms | 173 ms | 176 ms | 0.93× | 1.0× |
| sieve | small (N=100000) | 3.3 ms | 2.5 ms | 47 ms | 7.9 ms | 14.4× | 1.3× |
| sieve | large (N=10000000) | 63 ms | 18 ms | 182 ms | 93 ms | 2.9× | 3.5× |
| spectral_norm | small (N=100) | 3.1 ms | 2.7 ms | 46 ms | 8.2 ms | 15.0× | 1.1× |
| spectral_norm | large (N=2000) | 197 ms | 139 ms | 204 ms | 215 ms | 1.0× | 1.4× |
| strings | small (N=1000) | 15 ms | 2.4 ms | 45 ms | 6.6 ms | 2.9× | 6.5× |
| strings | large (N=10000) | 1228 ms | 3.5 ms | 45 ms | 7.1 ms | 0.04× | 354.7× |

## Memory

The largest peak resident set size of the runs.

| Program | Size | weasel | Go | Node.js | Bun | Node.js ÷ weasel | weasel ÷ Go |
|---|---|--:|--:|--:|--:|--:|--:|
| closures | small (N=10000) | 9.3 MiB | 5.2 MiB | 47.8 MiB | 22.6 MiB | 5.1× | 1.8× |
| closures | large (N=1000000) | 66.5 MiB | 36.2 MiB | 268.9 MiB | 122.3 MiB | 4.0× | 1.8× |
| fib | small (N=20) | 4.5 MiB | 4.2 MiB | 39.6 MiB | 15.7 MiB | 8.8× | 1.1× |
| fib | large (N=38) | 4.5 MiB | 4.3 MiB | 42.0 MiB | 18.9 MiB | 9.4× | 1.0× |
| hello | – | 4.5 MiB | 4.3 MiB | 39.3 MiB | 13.1 MiB | 8.7× | 1.0× |
| mandelbrot | small (N=200) | 4.4 MiB | 4.2 MiB | 43.5 MiB | 20.6 MiB | 9.8× | 1.1× |
| mandelbrot | large (N=2000) | 4.5 MiB | 4.3 MiB | 44.6 MiB | 20.7 MiB | 9.9× | 1.0× |
| sieve | small (N=100000) | 5.2 MiB | 4.4 MiB | 45.5 MiB | 22.8 MiB | 8.7× | 1.2× |
| sieve | large (N=10000000) | 41.3 MiB | 14.4 MiB | 339.2 MiB | 287.6 MiB | 8.2× | 2.9× |
| spectral_norm | small (N=100) | 4.4 MiB | 4.4 MiB | 45.1 MiB | 21.1 MiB | 10.2× | 1.0× |
| spectral_norm | large (N=2000) | 4.9 MiB | 4.4 MiB | 45.1 MiB | 23.4 MiB | 9.2× | 1.1× |
| strings | small (N=1000) | 8.8 MiB | 4.3 MiB | 39.7 MiB | 15.6 MiB | 4.5× | 2.0× |
| strings | large (N=10000) | 14.0 MiB | 4.6 MiB | 43.2 MiB | 18.5 MiB | 3.1× | 3.1× |

## Build

`weasel build` time, with a warm Go build cache, and the size of the executables.

| Program | Size | weasel build | weasel executable | Go executable |
|---|---|--:|--:|--:|
| closures | small (N=10000) | 765 ms | 2.5 MiB | 2.3 MiB |
| closures | large (N=1000000) | 437 ms | 2.5 MiB | 2.3 MiB |
| fib | small (N=20) | 424 ms | 2.5 MiB | 2.3 MiB |
| fib | large (N=38) | 424 ms | 2.5 MiB | 2.3 MiB |
| hello | – | 422 ms | 2.5 MiB | 2.3 MiB |
| mandelbrot | small (N=200) | 424 ms | 2.5 MiB | 2.3 MiB |
| mandelbrot | large (N=2000) | 433 ms | 2.5 MiB | 2.3 MiB |
| sieve | small (N=100000) | 428 ms | 2.6 MiB | 2.3 MiB |
| sieve | large (N=10000000) | 428 ms | 2.6 MiB | 2.3 MiB |
| spectral_norm | small (N=100) | 429 ms | 2.6 MiB | 2.3 MiB |
| spectral_norm | large (N=2000) | 432 ms | 2.6 MiB | 2.3 MiB |
| strings | small (N=1000) | 428 ms | 2.5 MiB | 2.3 MiB |
| strings | large (N=10000) | 428 ms | 2.5 MiB | 2.3 MiB |
