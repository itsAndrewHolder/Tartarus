/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_topo.h"
#include "t_arch_mock.c"

/*
 * Bounded CBMC proof of topological sort soundness on 6 nodes and up to 3
 * symbolic edges (CP 7.22):
 * - On T_TOPO_OK: output is a permutation of the 6 nodes and every edge goes
 *   strictly forward (hence no directed cycle exists).
 * - On T_TOPO_CYCLE: cycle_node is one of the 6 nodes and has a non-empty
 *   directed path of length 1..6 back to itself (hence a cycle exists and
 *   cycle_node is a member of it).
 */

enum {
    FORMAL_N = 6,
    FORMAL_E = 3,
    FORMAL_SLOTS = 16
};

static t_u32 pick_node(void)
{
    t_u32 v = t_nondet_u32() & 7U;

    if (v >= (t_u32)FORMAL_N) {
        v = 0U;
    }
    return v;
}

int main(void)
{
    t_u32 node_ids[FORMAL_N];
    t_u32 id_slots[FORMAL_SLOTS];
    t_u32 head[FORMAL_N];
    t_u32 indeg[FORMAL_N];
    t_u32 work_indeg[FORMAL_N];
    t_u32 ready[FORMAL_N];
    t_u32 edge_from[FORMAL_E];
    t_u32 edge_to[FORMAL_E];
    t_u32 edge_next[FORMAL_E];
    t_topo_buf_t buf;
    t_u32 out[FORMAL_N];
    t_u32 rank[FORMAL_N];
    t_bool seen[FORMAL_N];
    t_bool reach[FORMAL_N];
    t_u32 from[FORMAL_E];
    t_u32 to[FORMAL_E];
    t_topo_t g;
    t_u32 ne = 0U;
    t_u32 len = 0U;
    t_u32 cyc = 0U;
    t_topo_status_t rc;
    t_u32 i;

    buf.node_ids = node_ids;
    buf.id_slots = id_slots;
    buf.head = head;
    buf.indeg = indeg;
    buf.work_indeg = work_indeg;
    buf.ready = ready;
    buf.edge_from = edge_from;
    buf.edge_to = edge_to;
    buf.edge_next = edge_next;

    t_assert((t_topo_init(&g, &buf, (t_u32)FORMAL_N, (t_u32)FORMAL_E) == T_TOPO_OK)
             ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)FORMAL_N; ++i) {
        t_assert((t_topo_add_node(&g, i) == T_TOPO_OK) ? T_TRUE : T_FALSE);
        rank[i] = 0U;
        seen[i] = T_FALSE;
        reach[i] = T_FALSE;
    }
    for (i = 0U; i < (t_u32)FORMAL_E; ++i) {
        if ((t_nondet_u32() & 1U) != 0U) {
            t_u32 u = pick_node();
            t_u32 v = pick_node();
            from[ne] = u;
            to[ne] = v;
            edge_from[ne] = u;
            edge_to[ne] = v;
            edge_next[ne] = head[u];
            head[u] = ne + 1U;
            indeg[v] += 1U;
            ne += 1U;
        }
    }
    g.edge_count = ne;

    rc = t_topo_sort(&g, out, (t_u32)FORMAL_N, &len, &cyc);
    t_assert(((rc == T_TOPO_OK) || (rc == T_TOPO_CYCLE)) ? T_TRUE : T_FALSE);

    if (rc == T_TOPO_OK) {
        t_assert((len == (t_u32)FORMAL_N) ? T_TRUE : T_FALSE);
        for (i = 0U; i < (t_u32)FORMAL_N; ++i) {
            t_u32 idx = out[i];
            t_assert((idx < (t_u32)FORMAL_N) ? T_TRUE : T_FALSE);
            t_assert((seen[idx] == T_FALSE) ? T_TRUE : T_FALSE);
            seen[idx] = T_TRUE;
            rank[idx] = i;
        }
        for (i = 0U; i < ne; ++i) {
            t_assert((rank[from[i]] < rank[to[i]]) ? T_TRUE : T_FALSE);
        }
    } else {
        t_u32 r;
        t_assert((len == 0U) ? T_TRUE : T_FALSE);
        t_assert((cyc < (t_u32)FORMAL_N) ? T_TRUE : T_FALSE);
        for (i = 0U; i < ne; ++i) {
            if (from[i] == cyc) {
                reach[to[i]] = T_TRUE;
            }
        }
        for (r = 1U; r < (t_u32)FORMAL_N; ++r) {
            for (i = 0U; i < ne; ++i) {
                if (reach[from[i]] == T_TRUE) {
                    reach[to[i]] = T_TRUE;
                }
            }
        }
        t_assert((reach[cyc] == T_TRUE) ? T_TRUE : T_FALSE);
    }
    return 0;
}
