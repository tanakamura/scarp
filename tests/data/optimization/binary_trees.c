/* Binary trees with malloc/free; the same algorithm as binary_trees.scarp. */
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>

typedef struct Node { struct Node *left, *right; } Node;
#define MAX_DEPTH 17u
#define MIN_DEPTH 4u

static Node *build(uint64_t depth) {
    Node *node = malloc(sizeof(Node));
    if (depth == 0) {
        node->left = NULL;
        node->right = NULL;
    } else {
        node->left = build(depth - 1);
        node->right = build(depth - 1);
    }
    return node;
}

/* Count the nodes under NODE; RELEASE frees them on the way out. */
static uint64_t check(Node *node, int release) {
    uint64_t count = 1;
    Node *left = node->left;
    if (left != NULL) count = count + (check(left, release) + check(node->right, release));
    if (release) free(node);
    return count;
}

int main(void) {
    printf("%llu\n", (unsigned long long)check(build(MAX_DEPTH + 1), 1));
    Node *long_lived = build(MAX_DEPTH);
    for (uint64_t depth = MIN_DEPTH; depth <= MAX_DEPTH; depth += 2) {
        uint64_t iterations = (uint64_t)1 << ((MAX_DEPTH - depth) + MIN_DEPTH), total = 0;
        for (uint64_t i = 0; i < iterations; i++) total = total + check(build(depth), 1);
        printf("%llu\n", (unsigned long long)total);
    }
    printf("%llu\n", (unsigned long long)check(long_lived, 1));
    return 0;
}
