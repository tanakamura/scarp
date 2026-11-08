/* Fannkuch-redux (Computer Language Benchmarks Game), one thread: the checksum and the most flips. */
#include <stdint.h>
#include <stdio.h>

#define N 10

int main(void) {
    int64_t perm[N], perm1[N], count[N];
    int64_t max_flips = 0, checksum = 0, perm_count = 0;
    for (int64_t i = 0; i < N; i++) perm1[i] = i;
    int64_t r = N;
    for (;;) {
        while (r != 1) { count[r - 1] = r; r--; }
        for (int64_t i = 0; i < N; i++) perm[i] = perm1[i];
        int64_t flips = 0;
        int64_t k = perm[0];
        while (k != 0) {
            int64_t i = 0, j = k;
            while (i < j) { int64_t t = perm[i]; perm[i] = perm[j]; perm[j] = t; i++; j--; }
            flips++;
            k = perm[0];
        }
        if (flips > max_flips) max_flips = flips;
        checksum += perm_count % 2 == 0 ? flips : -flips;
        for (;;) {
            if (r == N) {
                printf("%lld\nPfannkuchen(%d) = %lld\n", (long long)checksum, N, (long long)max_flips);
                return 0;
            }
            int64_t perm0 = perm1[0];
            for (int64_t i = 0; i < r; i++) perm1[i] = perm1[i + 1];
            perm1[r] = perm0;
            count[r]--;
            if (count[r] > 0) break;
            r++;
        }
        perm_count++;
    }
}
