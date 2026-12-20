// Mandelbrot set: tight floating-point loops with no calls or arrays. Prints
// how many points of an N x N grid are in the set instead of an image.
// sizes: small=200 large=2000
const N = 2000;

function mandelbrot(n: number): number {
    let inside = 0;
    for (let y = 0; y < n; y++) {
        const ci = 2 * y / n - 1;
        for (let x = 0; x < n; x++) {
            const cr = 2 * x / n - 1.5;
            let zr = 0;
            let zi = 0;
            let escaped = false;
            for (let i = 0; i < 50; i++) {
                const tr = zr * zr - zi * zi + cr;
                zi = 2 * zr * zi + ci;
                zr = tr;
                if (zr * zr + zi * zi > 4) {
                    escaped = true;
                    break;
                }
            }
            if (!escaped) {
                inside++;
            }
        }
    }
    return inside;
}

console.log(mandelbrot(N));
