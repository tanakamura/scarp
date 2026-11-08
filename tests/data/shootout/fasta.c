/* Fasta (Computer Language Benchmarks Game): the ALU repeat and two weighted random sequences, 60 per line. */
#include <stdint.h>
#include <string.h>
#include <unistd.h>

#define N 1000000
#define IM 139968
#define IA 3877
#define IC 29573
#define LINE 60
#define BUFFER (1 << 20)

static const char alu[] =
    "GGCCGGGCGCGGTGGCTCACGCCTGTAATCCCAGCACTTTGG"
    "GAGGCCGAGGCGGGCGGATCACCTGAGGTCAGGAGTTCGAGA"
    "CCAGCCTGGCCAACATGGTGAAACCCCGTCTCTACTAAAAAT"
    "ACAAAAATTAGCCGGGCGTGGTGGCGCGCGCCTGTAATCCCA"
    "GCTACTCGGGAGGCTGAGGCAGGAGAATCGCTTGAACCCGGG"
    "AGGCGGAGGTTGCAGTGAGCCGAGATCGCGCCACTGCACTCC"
    "AGCCTGGGCGACAGAGCGAGACTCCGTCTCAAAAA";

static char out[BUFFER];
static int64_t used = 0;

static void flush(void) { write(1, out, (size_t)used); used = 0; }

static void put(const char *data, int64_t n) {
    if (used + n > BUFFER) flush();
    memcpy(out + used, data, (size_t)n);
    used += n;
}

static uint64_t last = 42;

static double gen_random(double max) {
    last = (last * IA + IC) % IM;
    return max * (double)last / (double)IM;
}

static void repeat_fasta(const char *s, int64_t n) {
    int64_t len = (int64_t)strlen(s), pos = 0;
    char line[LINE + 1];
    while (n > 0) {
        int64_t m = n < LINE ? n : LINE;
        for (int64_t i = 0; i < m; i++) {
            line[i] = s[pos];
            pos++;
            if (pos == len) pos = 0;
        }
        line[m] = '\n';
        put(line, m + 1);
        n -= m;
    }
}

static void random_fasta(const char *codes, const double *probability, int64_t count, int64_t n) {
    double cumulative[16];
    double sum = 0.0;
    for (int64_t i = 0; i < count; i++) { sum += probability[i]; cumulative[i] = sum; }
    char line[LINE + 1];
    while (n > 0) {
        int64_t m = n < LINE ? n : LINE;
        for (int64_t i = 0; i < m; i++) {
            double r = gen_random(1.0);
            int64_t k = 0;
            while (k < count - 1 && r >= cumulative[k]) k++;
            line[i] = codes[k];
        }
        line[m] = '\n';
        put(line, m + 1);
        n -= m;
    }
}

int main(void) {
    static const double iub[] = {0.27, 0.12, 0.12, 0.27, 0.02, 0.02, 0.02, 0.02,
                                 0.02, 0.02, 0.02, 0.02, 0.02, 0.02, 0.02};
    static const double homo[] = {0.3029549426680, 0.1979883004921, 0.1975473066391, 0.3015094502008};
    const char header1[] = ">ONE Homo sapiens alu\n";
    put(header1, (int64_t)strlen(header1));
    repeat_fasta(alu, 2 * (int64_t)N);
    const char header2[] = ">TWO IUB ambiguity codes\n";
    put(header2, (int64_t)strlen(header2));
    random_fasta("acgtBDHKMNRSVWY", iub, 15, 3 * (int64_t)N);
    const char header3[] = ">THREE Homo sapiens frequency\n";
    put(header3, (int64_t)strlen(header3));
    random_fasta("acgt", homo, 4, 5 * (int64_t)N);
    flush();
    return 0;
}
