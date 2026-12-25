/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_topo.h"
#include "t_arch_mock.c"

/*
 * CBMC proof of t_topo_sort_vec, t_topo_node_count and t_topo_edge_count
 * (CP 9.13m) on eleven graphs over three nodes, built through the public calls,
 * with three written-out ids: the eight that have some of the edges of a ring,
 * the ring itself among them, two nodes that wait for each other beside a free
 * one and before one that waits for them, and one that has all three forward
 * edges. The vector holds an old element before each sort. A graph without a
 * cycle leaves exactly the order of a second, plain model: always the first
 * node in insertion order that waits for no other. A graph with a cycle leaves
 * the vector empty and names a node that lies on a cycle, not one that only
 * waits for it. An empty graph, a vector that is too small and bad arguments
 * come after that, and last a space whose epoch ends during a sort: a vector
 * that cannot be emptied is no T_TOPO_CYCLE.
 * Larger graphs and other ids are left to the tests.
 */

/* Nodes, the length of their id table, the edges that a graph can have. */
enum { NODES = 3, SLOTS = 8, EDGES = 6 };

/* A graph is a number with one bit for each edge. Below RINGS are those of the
 * first three edges, which make the ring; edges 1 and 4 join two nodes both
 * ways, and edge 2 leads from them to the third node; edges 1, 2 and 3 are the
 * forward ones. */
enum { RINGS = 8, TWO_WAYS = 18, WITH_TAIL = 22, FORWARD = 14 };

/* The element that a vector holds before a sort: no node's id. */
enum { OLD = 77 };

/* The ids in insertion order, which is not their order as numbers. */
static const t_u32 node_id[NODES] = { 30U, 10U, 20U };

/* Edge e leads from node edge_from[e] to node edge_to[e]. */
static const t_u32 edge_from[EDGES] = { 2U, 0U, 1U, 0U, 1U, 2U };
static const t_u32 edge_to[EDGES] = { 0U, 1U, 2U, 2U, 0U, 1U };

/* The backing arrays of a graph. */
typedef struct store_s {
    t_u32 ids[NODES];
    t_u32 slots[SLOTS];
    t_u32 head[NODES];
    t_u32 indeg[NODES];
    t_u32 work[NODES];
    t_u32 ready[NODES];
    t_u32 from[EDGES];
    t_u32 to[EDGES];
    t_u32 next[EDGES];
} store_t;

/* g is an empty graph over s. */
static void start(t_topo_t *g, store_t *s)
{
    t_topo_buf_t buf;

    buf.node_ids = s->ids;
    buf.id_slots = s->slots;
    buf.head = s->head;
    buf.indeg = s->indeg;
    buf.work_indeg = s->work;
    buf.ready = s->ready;
    buf.edge_from = s->from;
    buf.edge_to = s->to;
    buf.edge_next = s->next;
    t_assert((t_topo_init(g, &buf, (t_u32)NODES, (t_u32)EDGES) == T_TOPO_OK) ? T_TRUE
                                                                             : T_FALSE);
    t_assert((t_topo_node_count(g) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_topo_edge_count(g) == 0U) ? T_TRUE : T_FALSE);
}

/* T_TRUE when graph has edge e. */
static t_bool has_edge(t_u32 graph, t_u32 e)
{
    return (((graph >> e) & 1U) != 0U) ? T_TRUE : T_FALSE;
}

/* Add the nodes, one of them twice, and the edges of graph; count them. */
static void fill(t_topo_t *g, t_u32 graph)
{
    t_u32 edges = 0U;
    t_u32 i;

    for (i = 0U; i < (t_u32)NODES; ++i) {
        t_assert((t_topo_add_node(g, node_id[i]) == T_TOPO_OK) ? T_TRUE : T_FALSE);
        t_assert((t_topo_node_count(g) == (i + 1U)) ? T_TRUE : T_FALSE);
    }
    t_assert((t_topo_add_node(g, node_id[0]) == T_TOPO_OK) ? T_TRUE : T_FALSE);
    t_assert((t_topo_node_count(g) == (t_u32)NODES) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)EDGES; ++i) {
        if (has_edge(graph, i) == T_TRUE) {
            t_assert((t_topo_add_edge(g, node_id[edge_from[i]], node_id[edge_to[i]])
                      == T_TOPO_OK) ? T_TRUE : T_FALSE);
            edges = edges + 1U;
        }
        t_assert((t_topo_edge_count(g) == edges) ? T_TRUE : T_FALSE);
    }
}

/* T_TRUE when an edge of graph leads to node from one that is not out yet. */
static t_bool waits(t_u32 graph, const t_bool *out, t_u32 node)
{
    t_bool found = T_FALSE;
    t_u32 e;

    for (e = 0U; e < (t_u32)EDGES; ++e) {
        if ((has_edge(graph, e) == T_TRUE) && (edge_to[e] == node)
            && (out[edge_from[e]] == T_FALSE)) {
            found = T_TRUE;
        }
    }
    return found;
}

/*
 * The model: write the nodes of graph to order, always the first one that
 * waits for none, and return how many there are before all others wait.
 */
static t_u32 model_order(t_u32 graph, t_u32 *order)
{
    t_bool out[NODES] = { T_FALSE, T_FALSE, T_FALSE };
    t_u32 count = 0U;
    t_u32 round;

    for (round = 0U; round < (t_u32)NODES; ++round) {
        t_u32 pick = (t_u32)NODES;
        t_u32 i;

        for (i = 0U; i < (t_u32)NODES; ++i) {
            if ((pick == (t_u32)NODES) && (out[i] == T_FALSE)
                && (waits(graph, out, i) == T_FALSE)) {
                pick = i;
            }
        }
        if (pick < (t_u32)NODES) {
            out[pick] = T_TRUE;
            order[count] = pick;
            count = count + 1U;
        }
    }
    t_assert((count <= (t_u32)NODES) ? T_TRUE : T_FALSE);
    return count;
}

/* T_TRUE when the edges of graph lead from node back to node. */
static t_bool on_cycle(t_u32 graph, t_u32 node)
{
    t_bool reach[NODES] = { T_FALSE, T_FALSE, T_FALSE };
    t_u32 round;
    t_u32 e;

    for (round = 0U; round < (t_u32)NODES; ++round) {
        for (e = 0U; e < (t_u32)EDGES; ++e) {
            if ((has_edge(graph, e) == T_TRUE)
                && ((edge_from[e] == node) || (reach[edge_from[e]] == T_TRUE))) {
                reach[edge_to[e]] = T_TRUE;
            }
        }
    }
    return reach[node];
}

/* One graph: its counts, its sort into vec, and vec as the model has it. */
static void prove_graph(t_vec_t *vec, t_u32 graph)
{
    const t_u32 old = (t_u32)OLD;
    store_t s;
    t_topo_t g;
    t_u32 order[NODES] = { 0U, 0U, 0U };
    t_u32 cycle = (t_u32)OLD;
    t_u32 i;
    t_topo_status_t st;

    start(&g, &s);
    fill(&g, graph);
    t_assert((t_vec_push(vec, &old) == T_VEC_OK) ? T_TRUE : T_FALSE);
    st = t_topo_sort_vec(&g, vec, &cycle);
    if (model_order(graph, order) == (t_u32)NODES) {
        t_assert((st == T_TOPO_OK) ? T_TRUE : T_FALSE);
        t_assert((t_vec_len(vec) == (t_u32)NODES) ? T_TRUE : T_FALSE);
        for (i = 0U; i < (t_u32)NODES; ++i) {
            t_u32 got = (t_u32)OLD;

            t_assert((t_vec_get(vec, i, &got) == T_VEC_OK) ? T_TRUE : T_FALSE);
            t_assert((got == node_id[order[i]]) ? T_TRUE : T_FALSE);
        }
    } else {
        t_bool named = T_FALSE;

        t_assert((st == T_TOPO_CYCLE) ? T_TRUE : T_FALSE);
        t_assert((t_vec_len(vec) == 0U) ? T_TRUE : T_FALSE);
        for (i = 0U; i < (t_u32)NODES; ++i) {
            if (node_id[i] == cycle) {
                named = on_cycle(graph, i);
            }
        }
        t_assert(named);
        /* A caller that does not ask for the node gets the same answer. */
        t_assert((t_topo_sort_vec(&g, vec, NULL) == T_TOPO_CYCLE) ? T_TRUE : T_FALSE);
    }
}

/* vec holds the old element alone. */
static void check_old(t_vec_t *vec)
{
    t_u32 got = 0U;

    t_assert((t_vec_len(vec) == 1U) ? T_TRUE : T_FALSE);
    t_assert((t_vec_get(vec, 0U, &got) == T_VEC_OK) ? T_TRUE : T_FALSE);
    t_assert((got == (t_u32)OLD) ? T_TRUE : T_FALSE);
}

/* An empty graph, a graph with more nodes than vec has room, bad arguments. */
static void prove_edges(t_vec_t *vec)
{
    /* Objects of zeros: a graph and a vector that were never initialised. */
    static t_topo_t no_graph;
    static t_vec_t no_vec;
    const t_u32 old = (t_u32)OLD;
    store_t s;
    t_topo_t g;
    t_topo_t big;

    t_assert(((t_topo_node_count(NULL) == 0U) && (t_topo_edge_count(NULL) == 0U)) ? T_TRUE
                                                                                  : T_FALSE);
    t_assert(((t_topo_node_count(&no_graph) == 0U) && (t_topo_edge_count(&no_graph) == 0U))
                 ? T_TRUE : T_FALSE);
    start(&g, &s);
    t_assert((t_vec_clear(vec) == T_VEC_OK) ? T_TRUE : T_FALSE);
    t_assert((t_vec_push(vec, &old) == T_VEC_OK) ? T_TRUE : T_FALSE);
    t_assert((t_topo_sort_vec(NULL, vec, NULL) == T_TOPO_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_topo_sort_vec(&no_graph, vec, NULL) == T_TOPO_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_topo_sort_vec(&g, NULL, NULL) == T_TOPO_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_topo_sort_vec(&g, &no_vec, NULL) == T_TOPO_ERR_ARG) ? T_TRUE : T_FALSE);
    check_old(vec);

    /*
     * The counts of a graph of 17 nodes, one more than vec has room for, over
     * the short arrays of g: the call refuses it before it reads any of them.
     */
    big = g;
    big.max_nodes = (t_u32)T_VEC_PER_PAGE + 1U;
    big.slot_cap = t_topo_slot_cap(big.max_nodes);
    big.heap_depth = 4U;
    big.node_count = big.max_nodes;
    t_assert((t_topo_node_count(&big) == big.max_nodes) ? T_TRUE : T_FALSE);
    t_assert((t_topo_sort_vec(&big, vec, NULL) == T_TOPO_FULL) ? T_TRUE : T_FALSE);
    check_old(vec);

    t_assert((t_topo_sort_vec(&g, vec, NULL) == T_TOPO_OK) ? T_TRUE : T_FALSE);
    t_assert((t_vec_len(vec) == 0U) ? T_TRUE : T_FALSE);
}

/*
 * Space has steps changes left before its epoch ends. One node is free and two
 * wait for each other: the sort takes one change to empty vec, one to push the
 * free node and one to empty vec again.
 */
static void prove_last_epochs(t_vec_t *vec, t_page_space_t *space)
{
    store_t s;
    t_topo_t g;
    t_u32 steps;

    start(&g, &s);
    fill(&g, (t_u32)TWO_WAYS);
    for (steps = 0U; steps < 4U; ++steps) {
        t_topo_status_t st;

        vec->len = 0U;
        space->epoch.hi = (t_u32)0xFFFFFFFFUL;
        space->epoch.lo = (t_u32)0xFFFFFFFFUL - steps;
        st = t_topo_sort_vec(&g, vec, NULL);
        t_assert((st == ((steps == 3U) ? T_TOPO_CYCLE : T_TOPO_ERR_ARG)) ? T_TRUE : T_FALSE);
        t_assert((t_vec_len(vec) == ((steps == 2U) ? 1U : 0U)) ? T_TRUE : T_FALSE);
    }
}

int main(void)
{
    t_page_entry_t table[1];
    t_page_space_t space;
    t_vec_t vec;
    t_u32 graph;

    t_assert((t_page_space_init(&space, 1U, table, 1U, &T_PAGE_OPS_NONE) == T_PAGE_OK) ? T_TRUE
                                                                                       : T_FALSE);
    t_assert((t_vec_init(&vec, &space) == T_VEC_OK) ? T_TRUE : T_FALSE);
    for (graph = 0U; graph < (t_u32)RINGS; ++graph) {
        prove_graph(&vec, graph);
    }
    prove_graph(&vec, (t_u32)TWO_WAYS);
    prove_graph(&vec, (t_u32)WITH_TAIL);
    prove_graph(&vec, (t_u32)FORWARD);
    prove_edges(&vec);
    prove_last_epochs(&vec, &space);
    return 0;
}
