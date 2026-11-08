#include <stdint.h>
#include <stdio.h>
int64_t scarp_mix(int8_t, uint16_t, int32_t, uint64_t, int8_t, uint8_t, int16_t, uint32_t);
int8_t scarp_narrow(int32_t, int32_t);
_Bool scarp_is_neg(int64_t);
int main(void) {
    printf("%lld\n", (long long)scarp_mix(-1, 65535, -100000, 5, -7, 255, -32768, 4000000000u));
    printf("%d\n", scarp_narrow(100, 100));
    printf("%d %d\n", scarp_is_neg(-3), scarp_is_neg(3));
    return 0;
}
