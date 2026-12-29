/* The kernels, or those named after the number of turns, timed: the best of the turns, and the result, which every
   compiler must agree on. */
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
#define X(n) uint64_t b_##n(uint8_t *);
#include "kernels.h"
#undef X
static const struct { const char *name; uint64_t (*f)(uint8_t *); } all[] = {
#define X(n) {#n, b_##n},
#include "kernels.h"
};
static double now(void) { struct timespec t; clock_gettime(CLOCK_MONOTONIC, &t); return t.tv_sec * 1e3 + t.tv_nsec / 1e6; }
static int wanted(int c, char **v, const char *name) {
  for (int i = 2; i < c; i++) if (!strcmp(v[i], name)) return 1;
  return c <= 2;
}
int main(int c, char **v) {
  uint8_t *m = calloc(1, 16 << 20); int turns = c > 1 ? atoi(v[1]) : 5;
  for (unsigned i = 0; i < sizeof all / sizeof *all; i++) {
    if (!wanted(c, v, all[i].name)) continue;
    double best = 1e9; uint64_t r = 0;
    for (int k = 0; k < turns; k++) { double s = now(); r = all[i].f(m); double e = now() - s; if (e < best) best = e; }
    printf("%s %.4f %016llx\n", all[i].name, best, (unsigned long long)r);
  }
}
