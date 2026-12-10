#ifndef TREE_H
#define TREE_H

/* A node of a binary tree held in a caller-owned array; -1 means no child. */
typedef struct {
    int value;
    int left;
    int right;
} tree_node_t;

/* Sum of the values in the subtree at index at (recursive). */
long tree_sum(const tree_node_t *nodes, int at);
/* Depth parity by mutual recursion: 1 when n is even. */
int tree_even(unsigned n);
int tree_odd(unsigned n);

#endif
