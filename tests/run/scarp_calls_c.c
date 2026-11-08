#include <stdint.h>
int64_t c_weighted8(int64_t a, int64_t b, int64_t c, int64_t d, int64_t e, int64_t f, int64_t g, int64_t h) {
    return a + 2 * b + 3 * c + 4 * d + 5 * e + 6 * f + 7 * g + 8 * h;
}
/* Return through a wider register so upper bits are not clean. */
uint8_t c_low_byte(int64_t x) { return (uint8_t)x; }
int16_t c_low_short(int64_t x) { return (int16_t)x; }
