// Vectors to and from C, in registers and on the stack: many (vector_abi.scarp) calls c_many with its own arguments.
#include <immintrin.h>
#include <stdio.h>
#define PARAMETERS __m256 a, __m256 b, __m256 c, __m256 d, __m256 e, __m256 f, __m256 g, __m256 h, __m256 i, double x, __m256 j

__attribute__((noinline)) __m256 c_many(int n, PARAMETERS) {
    return _mm256_sub_ps(_mm256_mul_ps(i, _mm256_set1_ps(x * n)), _mm256_add_ps(a, _mm256_add_ps(h, j)));
}
__m256 many(int n, PARAMETERS);

int main(void) {
    __m256 v[10];
    for (int k = 0; k < 10; k++)
        v[k] = _mm256_add_ps(_mm256_set1_ps(k * 10), _mm256_setr_ps(0, 1, 2, 3, 4, 5, 6, 7));
    __m256 got = many(3, v[0], v[1], v[2], v[3], v[4], v[5], v[6], v[7], v[8], 0.5, v[9]);
    __m256 want = c_many(3, v[0], v[1], v[2], v[3], v[4], v[5], v[6], v[7], v[8], 0.5, v[9]);
    want = _mm256_sub_ps(_mm256_add_ps(want, v[8]), _mm256_mul_ps(v[9], v[9]));
    printf("%x\n", _mm256_movemask_ps(_mm256_cmp_ps(got, want, _CMP_EQ_OQ)));
}
