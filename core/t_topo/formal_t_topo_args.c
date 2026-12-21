/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_topo.h"
#include "t_arch_mock.c"

/*
 * Bounded CBMC proof of public API lookup and edge insertion over two symbolic
 * node IDs < 32 (max_nodes = 2, max_edges = 2, slot_cap = 4):
 * - Exercises t_map_u32_hash + linear probing on collisions,
 * - Idempotent duplicate t_topo_add_node, T_TOPO_FULL on nodes/edges/out_cap,
 * - T_TOPO_UNKNOWN_NODE for an unregistered third ID,
 * - Real t_topo_add_edge forward-star insertion, 2-node DAG sort + repeat sort,
 *   and 2-node cycle / self-loop cycle detection.
 */
int main(void)
{
    t_u32 node_ids[2];
    t_u32 id_slots[4];
    t_u32 head[2];
    t_u32 indeg[2];
    t_u32 work_indeg[2];
    t_u32 ready[2];
    t_u32 edge_from[2];
    t_u32 edge_to[2];
    t_u32 edge_next[2];
    t_topo_buf_t buf;
    t_u32 out[2];
    t_topo_t g;
    t_u32 a = t_nondet_u32() & 31U;
    t_u32 b = t_nondet_u32() & 31U;
    t_u32 c = 32U;
    t_u32 len = 0U;
    t_u32 cyc = 0U;
    t_topo_status_t rc;

    buf.node_ids = node_ids;
    buf.id_slots = id_slots;
    buf.head = head;
    buf.indeg = indeg;
    buf.work_indeg = work_indeg;
    buf.ready = ready;
    buf.edge_from = edge_from;
    buf.edge_to = edge_to;
    buf.edge_next = edge_next;

    t_assert((t_topo_init(&g, &buf, 2U, 2U) == T_TOPO_OK) ? T_TRUE : T_FALSE);
    t_assert((t_topo_add_node(&g, a) == T_TOPO_OK) ? T_TRUE : T_FALSE);
    t_assert((t_topo_add_node(&g, a) == T_TOPO_OK) ? T_TRUE : T_FALSE);
    t_assert((t_topo_add_node(&g, b) == T_TOPO_OK) ? T_TRUE : T_FALSE);
    t_assert((t_topo_add_edge(&g, a, c) == T_TOPO_UNKNOWN_NODE) ? T_TRUE : T_FALSE);

    if (a != b) {
        t_assert((t_topo_add_node(&g, c) == T_TOPO_FULL) ? T_TRUE : T_FALSE);
        t_assert((t_topo_add_edge(&g, b, a) == T_TOPO_OK) ? T_TRUE : T_FALSE);
        t_assert((t_topo_sort(&g, out, 1U, &len, &cyc) == T_TOPO_FULL) ? T_TRUE : T_FALSE);
        rc = t_topo_sort(&g, out, 2U, &len, &cyc);
        t_assert(((rc == T_TOPO_OK) && (len == 2U) && (out[0] == b) && (out[1] == a))
                 ? T_TRUE : T_FALSE);
        /* Repeat sort must be non-destructive. */
        rc = t_topo_sort(&g, out, 2U, &len, &cyc);
        t_assert(((rc == T_TOPO_OK) && (len == 2U) && (out[0] == b) && (out[1] == a))
                 ? T_TRUE : T_FALSE);
        /* Close 2-cycle a -> b and hit edge capacity. */
        t_assert((t_topo_add_edge(&g, a, b) == T_TOPO_OK) ? T_TRUE : T_FALSE);
        t_assert((t_topo_add_edge(&g, a, b) == T_TOPO_FULL) ? T_TRUE : T_FALSE);
        rc = t_topo_sort(&g, out, 2U, &len, &cyc);
        t_assert(((rc == T_TOPO_CYCLE) && (len == 0U) && ((cyc == a) || (cyc == b)))
                 ? T_TRUE : T_FALSE);
    } else {
        t_assert((t_topo_add_edge(&g, a, a) == T_TOPO_OK) ? T_TRUE : T_FALSE);
        rc = t_topo_sort(&g, out, 2U, &len, &cyc);
        t_assert(((rc == T_TOPO_CYCLE) && (len == 0U) && (cyc == a)) ? T_TRUE : T_FALSE);
    }
    return 0;
}
