// Sieve of Eratosthenes: array reads, writes and appends, with the
// T | undefined index reads that noUncheckedIndexedAccess gives.
// sizes: small=100000 large=10000000
const N = 10000000;

function sieve(n: number): number {
    const composite: boolean[] = [];
    for (let i = 0; i <= n; i++) {
        composite.push(false);
    }
    let primes = 0;
    for (let i = 2; i <= n; i++) {
        if (composite[i] === true) {
            continue;
        }
        primes++;
        for (let j = i * i; j <= n; j += i) {
            composite[j] = true;
        }
    }
    return primes;
}

console.log(sieve(N));
