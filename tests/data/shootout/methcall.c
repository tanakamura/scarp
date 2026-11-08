/* Methcall (Great Computer Language Shootout): calls through a function pointer in the object, two kinds of object
   taken in turn so that the call stays indirect. */
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>

#define N 50000000

typedef struct Toggle {
    bool state;
    bool (*activate)(struct Toggle *);
} Toggle;

typedef struct NthToggle {
    Toggle base;
    int64_t count;
    int64_t max;
} NthToggle;

static bool toggle_activate(Toggle *t) {
    t->state = !t->state;
    return t->state;
}

static bool nth_activate(Toggle *t) {
    NthToggle *n = (NthToggle *)t;
    n->count++;
    if (n->count >= n->max) {
        t->state = !t->state;
        n->count = 0;
    }
    return t->state;
}

int main(void) {
    Toggle toggle = {true, toggle_activate};
    NthToggle nth = {{true, nth_activate}, 0, 3};
    Toggle *objects[2] = {&toggle, &nth.base};
    int64_t trues = 0;
    for (int64_t i = 0; i < N; i++) {
        Toggle *t = objects[i & 1];
        if (t->activate(t)) trues++;
    }
    printf("%lld %d %d\n", (long long)trues, toggle.state, nth.base.state);
    return 0;
}
