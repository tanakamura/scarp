/* Reverse-complement (Computer Language Benchmarks Game), one thread, on fasta output made in memory instead of
   stdin: each sequence reverse-complemented, 60 per line. */
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

#define N 1000000
#define IM 139968
#define IA 3877
#define IC 29573
#define LINE 60

static const char alu[] =
    "GGCCGGGCGCGGTGGCTCACGCCTGTAATCCCAGCACTTTGG"
    "GAGGCCGAGGCGGGCGGATCACCTGAGGTCAGGAGTTCGAGA"
    "CCAGCCTGGCCAACATGGTGAAACCCCGTCTCTACTAAAAAT"
    "ACAAAAATTAGCCGGGCGTGGTGGCGCGCGCCTGTAATCCCA"
    "GCTACTCGGGAGGCTGAGGCAGGAGAATCGCTTGAACCCGGG"
    "AGGCGGAGGTTGCAGTGAGCCGAGATCGCGCCACTGCACTCC"
    "AGCCTGGGCGACAGAGCGAGACTCCGTCTCAAAAA";

static uint64_t last = 42;
static double gen_random(double max) {
    last = (last * IA + IC) % IM;
    return max * (double)last / (double)IM;
}

static int64_t text(uint8_t *out, int64_t at, const char *s) {
    int64_t n = (int64_t)strlen(s);
    memcpy(out + at, s, (size_t)n);
    return at + n;
}

static int64_t repeat_fasta(uint8_t *out, int64_t at, const char *s, int64_t n) {
    int64_t len = (int64_t)strlen(s), pos = 0, column = 0;
    for (int64_t i = 0; i < n; i++) {
        out[at++] = (uint8_t)s[pos];
        pos++;
        if (pos == len) pos = 0;
        column++;
        if (column == LINE || i == n - 1) { out[at++] = '\n'; column = 0; }
    }
    return at;
}

static int64_t random_fasta(uint8_t *out, int64_t at, const char *codes, const double *probability, int64_t count,
                            int64_t n) {
    double cumulative[16], sum = 0.0;
    for (int64_t i = 0; i < count; i++) { sum += probability[i]; cumulative[i] = sum; }
    int64_t column = 0;
    for (int64_t i = 0; i < n; i++) {
        double r = gen_random(1.0);
        int64_t k = 0;
        while (k < count - 1 && r >= cumulative[k]) k++;
        out[at++] = (uint8_t)codes[k];
        column++;
        if (column == LINE || i == n - 1) { out[at++] = '\n'; column = 0; }
    }
    return at;
}

static int64_t emit(uint8_t *out, int64_t at, const uint8_t *seq, int64_t n, const uint8_t *complement) {
    int64_t column = 0;
    for (int64_t i = n - 1; i >= 0; i--) {
        out[at++] = complement[seq[i]];
        column++;
        if (column == LINE || i == 0) { out[at++] = '\n'; column = 0; }
    }
    return at;
}

int main(void) {
    static const double iub[] = {0.27, 0.12, 0.12, 0.27, 0.02, 0.02, 0.02, 0.02,
                                 0.02, 0.02, 0.02, 0.02, 0.02, 0.02, 0.02};
    static const double homo[] = {0.3029549426680, 0.1979883004921, 0.1975473066391, 0.3015094502008};
    int64_t size = 12 * (int64_t)N + 4096;
    uint8_t *in = malloc((size_t)size), *seq = malloc((size_t)size), *out = malloc((size_t)size);
    int64_t len = text(in, 0, ">ONE Homo sapiens alu\n");
    len = repeat_fasta(in, len, alu, 2 * (int64_t)N);
    len = text(in, len, ">TWO IUB ambiguity codes\n");
    len = random_fasta(in, len, "acgtBDHKMNRSVWY", iub, 15, 3 * (int64_t)N);
    len = text(in, len, ">THREE Homo sapiens frequency\n");
    len = random_fasta(in, len, "acgt", homo, 4, 5 * (int64_t)N);

    uint8_t complement[256];
    for (int64_t i = 0; i < 256; i++) complement[i] = (uint8_t)i;
    const char *from = "ACBDGHKMNSRUTWVYacbdghkmnsrutwvy", *to = "TGVHCDMKNSYAAWBRTGVHCDMKNSYAAWBR";
    for (int64_t i = 0; from[i] != 0; i++) complement[(uint8_t)from[i]] = (uint8_t)to[i];

    int64_t at = 0, n = 0, i = 0;
    while (i < len) {
        int64_t end = i;
        while (in[end] != '\n') end++;
        if (in[i] == '>') {
            at = emit(out, at, seq, n, complement);
            n = 0;
            memcpy(out + at, in + i, (size_t)(end + 1 - i));
            at += end + 1 - i;
        } else {
            memcpy(seq + n, in + i, (size_t)(end - i));
            n += end - i;
        }
        i = end + 1;
    }
    at = emit(out, at, seq, n, complement);
    write(1, out, (size_t)at);
    free(in);
    free(seq);
    free(out);
    return 0;
}
