#include <stdint.h>
#include <stddef.h>
#include <math.h>
typedef uint8_t u8; typedef uint32_t u32; typedef uint64_t u64; typedef int64_t i64; typedef int32_t i32; typedef double f64;
static inline u64 next(u64 *s) { u64 x = *s; x ^= x << 13; x ^= x >> 7; x ^= x << 17; *s = x; return x; }
static i64 fib(i64 n) { if (n < 2) return n; return fib(n - 1) + fib(n - 2); }
u64 b_fib(u8 *m) { return (u64)fib(35); }
u64 b_sieve(u8 *m) { i64 n = 4000000; for (i64 i = 0; i < n; i++) m[i] = 1;
  for (i64 i = 2; i * i < n; i++) if (m[i]) for (i64 k = i * i; k < n; k += i) m[k] = 0;
  u64 count = 0; for (i64 i = 2; i < n; i++) count += m[i]; return count; }
u64 b_matmul(u8 *m) { i64 n = 240; f64 *a = (f64 *)m, *b = a + n * n, *c = b + n * n;
  for (i64 i = 0; i < n * n; i++) { a[i] = (f64)(i % 7) + 0.5; b[i] = (f64)(i % 11) - 3.0; c[i] = 0.0; }
  for (i64 i = 0; i < n; i++) for (i64 k = 0; k < n; k++) { f64 x = a[i * n + k]; for (i64 j = 0; j < n; j++) c[i * n + j] = c[i * n + j] + x * b[k * n + j]; }
  f64 s = 0; for (i64 i = 0; i < n * n; i++) s += c[i]; return (u64)(i64)s; }
u64 b_dot(u8 *m) { i64 n = 240; f64 *a = (f64 *)m, *b = a + n * n;
  for (i64 i = 0; i < n * n; i++) { a[i] = (f64)(i % 7) + 0.5; b[i] = (f64)(i % 11) - 3.0; }
  f64 t = 0; for (i64 i = 0; i < n; i++) for (i64 j = 0; j < n; j++) { f64 s = 0; for (i64 k = 0; k < n; k++) s += a[i * n + k] * b[k * n + j]; t += s; }
  return (u64)(i64)t; }
typedef struct { f64 x, y, z, vx, vy, vz, mass; } Body;
u64 b_nbody(u8 *m) { Body *b = (Body *)m;
  for (i64 i = 0; i < 5; i++) { f64 f = (f64)i; b[i] = (Body){f * 1.5, f * f * 0.3, 1.0 - f, 0.01 * f, 0.02, 0.0 - 0.01 * f, 1.0 / (f + 1.0)}; }
  for (i64 step = 0; step < 400000; step++) {
    for (i64 i = 0; i < 5; i++) { Body *p = b + i; for (i64 j = i + 1; j < 5; j++) { Body *q = b + j;
      f64 dx = p->x - q->x, dy = p->y - q->y, dz = p->z - q->z, d = dx * dx + dy * dy + dz * dz + 0.01, g = 0.0001 / (d * sqrt(d));
      p->vx = p->vx - dx * q->mass * g; p->vy = p->vy - dy * q->mass * g; p->vz = p->vz - dz * q->mass * g;
      q->vx = q->vx + dx * p->mass * g; q->vy = q->vy + dy * p->mass * g; q->vz = q->vz + dz * p->mass * g; } }
    for (i64 i = 0; i < 5; i++) { Body *p = b + i; p->x += 0.0001 * p->vx; p->y += 0.0001 * p->vy; p->z += 0.0001 * p->vz; } }
  return (u64)(i64)((b[0].x + b[1].y + b[2].z) * 1000000000.0); }
static void sort(i32 *a, i64 low, i64 high) {
  while (low < high) { i32 pivot = a[(low + high) / 2]; i64 i = low, j = high;
    while (i <= j) { while (a[i] < pivot) i++; while (a[j] > pivot) j--; if (i <= j) { i32 t = a[i]; a[i] = a[j]; a[j] = t; i++; j--; } }
    if (j - low < high - i) { sort(a, low, j); low = i; } else { sort(a, i, high); high = j; } } }
u64 b_qsort(u8 *m) { i32 *a = (i32 *)m; u64 seed = 88172645463325252u; for (i64 i = 0; i < 500000; i++) a[i] = (i32)(next(&seed) >> 34);
  sort(a, 0, 499999); u64 h = 0; for (i64 i = 0; i < 500000; i++) h = h * 31 + (u64)a[i]; return h; }
u64 b_hash(u8 *m) { u64 *keys = (u64 *)m, *vals = keys + 65536; for (i64 i = 0; i < 65536; i++) { keys[i] = 0; vals[i] = 0; }
  u64 seed = 88172645463325252u, sum = 0;
  for (i64 i = 0; i < 4000000; i++) { u64 key = ((next(&seed) >> 20) & 32767) + 1, at = (key * 11400714819323198485u) >> 48;
    while (keys[at] != key && keys[at] != 0) at = (at + 1) & 65535;
    keys[at] = key; vals[at] = vals[at] + 1; sum += vals[at]; } return sum; }
u64 b_crc(u8 *m) { u32 *table = (u32 *)(m + 4194304);
  for (i64 i = 0; i < 256; i++) { u32 c = (u32)i; for (i64 k = 0; k < 8; k++) { if (c & 1) c = 0xedb88320u ^ (c >> 1); else c = c >> 1; } table[i] = c; }
  for (i64 i = 0; i < 4194304; i++) m[i] = (u8)((i * 7) >> 3);
  u32 r = 0xffffffffu; for (i64 i = 0; i < 4194304; i++) r = table[(r ^ m[i]) & 255] ^ (r >> 8); return r; }
static inline u32 rotr(u32 x, u32 n) { return x >> n | x << (32 - n); }
u64 b_sha(u8 *m) { u32 *k = (u32 *)m, *w = k + 64, *h = w + 64;
  for (i64 i = 0; i < 64; i++) k[i] = (u32)((((u64)i + 1) * 11400714819323198485u) >> 32);
  for (i64 i = 0; i < 8; i++) h[i] = (u32)(i * 7919);
  for (u32 block = 0; block < 60000; block++) {
    i64 i; for (i = 0; i < 16; i++) w[i] = block * 31 + (u32)i;
    for (; i < 64; i++) { u32 p = w[i - 15], q = w[i - 2]; u32 s0 = rotr(p, 7) ^ rotr(p, 18) ^ (p >> 3), s1 = rotr(q, 17) ^ rotr(q, 19) ^ (q >> 10); w[i] = w[i - 16] + s0 + w[i - 7] + s1; }
    u32 a = h[0], b = h[1], c = h[2], d = h[3], e = h[4], f = h[5], g = h[6], z = h[7];
    for (i = 0; i < 64; i++) { u32 s1 = rotr(e, 6) ^ rotr(e, 11) ^ rotr(e, 25), ch = (e & f) ^ (~e & g), t1 = z + s1 + ch + k[i] + w[i];
      u32 s0 = rotr(a, 2) ^ rotr(a, 13) ^ rotr(a, 22), maj = (a & b) ^ (a & c) ^ (b & c); z = g; g = f; f = e; e = d + t1; d = c; c = b; b = a; a = t1 + s0 + maj; }
    h[0] += a; h[1] += b; h[2] += c; h[3] += d; h[4] += e; h[5] += f; h[6] += g; h[7] += z; }
  return (u64)h[0] << 32 | h[7]; }
u64 b_lexer(u8 *m) { static const char text[] = "{\"name\": \"value one\", \"list\": [1, 23, 456.5, -7], \"flag\": true, \"none\": null}\n";
  i64 n = 0; while (n < 4000000) for (i64 i = 0; i < (i64)sizeof text - 1; i++) m[n++] = (u8)text[i];
  u64 strings = 0, numbers = 0, words = 0, marks = 0, value = 0; i64 i = 0;
  while (i < n) { u8 c = m[i];
    if (c == ' ' || c == '\n') i++;
    else if (c == '"') { i++; while (m[i] != '"') { if (m[i] == '\\') i++; i++; } i++; strings++; }
    else if ((c >= '0' && c <= '9') || c == '-') { i++; while ((m[i] >= '0' && m[i] <= '9') || m[i] == '.') { value = value * 10 + m[i]; i++; } numbers++; }
    else if (c >= 'a' && c <= 'z') { while (m[i] >= 'a' && m[i] <= 'z') i++; words++; }
    else { marks++; i++; } }
  return strings * 1000003 + numbers * 10007 + words * 101 + marks + value; }
typedef struct Node { struct Node *left, *right; u64 key; } Node;
static u64 depth_sum(Node *n, u64 depth) { if (!n) return 0; return depth + depth_sum(n->left, depth + 1) + depth_sum(n->right, depth + 1); }
u64 b_tree(u8 *m) { Node *nodes = (Node *)m, *tree = 0; u64 seed = 88172645463325252u;
  for (i64 i = 0; i < 60000; i++) { Node *n = nodes + i; n->key = next(&seed); n->left = 0; n->right = 0; Node **at = &tree;
    while (*at) { if (n->key < (*at)->key) at = &(*at)->left; else at = &(*at)->right; } *at = n; }
  u64 s = 0; for (i64 i = 0; i < 10; i++) s += depth_sum(tree, (u64)i + 1); return s; }
u64 b_mandel(u8 *m) { u64 total = 0; for (i64 y = 0; y < 200; y++) for (i64 x = 0; x < 200; x++) { f64 cr = (f64)x * 0.015 - 2.0, ci = (f64)y * 0.015 - 1.5, zr = 0, zi = 0; u64 k = 0;
    while (k < 1000 && zr * zr + zi * zi < 4.0) { f64 t = zr * zr - zi * zi + cr; zi = 2.0 * zr * zi + ci; zr = t; k++; } total += k; } return total; }
u64 b_sum(u8 *m) { i32 *a = (i32 *)m; for (i64 i = 0; i < 100000; i++) a[i] = (i32)(i * 3 - 1000);
  i64 s = 0; for (i64 turn = 0; turn < 300; turn++) for (i64 i = 0; i < 100000; i++) s += a[i] ^ turn; return (u64)s; }
u64 b_collatz(u8 *m) { u64 best = 0; for (u64 i = 1; i < 300000; i++) { u64 n = i, steps = 0; while (n != 1) { if (n % 2 == 0) n = n / 2; else n = 3 * n + 1; steps++; } if (steps > best) best = steps; } return best; }
u64 b_modpow(u8 *m) { u64 sum = 0; for (u64 i = 1; i < 100000; i++) { u64 base = i, e = 1000003, r = 1, p = 2147483647 - (i & 1023); while (e > 0) { if (e & 1) r = r * base % p; base = base * base % p; e >>= 1; } sum += r; } return sum; }
typedef enum { PUSH, ADD, SUB, MUL, DUP, SWAP, LOOP, END } OpName; typedef u64 Op;
u64 b_vm(u8 *m) { Op *code = (Op *)m; u64 *stack = (u64 *)(m + 4096); static const u8 given[] = {DUP, PUSH, ADD, SWAP, PUSH, MUL, SWAP, SUB, DUP, ADD, LOOP, END};
  for (int i = 0; i < 12; i++) code[i] = given[i];
  u64 left = 4000000; i64 pc = 0, sp = 1; stack[0] = 12345;
  for (;;) { Op op = code[pc]; pc++; switch (op) {
    case PUSH: stack[sp] = (u64)pc; sp++; break;
    case ADD: sp--; stack[sp - 1] += stack[sp]; break;
    case SUB: sp--; stack[sp - 1] -= stack[sp]; break;
    case MUL: sp--; stack[sp - 1] *= stack[sp]; break;
    case DUP: stack[sp] = stack[sp - 1]; sp++; break;
    case SWAP: { u64 t = stack[sp - 1]; stack[sp - 1] = stack[sp - 2]; stack[sp - 2] = t; break; }
    case LOOP: left--; if (left) pc = 0; break;
    case END: return stack[sp - 1]; } } }
u64 b_edit(u8 *m) { i64 n = 3000; u8 *a = m, *b = m + 4096; u32 *row = (u32 *)(m + 8192); u64 seed = 88172645463325252u;
  for (i64 i = 0; i < n; i++) { a[i] = (next(&seed) >> 20) & 3; b[i] = (next(&seed) >> 20) & 3; }
  for (i64 i = 0; i <= n; i++) row[i] = (u32)i;
  for (i64 i = 0; i < n; i++) { u32 before = row[0]; row[0] = (u32)(i + 1);
    for (i64 j = 0; j < n; j++) { u32 up = row[j + 1], best = before; if (a[i] != b[j]) { if (up < best) best = up; if (row[j] < best) best = row[j]; best++; } row[j + 1] = best; before = up; } }
  return row[n]; }
