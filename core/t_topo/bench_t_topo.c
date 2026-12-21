/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_topo.h"
#include "tartarus_bench.h"
#include "t_arch_mock.c"

/* Benchmark Kahn's topological sort on the 300-node, 900-edge Zeus-shaped DAG. */
enum {
    BENCH_NODES = 300,
    BENCH_EDGES = 900,
    BENCH_SLOTS = 1024
};

static t_u32 g_node_ids[BENCH_NODES];
static t_u32 g_id_slots[BENCH_SLOTS];
static t_u32 g_head[BENCH_NODES];
static t_u32 g_indeg[BENCH_NODES];
static t_u32 g_work[BENCH_NODES];
static t_u32 g_ready[BENCH_NODES];
static t_u32 g_edge_from[BENCH_EDGES];
static t_u32 g_edge_to[BENCH_EDGES];
static t_u32 g_edge_next[BENCH_EDGES];
static t_u32 g_perm[BENCH_NODES];
static t_u32 g_out[BENCH_NODES];

static void build_zeus_graph(t_topo_t *g)
{
    t_topo_buf_t buf;
    t_u32 i;
    t_u32 layer;
    t_u32 slot;

    buf.node_ids = g_node_ids;
    buf.id_slots = g_id_slots;
    buf.head = g_head;
    buf.indeg = g_indeg;
    buf.work_indeg = g_work;
    buf.ready = g_ready;
    buf.edge_from = g_edge_from;
    buf.edge_to = g_edge_to;
    buf.edge_next = g_edge_next;

    for (i = 0U; i < (t_u32)BENCH_NODES; ++i) {
        g_perm[i] = ((i * 73U) + 19U) % (t_u32)BENCH_NODES;
    }
    t_assert((t_topo_init(g, &buf, (t_u32)BENCH_NODES,
                          (t_u32)BENCH_EDGES) == T_TOPO_OK)
             ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)BENCH_NODES; ++i) {
        t_assert((t_topo_add_node(g, 1000U + (i * 37U)) == T_TOPO_OK) ? T_TRUE : T_FALSE);
    }
    for (layer = 0U; layer < 29U; ++layer) {
        for (slot = 0U; slot < 10U; ++slot) {
            t_u32 u = g_perm[(layer * 10U) + slot];
            t_u32 v1 = g_perm[((layer + 1U) * 10U) + ((slot + 1U) % 10U)];
            t_u32 v2 = g_perm[((layer + 1U) * 10U) + ((slot + 3U) % 10U)];
            t_assert((t_topo_add_edge(g, 1000U + (u * 37U), 1000U + (v1 * 37U)) == T_TOPO_OK)
                     ? T_TRUE : T_FALSE);
            t_assert((t_topo_add_edge(g, 1000U + (u * 37U), 1000U + (v2 * 37U)) == T_TOPO_OK)
                     ? T_TRUE : T_FALSE);
            if (layer < 28U) {
                t_u32 v3 = g_perm[((layer + 2U) * 10U) + ((slot + 5U) % 10U)];
                t_assert((t_topo_add_edge(g, 1000U + (u * 37U), 1000U + (v3 * 37U)) == T_TOPO_OK)
                         ? T_TRUE : T_FALSE);
            }
            if ((layer < 20U) && (slot < 2U)) {
                t_u32 v4 = g_perm[((layer + 5U) * 10U) + ((slot + 7U) % 10U)];
                t_assert((t_topo_add_edge(g, 1000U + (u * 37U), 1000U + (v4 * 37U)) == T_TOPO_OK)
                         ? T_TRUE : T_FALSE);
            }
        }
    }
}

static void bench_work(void *ctx, t_u32 count)
{
    /* SAFETY: ctx is the caller's t_topo_t pointer passed through t_bench_run. */
    t_topo_t *g = (t_topo_t *)ctx;
    t_u32 i;
    t_u32 len = 0U;
    t_u32 cyc = 0U;

    t_assert((g != NULL) ? T_TRUE : T_FALSE);
    for (i = 0U; i < count; ++i) {
        t_assert((t_topo_sort(g, g_out, (t_u32)BENCH_NODES, &len, &cyc) == T_TOPO_OK)
                 ? T_TRUE : T_FALSE);
        t_assert((len == (t_u32)BENCH_NODES) ? T_TRUE : T_FALSE);
    }
}

int main(void)
{
    static t_u32 samples[21];
    const t_bench_config cfg = { &bench_work, 50U, 4U, 500U };
    t_bench_result result;
    t_topo_t g;

    build_zeus_graph(&g);
    if (!t_bench_run(&cfg, &g, samples, 21U, &result)) {
        return 1;
    }
    return t_bench_emit("topo", &result) ? 0 : 1;
}
