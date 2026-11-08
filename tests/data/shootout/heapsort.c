/* Heapsort (Great Computer Language Shootout): a million random floats sorted in place, one-based. */
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>

#define N 1000000
#define IM 139968
#define IA 3877
#define IC 29573

static uint64_t last = 42;
static double gen_random(double max) {
    last = (last * IA + IC) % IM;
    return max * (double)last / (double)IM;
}

static void heapsort(int64_t n, double *ra) {
    int64_t ir = n, l = (n >> 1) + 1;
    for (;;) {
        double rra;
        if (l > 1) {
            l--;
            rra = ra[l];
        } else {
            rra = ra[ir];
            ra[ir] = ra[1];
            ir--;
            if (ir == 1) { ra[1] = rra; return; }
        }
        int64_t i = l, j = l << 1;
        while (j <= ir) {
            if (j < ir && ra[j] < ra[j + 1]) j++;
            if (rra < ra[j]) {
                ra[i] = ra[j];
                i = j;
                j = j + i;
            } else {
                j = ir + 1;
            }
        }
        ra[i] = rra;
    }
}

int main(void) {
    double *ary = malloc((N + 1) * sizeof(double));
    for (int64_t i = 1; i <= N; i++) ary[i] = gen_random(1.0);
    heapsort(N, ary);
    printf("%.10f %.10f %.10f\n", ary[1], ary[N / 2], ary[N]);
    free(ary);
    return 0;
}
