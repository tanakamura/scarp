/* The C side of tests/wasm/abi.scarp: clang's calling convention is the reference. */
#include <stdarg.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>

typedef struct { double v; } One;
typedef struct { One o; } Deep;
typedef struct { int32_t a; int64_t b; } Pair;
typedef struct { int64_t a; float b; uint16_t c[3]; uint8_t *d; } Big;
typedef struct { uint8_t c; } Byte;
typedef struct { _Alignas(64) uint64_t x; } Wide;
typedef struct { size_t len; const char *data; } Slice;
typedef struct { int32_t v[3]; } Three;
typedef union { uint32_t bits; float number; } Either;

static int checks;
#define CHECK(c) do { checks++; if (!(c)) { printf("FAIL %s:%d %s\n", __FILE__, __LINE__, #c); exit(1); } } while (0)

/* C called by SCARP. */
One c_one(One x) { x.v += 1; return x; }
Deep c_deep(int32_t n, Deep x) { x.o.v *= n; return x; }
Pair c_pair(Pair x, Pair y) { x.a -= y.a; x.b += y.b; return x; }
Big c_big(int8_t k, Big x, float f) { x.a += k; x.b *= f; x.c[2]++; x.d++; return x; }
Byte c_byte(Byte x) { x.c++; return x; }
Wide c_wide(Wide x) { CHECK((uintptr_t)&x % 64 == 0); x.x++; return x; }
size_t c_slice(Slice s) { size_t n = 0; for (size_t i = 0; i < s.len; i++) n = n * 10 + (size_t)(s.data[i] - '0'); return n; }
Three c_three(Three t) { int32_t v = t.v[0]; t.v[0] = t.v[2]; t.v[2] = v; return t; }
Either c_either(Either e) { e.bits ^= 0x80000000u; return e; }
size_t c_color(size_t c) { return c + 1; }
int8_t c_narrow(int8_t a, uint8_t b, int16_t c, uint16_t d, _Bool e) { return (int8_t)(a + b + c + d + e); }
_Bool c_is(int64_t x) { return x != 0; }
float c_mix(float a, double b, int64_t c, int32_t d) { return (float)(a + b + (double)c + d); }
int64_t c_apply(int64_t (*f)(int64_t, Pair), int64_t x, Pair p) { return f(x, p) + 1; }
int64_t (*c_choose(int which))(int64_t);
static int64_t twice(int64_t x) { return 2 * x; }
static int64_t minus(int64_t x) { return -x; }
int64_t (*c_choose(int which))(int64_t) { return which ? twice : minus; }
int64_t c_sum(const char *kinds, ...) {
    va_list a;
    va_start(a, kinds);
    int64_t n = 0;
    for (; *kinds; kinds++) {
        if (*kinds == 'i') n += va_arg(a, int32_t);
        else if (*kinds == 'u') n += va_arg(a, uint32_t);
        else if (*kinds == 'l') n += va_arg(a, int64_t);
        else if (*kinds == 'd') n += (int64_t)(va_arg(a, double) * 4);
        else if (*kinds == 'z') n += (int64_t)va_arg(a, size_t);
        else n += *va_arg(a, const int32_t *);
    }
    va_end(a);
    return n;
}

/* SCARP called by C. */
One s_one(One);
Deep s_deep(int32_t, Deep);
Pair s_pair(Pair, Pair);
Big s_big(int8_t, Big, float);
Byte s_byte(Byte);
Wide s_wide(Wide);
size_t s_slice(Slice);
Slice s_tail(Slice);
Three s_three(Three);
Either s_either(Either);
size_t s_color(size_t);
int8_t s_narrow(int8_t, uint8_t, int16_t, uint16_t, _Bool);
_Bool s_is(int64_t);
float s_mix(float, double, int64_t, int32_t);
int64_t (*s_choose(int))(int64_t);
int64_t s_apply(int64_t (*)(int64_t), int64_t);
void s_calls_c(void);
extern int64_t s_counter;
extern uint8_t s_table[16];

void c_check(_Bool ok, int32_t line) { checks++; if (!ok) { printf("FAIL abi.scarp:%d\n", line); exit(1); } }

int main(void) {
    uint8_t bytes[4] = {1, 2, 3, 4};
    One one = s_one((One){1.5});
    CHECK(one.v == 2.5);
    CHECK(s_deep(3, (Deep){{1.5}}).o.v == 4.5);
    Pair p = s_pair((Pair){1, 1ll << 40}, (Pair){5, 7});
    CHECK(p.a == -4 && p.b == (1ll << 40) + 7);
    Big given = {1ll << 50, 1.5f, {1, 2, 65535}, bytes};
    Big big = s_big(-1, given, 2.0f);
    CHECK(big.a == (1ll << 50) - 1 && big.b == 3.0f && big.c[0] == 1 && big.c[1] == 2 && big.c[2] == 0 && big.d == bytes + 1);
    CHECK(given.a == 1ll << 50 && given.c[2] == 65535);
    CHECK(s_byte((Byte){255}).c == 0);
    CHECK(s_wide((Wide){41}).x == 42);
    CHECK(s_slice((Slice){4, "1234"}) == 1234);
    Slice tail = s_tail((Slice){4, "1234"});
    CHECK(tail.len == 3 && tail.data[0] == '2');
    Three t = s_three((Three){{1, 2, 3}});
    CHECK(t.v[0] == 3 && t.v[1] == 2 && t.v[2] == 1);
    CHECK(s_either((Either){.number = 1.25f}).number == -1.25f);
    CHECK(s_color(0) == 1);
    CHECK(s_narrow(-100, 200, -30000, 60000, 1) == (int8_t)(-100 + 200 - 30000 + 60000 + 1));
    CHECK(s_is(1ll << 32) && !s_is(0));
    CHECK(s_mix(0.5f, 0.25, -3, 10) == 7.75f);
    CHECK(s_choose(1)(21) == 42 && s_choose(0)(21) == -21);
    CHECK(s_apply(twice, 20) == 41);
    s_counter += 5;
    CHECK(s_counter == 47);
    for (int i = 0; i < 16; i++) CHECK(s_table[i] == 0);
    s_calls_c();
    printf("abi: %d checks\n", checks);
    return 0;
}
