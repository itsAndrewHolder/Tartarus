#include "tree.h"

long tree_sum(const tree_node_t *nodes, int at) {
    if (at < 0) {
        return 0;
    }
    return nodes[at].value + tree_sum(nodes, nodes[at].left) + tree_sum(nodes, nodes[at].right);
}

int tree_even(unsigned n) {
    return n == 0U ? 1 : tree_odd(n - 1U);
}

int tree_odd(unsigned n) {
    return n == 0U ? 0 : tree_even(n - 1U);
}
