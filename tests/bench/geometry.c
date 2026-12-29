/* The kernels of geometry.scarp over predicates.c, which stands beside this file as its author published it:
   https://www.cs.cmu.edu/~quake/robust.html */
/* For random(). */
#define _DEFAULT_SOURCE
#include "predicates.c"
#include <stdint.h>
#include <string.h>
static inline uint64_t next(uint64_t *s) { uint64_t x = *s; x ^= x << 13; x ^= x >> 7; x ^= x << 17; *s = x; return x; }
static inline double fraction(uint64_t *s) { return (double)(int64_t)(next(s) >> 12) / 4503599627370496.0; }
static inline uint64_t add_bits(uint64_t h, double x) { uint64_t y; memcpy(&y, &x, 8); return h * 31 + y; }
uint64_t b_orient3d(uint8_t *m) {
  exactinit();
  double *p = (double *)m; uint64_t seed = 88172645463325252u, h = 0;
  for (int64_t i = 0; i < 30000; i++) {
    for (int64_t k = 0; k < 9; k++) p[k] = fraction(&seed);
    for (int64_t k = 0; k < 3; k++) p[9 + k] = p[k] * 0.25 + p[3 + k] * 0.3125 + p[6 + k] * 0.4375;
    h = add_bits(h, orient3d(p, p + 3, p + 6, p + 9));
  }
  return h;
}
uint64_t b_incircle(uint8_t *m) {
  exactinit();
  double *p = (double *)m; uint64_t seed = 88172645463325252u, h = 0;
  for (int64_t i = 0; i < 4000; i++) {
    for (int64_t k = 0; k < 4; k++) { double t = fraction(&seed), d = 1.0 + t * t; p[k * 2] = (1.0 - t * t) / d; p[k * 2 + 1] = 2.0 * t / d; }
    if (i & 1) { p[2] = p[1]; p[3] = p[0]; p[4] = -p[0]; p[5] = p[1]; p[6] = -p[1]; p[7] = -p[0]; }
    h = add_bits(h, incircle(p, p + 2, p + 4, p + 6));
  }
  return h;
}
uint64_t b_insphere(uint8_t *m) {
  exactinit();
  double *p = (double *)m; uint64_t seed = 88172645463325252u, h = 0;
  for (int64_t i = 0; i < 2000; i++) {
    for (int64_t k = 0; k < 15; k++) p[k] = fraction(&seed);
    h = add_bits(h, insphereslow(p, p + 3, p + 6, p + 9, p + 12));
  }
  return h;
}
