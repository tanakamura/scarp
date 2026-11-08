/* Open-addressing hash table of u64 keys with FNV-1a; the same algorithm as hash_table.scarp. */
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>

#define CAPACITY 4194304u
#define KEYS 2000000u
#define LOOKUPS 8000000u

static uint64_t xorshift(uint64_t x) {
    x ^= x << 13;
    x ^= x >> 7;
    x ^= x << 17;
    return x;
}

/* FNV-1a over the eight little-endian bytes of KEY. */
static uint64_t hash(uint64_t key) {
    uint64_t h = 14695981039346656037u;
    for (uint64_t byte = 0; byte < 8; byte++) h = (h ^ ((key >> (byte * 8)) & 255)) * 1099511628211u;
    return h;
}

/* Store VALUE under KEY (non-zero); false when KEY was already present. */
static int insert(uint64_t *slots, uint64_t *values, uint64_t key, uint64_t value) {
    uint64_t at = hash(key) & (CAPACITY - 1);
    for (;;) {
        uint64_t current = slots[at];
        if (current == 0) {
            slots[at] = key;
            values[at] = value;
            return 1;
        }
        if (current == key) return 0;
        at = (at + 1) & (CAPACITY - 1);
    }
}

/* The slot holding KEY, or CAPACITY when it is absent. */
static uint64_t find(uint64_t *slots, uint64_t key) {
    uint64_t at = hash(key) & (CAPACITY - 1);
    for (;;) {
        uint64_t current = slots[at];
        if (current == key) return at;
        if (current == 0) return CAPACITY;
        at = (at + 1) & (CAPACITY - 1);
    }
}

int main(void) {
    uint64_t *slots = calloc(CAPACITY, 8), *values = calloc(CAPACITY, 8);
    uint64_t state = 88172645463325252u, inserted = 0, found = 0, sum = 0;
    for (uint64_t i = 0; i < KEYS; i++) {
        state = xorshift(state);
        if (insert(slots, values, (state & 16777215) | 1, i)) inserted++;
    }
    for (uint64_t j = 0; j < LOOKUPS; j++) {
        state = xorshift(state);
        uint64_t at = find(slots, (state & 16777215) | 1);
        if (at != CAPACITY) {
            found++;
            sum = sum + values[at];
        }
    }
    printf("%llu\n%llu\n%llu\n", (unsigned long long)inserted, (unsigned long long)found, (unsigned long long)sum);
    return 0;
}
