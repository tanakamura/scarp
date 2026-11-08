/* Partial-sums (Great Computer Language Shootout), the series that need no libm: sums of reciprocals. */
#include <stdint.h>
#include <stdio.h>

#define N 25000000

int main(void) {
    double a3 = 0.0, a5 = 0.0, a6 = 0.0, a7 = 0.0, a8 = 0.0, alt = -1.0;
    for (int64_t k = 1; k <= N; k++) {
        double d = (double)k;
        double d2 = d * d;
        alt = -alt;
        a3 += 1.0 / (d * (d + 1.0));
        a5 += 1.0 / d;
        a6 += 1.0 / d2;
        a7 += alt / d;
        a8 += alt / (2.0 * d - 1.0);
    }
    printf("%.9f\t1/k(k+1)\n%.9f\tHarmonic\n%.9f\tRiemann Zeta\n%.9f\tAlternating Harmonic\n%.9f\tGregory\n",
           a3, a5, a6, a7, a8);
    return 0;
}
