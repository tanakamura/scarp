/* Mandelbrot (Computer Language Benchmarks Game), one thread: a PBM bitmap of the set, 50 iterations. */
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <unistd.h>

#define SIZE 2000
#define ITERATIONS 50

int main(void) {
    int64_t row_bytes = (SIZE + 7) / 8;
    uint8_t *bits = malloc((size_t)(row_bytes * SIZE));
    int64_t at = 0;
    for (int64_t y = 0; y < SIZE; y++) {
        uint64_t byte = 0;
        int64_t bit = 0;
        double ci = 2.0 * (double)y / SIZE - 1.0;
        for (int64_t x = 0; x < SIZE; x++) {
            double zr = 0.0, zi = 0.0, tr = 0.0, ti = 0.0;
            double cr = 2.0 * (double)x / SIZE - 1.5;
            int64_t i = 0;
            while (i < ITERATIONS && tr + ti <= 4.0) {
                zi = 2.0 * zr * zi + ci;
                zr = tr - ti + cr;
                tr = zr * zr;
                ti = zi * zi;
                i++;
            }
            byte = byte << 1;
            if (tr + ti <= 4.0) byte = byte | 1;
            bit++;
            if (bit == 8) {
                bits[at++] = (uint8_t)byte;
                byte = 0;
                bit = 0;
            } else if (x == SIZE - 1) {
                bits[at++] = (uint8_t)(byte << (8 - SIZE % 8));
                byte = 0;
                bit = 0;
            }
        }
    }
    printf("P4\n%d %d\n", SIZE, SIZE);
    fflush(stdout);
    write(1, bits, (size_t)at);
    free(bits);
    return 0;
}
