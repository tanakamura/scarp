#include <stdint.h>
#include <stddef.h>
#include <string.h>
typedef uint8_t u8; typedef uint16_t u16; typedef uint32_t u32; typedef uint64_t u64; typedef int64_t i64; typedef int32_t i32; typedef double f64; typedef float f32;
static inline u64 next(u64 *s) { u64 x = *s; x ^= x << 13; x ^= x >> 7; x ^= x << 17; *s = x; return x; }
/* list: a linked list in random order: waits for memory */
typedef struct Item { struct Item *next; u64 value; u64 pad[6]; } Item;
u64 b_list(u8 *m) { Item *a = (Item *)m; u32 *order = (u32 *)(m + 8388608); i64 n = 100000; u64 seed = 88172645463325252u;
  for (i64 i = 0; i < n; i++) order[i] = (u32)i;
  for (i64 i = n - 1; i > 0; i--) { i64 j = (i64)(next(&seed) % ((u64)i + 1)); u32 t = order[i]; order[i] = order[j]; order[j] = t; }
  for (i64 i = 0; i < n; i++) { Item *p = a + order[i]; p->value = (u64)i; p->next = i + 1 < n ? a + order[i + 1] : 0; }
  u64 s = 0; for (i64 turn = 0; turn < 10; turn++) for (Item *p = a + order[0]; p; p = p->next) s = s * 3 + p->value; return s; }
/* virtual: calls through a table of functions */
typedef struct Shape Shape; struct Shape { u64 (*area)(Shape *); u64 a, b; };
static u64 square(Shape *s) { return s->a * s->a; }
static u64 rect(Shape *s) { return s->a * s->b; }
static u64 frame(Shape *s) { return s->a * s->b - (s->a - 1) * (s->b - 1); }
static u64 grow(Shape *s) { s->a = (s->a + 1) & 63; return s->a + s->b; }
u64 b_virtual(u8 *m) { Shape *a = (Shape *)m; u64 seed = 88172645463325252u;
  for (i64 i = 0; i < 1024; i++) { u64 x = next(&seed); Shape *s = a + i; s->a = (x >> 8 & 63) + 1; s->b = (x >> 20 & 63) + 1; u64 k = x >> 40 & 3; s->area = k == 0 ? square : k == 1 ? rect : k == 2 ? frame : grow; }
  u64 sum = 0; for (i64 turn = 0; turn < 3000; turn++) for (i64 i = 0; i < 1024; i++) { Shape *s = a + i; sum += s->area(s); } return sum; }
/* rays: small records passed and returned by value */
typedef struct { f64 x, y, z; } V3;
static V3 add(V3 a, V3 b) { return (V3){a.x + b.x, a.y + b.y, a.z + b.z}; }
static V3 mul(V3 a, f64 k) { return (V3){a.x * k, a.y * k, a.z * k}; }
static f64 dot(V3 a, V3 b) { return a.x * b.x + a.y * b.y + a.z * b.z; }
static f64 hit(V3 from, V3 way, V3 center, f64 r) { V3 o = add(from, mul(center, -1.0)); f64 b = dot(o, way), c = dot(o, o) - r * r, d = b * b - c * dot(way, way); if (d < 0.0) return -1.0; return d; }
u64 b_rays(u8 *m) { V3 *c = (V3 *)m; for (i64 i = 0; i < 16; i++) c[i] = (V3){(f64)(i % 4) - 1.5, (f64)(i / 4) - 1.5, 5.0 + (f64)i * 0.25};
  u64 hits = 0; f64 sum = 0; for (i64 y = 0; y < 256; y++) for (i64 x = 0; x < 256; x++) { V3 way = {(f64)x / 128.0 - 1.0, (f64)y / 128.0 - 1.0, 1.0};
    for (i64 i = 0; i < 16; i++) { f64 d = hit((V3){0.0, 0.0, 0.0}, way, c[i], 0.6); if (d >= 0.0) { hits++; sum += d; } } } return hits * 1000003 + (u64)(i64)(sum * 1000.0); }
/* blend: bytes, computed in more bits and cut again */
u64 b_blend(u8 *m) { u8 *a = m, *b = m + 1048576, *c = m + 2097152; i64 n = 1000000; for (i64 i = 0; i < n; i++) { a[i] = (u8)(i * 7); b[i] = (u8)(i * 13 >> 2); }
  for (i64 turn = 0; turn < 8; turn++) for (i64 i = 0; i < n; i++) { u32 alpha = (u32)(i + turn) & 255; u32 x = a[i] * alpha + b[i] * (255 - alpha) + 128; x = (x + (x >> 8)) >> 8; c[i] = (u8)x; a[i] = (u8)(x + a[i]); }
  u64 h = 0; for (i64 i = 0; i < n; i++) h = h * 31 + c[i]; return h; }
/* lz: finds repeated bytes and copies them back */
u64 b_lz(u8 *m) { u8 *in = m, *out = m + 1048576, *back = m + 4194304; i32 *head = (i32 *)(m + 8388608); i64 n = 700000; u64 seed = 88172645463325252u;
  for (i64 i = 0; i < 32; i++) in[i] = (u8)i;
  for (i64 i = 32; i < n;) { u64 r = next(&seed); i64 len = (i64)(r >> 8 & 15) + 1, far = (i64)(r >> 16 & 1023) + 1; if (far > i) far = i; if ((r & 3) == 0) { in[i++] = (u8)(r >> 32); continue; } while (len > 0 && i < n) { in[i] = in[i - far]; i++; len--; } }
  for (i64 i = 0; i < 16384; i++) head[i] = -1;
  i64 at = 0, i = 0; while (i + 4 <= n) { u32 four = (u32)in[i] | (u32)in[i + 1] << 8 | (u32)in[i + 2] << 16 | (u32)in[i + 3] << 24; u32 h = four * 2654435761u >> 18; i64 from = head[h]; head[h] = (i32)i; i64 len = 0;
    if (from >= 0 && i - from < 65536) while (len < 130 && i + len < n && in[from + len] == in[i + len]) len++;
    if (len >= 4) { i64 far = i - from; out[at++] = (u8)(128 + len - 4); out[at++] = (u8)far; out[at++] = (u8)(far >> 8); i += len; }
    else { out[at++] = in[i] & 127; out[at - 1] = 0; out[at++] = in[i]; i++; } }
  while (i < n) { out[at++] = 0; out[at++] = in[i++]; }
  i64 to = 0; for (i64 k = 0; k < at;) { u8 c = out[k]; if (c == 0) { back[to++] = out[k + 1]; k += 2; } else { i64 len = c - 128 + 4, far = (i64)out[k + 1] | (i64)out[k + 2] << 8; k += 3; while (len > 0) { back[to] = back[to - far]; to++; len--; } } }
  u64 bad = 0; for (i64 k = 0; k < n; k++) if (back[k] != in[k]) bad++; return (u64)at * 1000 + bad; }
/* queens: recursion over sets of bits */
static u64 place(u32 all, u32 columns, u32 left, u32 right) { if (columns == all) return 1; u64 n = 0; u32 open = all & ~(columns | left | right);
  while (open) { u32 bit = open & (0u - open); open ^= bit; n += place(all, columns | bit, (left | bit) << 1, (right | bit) >> 1); } return n; }
u64 b_queens(u8 *m) { return place(4095, 0, 0, 0); }
/* route: the shortest ways over a grid, with a heap */
u64 b_route(u8 *m) { i64 w = 256; u32 *cost = (u32 *)m, *dist = cost + 65536; u64 *heap = (u64 *)(m + 1048576); u64 seed = 88172645463325252u;
  for (i64 i = 0; i < w * w; i++) { cost[i] = (u32)(next(&seed) >> 30 & 15) + 1; dist[i] = 0xffffffffu; }
  i64 n = 1; heap[0] = 0; dist[0] = 0; u64 pops = 0;
  while (n > 0) { u64 top = heap[0]; n--; u64 last = heap[n]; i64 i = 0; for (;;) { i64 c = i * 2 + 1; if (c >= n) break; if (c + 1 < n && heap[c + 1] < heap[c]) c++; if (heap[c] >= last) break; heap[i] = heap[c]; i = c; } heap[i] = last;
    pops++; i64 at = (i64)(top & 0xffffffffu); u32 d = (u32)(top >> 32); if (d > dist[at]) continue; i64 x = at % w, y = at / w;
    for (i64 k = 0; k < 4; k++) { i64 nx = x, ny = y; if (k == 0) nx--; else if (k == 1) nx++; else if (k == 2) ny--; else ny++; if (nx < 0 || ny < 0 || nx >= w || ny >= w) continue;
      i64 to = ny * w + nx; u32 e = d + cost[to]; if (e < dist[to]) { dist[to] = e; u64 key = (u64)e << 32 | (u64)to; i64 j = n++; while (j > 0 && heap[(j - 1) / 2] > key) { heap[j] = heap[(j - 1) / 2]; j = (j - 1) / 2; } heap[j] = key; } } }
  u64 h = pops; for (i64 i = 0; i < w * w; i++) h = h * 31 + dist[i]; return h; }
/* fft: many floating-point values at once, at growing strides */
u64 b_fft(u8 *m) { i64 n = 65536; f64 *re = (f64 *)m, *im = re + n, *cs = im + n, *sn = cs + n; cs[0] = 1.0; sn[0] = 0.0; f64 c1 = 0.9999999954045510, s1 = 0.0000958737990959773;
  for (i64 i = 1; i < n / 2; i++) { cs[i] = cs[i - 1] * c1 - sn[i - 1] * s1; sn[i] = sn[i - 1] * c1 + cs[i - 1] * s1; }
  for (i64 i = 0; i < n; i++) { re[i] = (f64)(i * 37 % 101) - 50.0; im[i] = 0.0; }
  for (i64 i = 1, j = 0; i < n; i++) { i64 bit = n >> 1; while (j & bit) { j ^= bit; bit >>= 1; } j ^= bit; if (i < j) { f64 t = re[i]; re[i] = re[j]; re[j] = t; t = im[i]; im[i] = im[j]; im[j] = t; } }
  for (i64 len = 2; len <= n; len *= 2) { i64 half = len / 2, step = n / len; for (i64 i = 0; i < n; i += len) for (i64 k = 0; k < half; k++) {
    f64 c = cs[k * step], s = sn[k * step], xr = re[i + k + half], xi = im[i + k + half]; f64 tr = xr * c + xi * s, ti = xi * c - xr * s, ur = re[i + k], ui = im[i + k];
    re[i + k] = ur + tr; im[i + k] = ui + ti; re[i + k + half] = ur - tr; im[i + k + half] = ui - ti; } }
  f64 e = 0; for (i64 i = 0; i < n; i++) e += re[i] * re[i] + im[i] * im[i]; return (u64)(i64)(e / 1000.0); }
/* bignum: long numbers in digits of 32 bits, with carries */
u64 b_bignum(u8 *m) { u32 *a = (u32 *)m; a[0] = 1; for (i64 i = 1; i < 4096; i++) a[i] = 0; i64 n = 1;
  for (u64 k = 2; k <= 2500; k++) { u64 carry = 0; for (i64 i = 0; i < n; i++) { u64 t = (u64)a[i] * k + carry; a[i] = (u32)t; carry = t >> 32; } if (carry) a[n++] = (u32)carry; }
  u64 h = 0; for (i64 i = 0; i < n; i++) h = h * 31 + a[i];
  for (i64 turn = 0; turn < 400; turn++) { u64 rest = 0; for (i64 i = n - 1; i >= 0; i--) { u64 t = rest << 32 | a[i]; a[i] = (u32)(t / 1000000007); rest = t % 1000000007; } h = h * 31 + rest; } return h; }
/* utf8: a table of states over bytes */
u64 b_utf8(u8 *m) { u8 *kind = m, *step = m + 256, *text = m + 4096; i64 n = 3000000;
  for (i64 i = 0; i < 256; i++) kind[i] = i < 128 ? 0 : i < 192 ? 1 : i < 224 ? 2 : i < 240 ? 3 : i < 248 ? 4 : 5;
  for (i64 i = 0; i < 64; i++) step[i] = 5; step[0] = 0; step[2] = 1; step[3] = 2; step[4] = 3; step[8 + 1] = 0; step[16 + 1] = 1; step[24 + 1] = 2;
  static const u8 word[10] = {65, 195, 169, 66, 230, 188, 162, 240, 159, 152}; for (i64 i = 0; i < n; i++) text[i] = i % 11 == 10 ? 128 : word[i % 11];
  u64 state = 0, code = 0, h = 0, chars = 0; for (i64 i = 0; i < n; i++) { u8 c = text[i]; u64 k = kind[c]; if (state == 0) code = c & (255 >> k); else code = code << 6 | (c & 63); state = step[state * 8 + k]; if (state == 0) { h += code; chars++; } }
  return h * 31 + chars + state; }
/* digits: numbers to text and back */
u64 b_digits(u8 *m) { u64 seed = 88172645463325252u, h = 0; for (i64 i = 0; i < 200000; i++) { u64 x = next(&seed) >> (i & 63); u8 b[24]; i64 n = 0; do { b[n++] = (u8)(48 + x % 10); x /= 10; } while (x);
    for (i64 k = 0; k < n; k++) m[k] = b[n - 1 - k]; m[n] = 0; u64 y = 0; for (u8 *p = m; *p; p++) y = y * 10 + (*p - 48); h = h * 31 + y + (u64)n; } return h; }
/* keccak: more values at once than there are registers */
static inline u64 rol(u64 x, u64 n) { return x << n | x >> (64 - n); }
u64 b_keccak(u8 *m) { u64 *a = (u64 *)m; for (i64 i = 0; i < 25; i++) a[i] = (u64)i * 11400714819323198485u;
  u64 a0 = a[0], a1 = a[1], a2 = a[2], a3 = a[3], a4 = a[4], a5 = a[5], a6 = a[6], a7 = a[7], a8 = a[8], a9 = a[9], b0 = a[10], b1 = a[11], b2 = a[12], b3 = a[13], b4 = a[14], b5 = a[15], b6 = a[16], b7 = a[17], b8 = a[18], b9 = a[19], c0 = a[20], c1 = a[21], c2 = a[22], c3 = a[23], c4 = a[24];
  for (u64 round = 0; round < 400000; round++) {
    u64 p0 = a0 ^ a5 ^ b0 ^ b5 ^ c0, p1 = a1 ^ a6 ^ b1 ^ b6 ^ c1, p2 = a2 ^ a7 ^ b2 ^ b7 ^ c2, p3 = a3 ^ a8 ^ b3 ^ b8 ^ c3, p4 = a4 ^ a9 ^ b4 ^ b9 ^ c4;
    u64 d0 = p4 ^ rol(p1, 1), d1 = p0 ^ rol(p2, 1), d2 = p1 ^ rol(p3, 1), d3 = p2 ^ rol(p4, 1), d4 = p3 ^ rol(p0, 1);
    u64 q0 = a0 ^ d0, q1 = rol(a6 ^ d1, 44), q2 = rol(b2 ^ d2, 43), q3 = rol(b8 ^ d3, 21), q4 = rol(c4 ^ d4, 14);
    u64 q5 = rol(a3 ^ d3, 28), q6 = rol(a9 ^ d4, 20), q7 = rol(b0 ^ d0, 3), q8 = rol(b6 ^ d1, 45), q9 = rol(c2 ^ d2, 61);
    u64 r0 = rol(a1 ^ d1, 1), r1 = rol(a7 ^ d2, 6), r2 = rol(b3 ^ d3, 25), r3 = rol(b9 ^ d4, 8), r4 = rol(c0 ^ d0, 18);
    u64 r5 = rol(a4 ^ d4, 27), r6 = rol(a5 ^ d0, 36), r7 = rol(b1 ^ d1, 10), r8 = rol(b7 ^ d2, 15), r9 = rol(c3 ^ d3, 56);
    u64 s0 = rol(a2 ^ d2, 62), s1 = rol(a8 ^ d3, 55), s2 = rol(b4 ^ d4, 39), s3 = rol(b5 ^ d0, 41), s4 = rol(c1 ^ d1, 2);
    a0 = q0 ^ (~q1 & q2) ^ round; a1 = q1 ^ (~q2 & q3); a2 = q2 ^ (~q3 & q4); a3 = q3 ^ (~q4 & q0); a4 = q4 ^ (~q0 & q1);
    a5 = q5 ^ (~q6 & q7); a6 = q6 ^ (~q7 & q8); a7 = q7 ^ (~q8 & q9); a8 = q8 ^ (~q9 & q5); a9 = q9 ^ (~q5 & q6);
    b0 = r0 ^ (~r1 & r2); b1 = r1 ^ (~r2 & r3); b2 = r2 ^ (~r3 & r4); b3 = r3 ^ (~r4 & r0); b4 = r4 ^ (~r0 & r1);
    b5 = r5 ^ (~r6 & r7); b6 = r6 ^ (~r7 & r8); b7 = r7 ^ (~r8 & r9); b8 = r8 ^ (~r9 & r5); b9 = r9 ^ (~r5 & r6);
    c0 = s0 ^ (~s1 & s2); c1 = s1 ^ (~s2 & s3); c2 = s2 ^ (~s3 & s4); c3 = s3 ^ (~s4 & s0); c4 = s4 ^ (~s0 & s1); }
  return a0 ^ a6 ^ b2 ^ b8 ^ c4 ^ a3 ^ b5; }
/* gcd: division by what is not known before */
u64 b_gcd(u8 *m) { u64 s = 0; for (u64 i = 1; i < 700; i++) for (u64 j = 1; j < 700; j++) { u64 a = i * 1009 + 7, b = j * 2003 + 11; while (b) { u64 t = a % b; a = b; b = t; } s += a; } return s; }
/* records: whole records moved about */
typedef struct { u64 key; u32 a, b; f64 c, d; u8 name[24]; } Rec;
u64 b_records(u8 *m) { Rec *r = (Rec *)m; i64 n = 5000; u64 h = 0, seed = 88172645463325252u;
  for (i64 i = 0; i < n; i++) { Rec x; memset(&x, 0, sizeof x); x.key = next(&seed) >> 40; x.a = (u32)i; x.b = (u32)(i * 3); x.c = (f64)i; x.d = 0.5; x.name[i % 24] = 1; r[i] = x; }
  for (i64 i = 1; i < n; i++) { Rec x = r[i]; i64 j = i; while (j > 0 && r[j - 1].key > x.key) { r[j] = r[j - 1]; j--; } r[j] = x; }
  for (i64 i = 0; i < n; i++) h = h * 31 + r[i].key + r[i].b + r[i].name[3]; return h; }
/* life: a cell and the eight around it */
u64 b_life(u8 *m) { i64 w = 512; u8 *a = m, *b = m + 262144; u64 seed = 88172645463325252u; for (i64 i = 0; i < w * w; i++) { a[i] = (u8)(next(&seed) >> 30 & 1); b[i] = 0; }
  for (i64 turn = 0; turn < 10; turn++) { for (i64 y = 1; y < w - 1; y++) for (i64 x = 1; x < w - 1; x++) { u8 *p = a + y * w + x; u32 n = p[-w - 1] + p[-w] + p[-w + 1] + p[-1] + p[1] + p[w - 1] + p[w] + p[w + 1]; b[y * w + x] = n == 3 || (n == 2 && *p != 0); } u8 *t = a; a = b; b = t; }
  u64 s = 0; for (i64 i = 0; i < w * w; i++) s = s * 31 + a[i]; return s; }
/* tak: calls of three arguments that call again */
static i64 tak(i64 x, i64 y, i64 z) { if (y >= x) return z; return tak(tak(x - 1, y, z), tak(y - 1, z, x), tak(z - 1, x, y)); }
u64 b_tak(u8 *m) { return (u64)tak(22, 14, 6); }
/* stencil: single precision over a plane */
u64 b_stencil(u8 *m) { i64 w = 512; f32 *a = (f32 *)m, *b = a + w * w; for (i64 i = 0; i < w * w; i++) { a[i] = (f32)(i * 7 % 97); b[i] = a[i]; }
  for (i64 turn = 0; turn < 12; turn++) { for (i64 y = 1; y < w - 1; y++) for (i64 x = 1; x < w - 1; x++) { i64 i = y * w + x; b[i] = a[i] * 0.5f + (a[i - 1] + a[i + 1] + a[i - w] + a[i + w]) * 0.125f; } f32 *t = a; a = b; b = t; }
  f32 s = 0; for (i64 i = 0; i < w * w; i++) s += a[i]; return (u64)(i64)s; }
