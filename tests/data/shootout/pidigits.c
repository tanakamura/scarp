/* Pidigits (Computer Language Benchmarks Game) with a 64-bit spigot instead of GMP: 10000 digits of pi, four at a
   time; mostly integer division. */
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>

#define DIGITS 10000
#define TERMS (DIGITS / 4 * 14)

int main(void) {
    int64_t *f = malloc((TERMS + 1) * sizeof(int64_t));
    int64_t a = 10000, c = TERMS, e = 0;
    for (int64_t b = 0; b < c; b++) f[b] = a / 5;
    int64_t groups = 0;
    while (c * 2 != 0) {
        int64_t d = 0, g = c * 2, b = c;
        for (;;) {
            d += f[b] * a;
            g--;
            f[b] = d % g;
            d /= g;
            g--;
            b--;
            if (b == 0) break;
            d *= b;
        }
        printf("%.4lld", (long long)(e + d / a));
        groups++;
        if (groups % 10 == 0) printf("\n");
        e = d % a;
        c -= 14;
    }
    printf("\n");
    free(f);
    return 0;
}
