/* K-nucleotide (Computer Language Benchmarks Game), one thread, on a generated sequence instead of stdin: the
   frequencies of the 1- and 2-mers and the counts of five k-mers, from an open-addressing hash table. */
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define LENGTH 2500000
#define BITS 22
#define CAPACITY ((int64_t)1 << BITS)
#define IM 139968
#define IA 3877
#define IC 29573

typedef struct { uint64_t key; int64_t count; } Entry;

static uint64_t last = 42;
static double gen_random(double max) {
    last = (last * IA + IC) % IM;
    return max * (double)last / (double)IM;
}

static int64_t slot(Entry *table, uint64_t key) {
    int64_t h = (int64_t)((key * 0x9E3779B97F4A7C15ull) >> (64 - BITS));
    while (table[h].key != 0 && table[h].key != key + 1) h = (h + 1) & (CAPACITY - 1);
    return h;
}

static void count(Entry *table, const uint8_t *seq, int64_t k) {
    memset(table, 0, (size_t)CAPACITY * sizeof(Entry));
    uint64_t mask = ((uint64_t)1 << (2 * k)) - 1, key = 0;
    for (int64_t i = 0; i < LENGTH; i++) {
        key = ((key << 2) | seq[i]) & mask;
        if (i >= k - 1) {
            int64_t h = slot(table, key);
            table[h].key = key + 1;
            table[h].count++;
        }
    }
}

static void frequencies(Entry *table, const uint8_t *seq, int64_t k) {
    count(table, seq, k);
    uint64_t keys[16];
    int64_t counts[16], n = 0;
    for (int64_t h = 0; h < CAPACITY; h++) {
        if (table[h].key != 0) {
            int64_t at = n++;
            while (at > 0 && (counts[at - 1] < table[h].count ||
                              (counts[at - 1] == table[h].count && keys[at - 1] > table[h].key - 1))) {
                keys[at] = keys[at - 1];
                counts[at] = counts[at - 1];
                at--;
            }
            keys[at] = table[h].key - 1;
            counts[at] = table[h].count;
        }
    }
    for (int64_t i = 0; i < n; i++) {
        char name[4];
        for (int64_t j = 0; j < k; j++) name[j] = "ACGT"[(keys[i] >> (2 * (k - 1 - j))) & 3];
        name[k] = 0;
        printf("%s %.3f\n", name, 100.0 * (double)counts[i] / (double)(LENGTH - k + 1));
    }
    printf("\n");
}

static void sample(Entry *table, const uint8_t *seq, const char *name) {
    int64_t k = (int64_t)strlen(name);
    uint64_t key = 0;
    for (int64_t j = 0; j < k; j++) key = (key << 2) | (uint64_t)(strchr("ACGT", name[j]) - "ACGT");
    count(table, seq, k);
    printf("%lld\t%s\n", (long long)table[slot(table, key)].count, name);
}

int main(void) {
    static const double homo[] = {0.3029549426680, 0.1979883004921, 0.1975473066391, 0.3015094502008};
    double cumulative[4], sum = 0.0;
    for (int64_t i = 0; i < 4; i++) { sum += homo[i]; cumulative[i] = sum; }
    uint8_t *seq = malloc(LENGTH);
    for (int64_t i = 0; i < LENGTH; i++) {
        double r = gen_random(1.0);
        uint8_t k = 0;
        while (k < 3 && r >= cumulative[k]) k++;
        seq[i] = k;
    }
    Entry *table = malloc((size_t)CAPACITY * sizeof(Entry));
    frequencies(table, seq, 1);
    frequencies(table, seq, 2);
    sample(table, seq, "GGT");
    sample(table, seq, "GGTA");
    sample(table, seq, "GGTATT");
    sample(table, seq, "GGTATTTTAATT");
    sample(table, seq, "GGTATTTTAATTTATAGT");
    free(table);
    free(seq);
    return 0;
}
