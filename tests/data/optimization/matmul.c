/* Naive f64 matrix product for 900x900 matrices; the same algorithm and operation order as matmul.scarp. */
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define SIZE 900L

static void multiply(double *a, double *b, double *c) {
    for (long row = 0; row < SIZE; row++)
        for (long column = 0; column < SIZE; column++) {
            double total = 0.0;
            for (long k = 0; k < SIZE; k++) total = total + a[row * SIZE + k] * b[k * SIZE + column];
            c[row * SIZE + column] = total;
        }
}

static void print_f64(double value) {
    uint64_t bits;
    memcpy(&bits, &value, 8);
    printf("%016llx\n", (unsigned long long)bits);
}

int main(void) {
    size_t cells = (size_t)SIZE * SIZE;
    double *a = malloc(cells * 8), *b = malloc(cells * 8), *c = malloc(cells * 8);
    uint32_t seed = 12345;
    for (long i = 0; i < SIZE * SIZE; i++) {
        seed = seed * 1103515245u + 12345u;
        a[i] = (double)((seed >> 8) & 1023u) / 512.0;
        seed = seed * 1103515245u + 12345u;
        b[i] = (double)((seed >> 8) & 1023u) / 512.0;
    }
    multiply(a, b, c);
    double sum = 0.0, weighted = 0.0;
    for (long k = 0; k < SIZE * SIZE; k++) {
        sum = sum + c[k];
        weighted = weighted + c[k] * (double)(k % 7);
    }
    print_f64(sum);
    print_f64(weighted);
    return 0;
}
