/* Sieve of Eratosthenes over 40M bytes, repeated; the same algorithm as sieve.scarp. */
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>

#define LIMIT 40000000u
#define ROUNDS 3u

int main(void) {
    uint8_t *flags = malloc(LIMIT + 1);
    uint64_t checksum = 0, count = 0;
    for (uint64_t round = 0; round < ROUNDS; round++) {
        for (uint64_t i = 0; i <= LIMIT; i++) flags[i] = 1;
        flags[0] = 0;
        flags[1] = 0;
        for (uint64_t p = 2; p * p <= LIMIT; p++)
            if (flags[p])
                for (uint64_t multiple = p * p; multiple <= LIMIT; multiple += p) flags[multiple] = 0;
        count = 0;
        for (uint64_t n = 0; n <= LIMIT; n++)
            if (flags[n]) {
                count++;
                checksum = checksum * 31 + n;
            }
    }
    printf("%llu\n%llu\n", (unsigned long long)count, (unsigned long long)checksum);
    free(flags);
    return 0;
}
