/* The C side of the tuple cases: a tuple passes as the struct of its elements. */
struct pair { long q, r; };
struct mixed { double x; long n; };
struct triple { long a, b, c; };

struct pair spec_divmod(long a, long b) { return (struct pair){a / b, a % b}; }
struct mixed spec_scale(struct mixed m) { m.x *= 2; m.n += 1; return m; }
long spec_sum(struct triple t) { return t.a + t.b + t.c; }
long spec_apply(struct pair (*f)(struct pair)) { struct pair p = f((struct pair){3, 4}); return p.q * 10 + p.r; }
