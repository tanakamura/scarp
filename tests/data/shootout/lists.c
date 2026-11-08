/* Lists (Great Computer Language Shootout), singly linked: build, copy, reverse twice, compare, release. */
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>

#define SIZE 10000
#define ROUNDS 300

typedef struct Node { int64_t value; struct Node *next; } Node;

static Node *build(int64_t n) {
    Node *head = NULL;
    for (int64_t i = n; i >= 1; i--) {
        Node *x = malloc(sizeof(Node));
        x->value = i;
        x->next = head;
        head = x;
    }
    return head;
}

static Node *copy(Node *list) {
    Node head = {0, NULL};
    Node *tail = &head;
    for (Node *l = list; l != NULL; l = l->next) {
        Node *x = malloc(sizeof(Node));
        x->value = l->value;
        x->next = NULL;
        tail->next = x;
        tail = x;
    }
    return head.next;
}

static Node *reverse(Node *list) {
    Node *r = NULL, *l = list;
    while (l != NULL) {
        Node *next = l->next;
        l->next = r;
        r = l;
        l = next;
    }
    return r;
}

static int64_t sum(Node *l) {
    int64_t total = 0;
    for (; l != NULL; l = l->next) total += l->value;
    return total;
}

static int64_t equal(Node *a, Node *b) {
    while (a != NULL && b != NULL) {
        if (a->value != b->value) return 0;
        a = a->next;
        b = b->next;
    }
    return a == NULL && b == NULL;
}

static void release(Node *l) {
    while (l != NULL) {
        Node *next = l->next;
        free(l);
        l = next;
    }
}

int main(void) {
    int64_t total = 0;
    for (int64_t round = 0; round < ROUNDS; round++) {
        Node *l1 = build(SIZE);
        Node *l2 = reverse(reverse(copy(l1)));
        Node *l3 = copy(l2);
        l1 = reverse(l1);
        total += l1->value + sum(l3) + equal(l2, l3);
        release(l1);
        release(l2);
        release(l3);
    }
    printf("%lld\n", (long long)total);
    return 0;
}
