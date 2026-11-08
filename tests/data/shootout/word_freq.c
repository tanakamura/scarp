/* Word-frequency (Great Computer Language Shootout's wordfreq), on words made in memory: an open-addressing table
   of byte strings with FNV-1a hashes and memcmp. */
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define WORDS 2000000
#define BITS 20
#define CAPACITY ((int64_t)1 << BITS)

typedef struct { uint64_t hash; int64_t start; int64_t len; int64_t count; } Entry;

int main(void) {
    uint8_t *text = malloc(WORDS * 8);
    int64_t *starts = malloc(WORDS * sizeof(int64_t)), *lens = malloc(WORDS * sizeof(int64_t));
    uint64_t state = 88172645463325252ull;
    int64_t at = 0;
    for (int64_t w = 0; w < WORDS; w++) {
        state ^= state << 13;
        state ^= state >> 7;
        state ^= state << 17;
        int64_t len = 1 + (int64_t)(state % 5);
        starts[w] = at;
        lens[w] = len;
        for (int64_t i = 0; i < len; i++) text[at++] = (uint8_t)('a' + ((state >> (8 + 3 * i)) & 7));
    }
    Entry *table = calloc(CAPACITY, sizeof(Entry));
    int64_t distinct = 0;
    for (int64_t w = 0; w < WORDS; w++) {
        const uint8_t *word = text + starts[w];
        int64_t len = lens[w];
        uint64_t hash = 14695981039346656037ull;
        for (int64_t i = 0; i < len; i++) hash = (hash ^ word[i]) * 1099511628211ull;
        int64_t h = (int64_t)(hash >> (64 - BITS));
        for (;;) {
            Entry *e = &table[h];
            if (e->count == 0) {
                e->hash = hash;
                e->start = starts[w];
                e->len = len;
                e->count = 1;
                distinct++;
                break;
            }
            if (e->hash == hash && e->len == len && memcmp(text + e->start, word, (size_t)len) == 0) {
                e->count++;
                break;
            }
            h = (h + 1) & (CAPACITY - 1);
        }
    }
    int64_t most = 0, checksum = 0;
    for (int64_t h = 0; h < CAPACITY; h++) {
        if (table[h].count > most) most = table[h].count;
        checksum += table[h].count * table[h].len;
    }
    printf("%lld %lld %lld\n", (long long)distinct, (long long)most, (long long)checksum);
    free(table);
    free(text);
    free(starts);
    free(lens);
    return 0;
}
