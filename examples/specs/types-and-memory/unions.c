/* The C side of the union cases: a union passes as the C union of the same fields. */
#include <stddef.h>
#include <stdint.h>
union number { double real; int64_t integer; };
union lanes { float single[4]; double dbl[2]; };
struct tagged { int32_t tag; union { int32_t integer; float real; } value; };
union block { uint8_t bytes[24]; uint64_t words[3]; };

union number spec_union_next(union number n) { n.integer += 1; return n; }
union lanes spec_union_lanes(union lanes l) { l.dbl[0] *= 2; l.dbl[1] += 1; return l; }
struct tagged spec_union_tagged(struct tagged t) { t.value.real *= 2; return t; }
union block spec_union_block(union block b) { b.words[2] = b.words[0] + b.words[1]; return b; }
size_t spec_union_layout(void) {
	return sizeof(union number) + 100 * sizeof(union lanes) + 10000 * sizeof(struct tagged)
		+ 1000000 * sizeof(union block) + 0 * offsetof(struct tagged, value);
}
