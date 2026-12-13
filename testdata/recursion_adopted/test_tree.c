#include <stdio.h>
#include "tree.h"

int main(void) {
    static const tree_node_t nodes[5] = {
        {1, 1, 2}, {2, 3, -1}, {3, -1, 4}, {4, -1, -1}, {5, -1, -1}
    };
    long s = tree_sum(nodes, 0);
    if (s != 15) {
        fprintf(stderr, "tree_sum: got %ld, want 15\n", s);
        return 1;
    }
    if (tree_even(6U) != 1 || tree_odd(6U) != 0) {
        fprintf(stderr, "parity wrong\n");
        return 1;
    }
    return 0;
}
