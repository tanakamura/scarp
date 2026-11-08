/* Wc (Great Computer Language Shootout's wc), on text made in memory: the lines, words and bytes, one byte at a
   time. */
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>

#define BYTES 100000000

int main(void) {
    static const char alphabet[] = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789     \n\n";
    uint8_t *text = malloc(BYTES);
    uint64_t state = 2463534242ull;
    for (int64_t i = 0; i < BYTES; i++) {
        state ^= state << 13;
        state ^= state >> 7;
        state ^= state << 17;
        text[i] = (uint8_t)alphabet[(state >> 32) % 69];
    }
    int64_t lines = 0, words = 0, in_word = 0;
    for (int64_t i = 0; i < BYTES; i++) {
        uint8_t c = text[i];
        if (c == '\n') lines++;
        if (c == ' ' || c == '\n' || c == '\t') {
            in_word = 0;
        } else if (in_word == 0) {
            in_word = 1;
            words++;
        }
    }
    printf("%lld %lld %lld\n", (long long)lines, (long long)words, (long long)BYTES);
    free(text);
    return 0;
}
