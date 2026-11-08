/* Nsieve-bits (Great Computer Language Shootout): the primes below three bounds, from a sieve of bits. */
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>

static int64_t nsieve(uint32_t *bits, int64_t m) {
    int64_t words = m / 32 + 1, count = 0;
    for (int64_t w = 0; w < words; w++) bits[w] = 0xffffffffu;
    for (int64_t i = 2; i <= m; i++) {
        if ((bits[i >> 5] >> (i & 31)) & 1) {
            count++;
            for (int64_t j = i + i; j <= m; j += i) bits[j >> 5] &= ~((uint32_t)1 << (j & 31));
        }
    }
    return count;
}

int main(void) {
    int64_t n = 11;
    uint32_t *bits = malloc((size_t)((((int64_t)1 << n) * 10000) / 32 + 1) * sizeof(uint32_t));
    for (int64_t k = 0; k < 3; k++) {
        int64_t m = ((int64_t)1 << (n - k)) * 10000;
        printf("Primes up to %8lld %8lld\n", (long long)m, (long long)nsieve(bits, m));
    }
    free(bits);
    return 0;
}
