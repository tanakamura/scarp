/* Random (Great Computer Language Shootout): the linear congruential generator of the benchmarks, many times; a
   remainder by a constant that is not a power of two. */
#include <stdint.h>
#include <stdio.h>

#define N 50000000
#define IM 139968
#define IA 3877
#define IC 29573

int main(void) {
    uint64_t last = 42;
    double result = 0.0;
    for (int64_t i = 0; i < N; i++) {
        last = (last * IA + IC) % IM;
        result = 100.0 * (double)last / (double)IM;
    }
    printf("%.9f\n", result);
    return 0;
}
