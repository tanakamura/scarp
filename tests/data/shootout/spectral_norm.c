/* Spectral-norm (Computer Language Benchmarks Game), one thread: the largest singular value of A. */
#include <math.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>

#define N 2000

static double eval_a(int64_t i, int64_t j) { return 1.0 / (double)((i + j) * (i + j + 1) / 2 + i + 1); }

static void times(const double *u, double *au) {
    for (int64_t i = 0; i < N; i++) {
        double sum = 0.0;
        for (int64_t j = 0; j < N; j++) sum += eval_a(i, j) * u[j];
        au[i] = sum;
    }
}

static void times_transposed(const double *u, double *au) {
    for (int64_t i = 0; i < N; i++) {
        double sum = 0.0;
        for (int64_t j = 0; j < N; j++) sum += eval_a(j, i) * u[j];
        au[i] = sum;
    }
}

static void times_ata(const double *u, double *atau, double *scratch) {
    times(u, scratch);
    times_transposed(scratch, atau);
}

int main(void) {
    double *u = malloc(N * sizeof(double)), *v = malloc(N * sizeof(double)), *w = malloc(N * sizeof(double));
    for (int64_t i = 0; i < N; i++) u[i] = 1.0;
    for (int64_t k = 0; k < 10; k++) {
        times_ata(u, v, w);
        times_ata(v, u, w);
    }
    double vbv = 0.0, vv = 0.0;
    for (int64_t i = 0; i < N; i++) {
        vbv += u[i] * v[i];
        vv += v[i] * v[i];
    }
    printf("%0.9f\n", sqrt(vbv / vv));
    free(u);
    free(v);
    free(w);
    return 0;
}
