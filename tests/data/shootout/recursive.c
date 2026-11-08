/* Recursive (Great Computer Language Shootout): Ackermann, Fibonacci on integers and floats, Tak on integers and
   floats; mostly calls. */
#include <stdint.h>
#include <stdio.h>

static int64_t ack(int64_t m, int64_t n) {
    if (m == 0) return n + 1;
    if (n == 0) return ack(m - 1, 1);
    return ack(m - 1, ack(m, n - 1));
}

static int64_t fib(int64_t n) {
    if (n < 2) return 1;
    return fib(n - 2) + fib(n - 1);
}

static double fibfp(double n) {
    if (n < 2.0) return 1.0;
    return fibfp(n - 2.0) + fibfp(n - 1.0);
}

static int64_t tak(int64_t x, int64_t y, int64_t z) {
    if (y < x) return tak(tak(x - 1, y, z), tak(y - 1, z, x), tak(z - 1, x, y));
    return z;
}

static double takfp(double x, double y, double z) {
    if (y < x) return takfp(takfp(x - 1.0, y, z), takfp(y - 1.0, z, x), takfp(z - 1.0, x, y));
    return z;
}

int main(void) {
    printf("Ack(3,10): %lld\n", (long long)ack(3, 10));
    printf("Fib(32): %lld\n", (long long)fib(32));
    printf("Fib(30.0): %.1f\n", fibfp(30.0));
    printf("Tak(24,16,8): %lld\n", (long long)tak(24, 16, 8));
    printf("Tak(12.0,8.0,4.0): %.1f\n", takfp(12.0, 8.0, 4.0));
    return 0;
}
