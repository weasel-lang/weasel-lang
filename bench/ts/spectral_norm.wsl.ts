// Spectral norm, from the Computer Language Benchmarks Game: floating-point
// arithmetic through function calls and arrays. The subset has no Math yet,
// so it prints the square of the norm instead of the norm.
// sizes: small=100 large=2000
const N = 2000;

function a(i: number, j: number): number {
    return 1 / ((i + j) * (i + j + 1) / 2 + i + 1);
}

function multiplyAv(n: number, v: number[], av: number[]): void {
    for (let i = 0; i < n; i++) {
        let sum = 0;
        for (let j = 0; j < n; j++) {
            const vj = v[j];
            if (vj !== undefined) {
                sum += a(i, j) * vj;
            }
        }
        av[i] = sum;
    }
}

function multiplyAtv(n: number, v: number[], atv: number[]): void {
    for (let i = 0; i < n; i++) {
        let sum = 0;
        for (let j = 0; j < n; j++) {
            const vj = v[j];
            if (vj !== undefined) {
                sum += a(j, i) * vj;
            }
        }
        atv[i] = sum;
    }
}

function multiplyAtAv(n: number, v: number[], out: number[], tmp: number[]): void {
    multiplyAv(n, v, tmp);
    multiplyAtv(n, tmp, out);
}

function filled(n: number, x: number): number[] {
    const xs: number[] = [];
    for (let i = 0; i < n; i++) {
        xs.push(x);
    }
    return xs;
}

const u = filled(N, 1);
const v = filled(N, 0);
const tmp = filled(N, 0);
for (let k = 0; k < 10; k++) {
    multiplyAtAv(N, u, v, tmp);
    multiplyAtAv(N, v, u, tmp);
}
let vBv = 0;
let vv = 0;
for (let i = 0; i < N; i++) {
    const ui = u[i];
    const vi = v[i];
    if (ui !== undefined && vi !== undefined) {
        vBv += ui * vi;
        vv += vi * vi;
    }
}
console.log(vBv / vv);
