/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_topo.h"
#include "t_map.h"
#include "t_page.h"
#include "t_vec.h"
#include "t_arch_mock.c"

/* Zeus-shaped fixture geometry (300 nodes, 900 edges; slot_cap = 1024). */
enum {
    TEST_ZEUS_NODES = 300,
    TEST_ZEUS_EDGES = 900,
    TEST_ZEUS_SLOTS = 1024
};

/* File-scope plain arrays (never static structs holding arrays: clang TySan). */
static t_u32 g_node_ids[TEST_ZEUS_NODES];
static t_u32 g_id_slots[TEST_ZEUS_SLOTS];
static t_u32 g_head[TEST_ZEUS_NODES];
static t_u32 g_indeg[TEST_ZEUS_NODES];
static t_u32 g_work[TEST_ZEUS_NODES];
static t_u32 g_ready[TEST_ZEUS_NODES];
static t_u32 g_edge_from[TEST_ZEUS_EDGES];
static t_u32 g_edge_to[TEST_ZEUS_EDGES];
static t_u32 g_edge_next[TEST_ZEUS_EDGES];
static t_u32 g_out[TEST_ZEUS_NODES];
static t_u32 g_perm[TEST_ZEUS_NODES];
static t_u32 g_pos[TEST_ZEUS_NODES];
static t_u32 g_seen[TEST_ZEUS_NODES];

static void fill_buf(t_topo_buf_t *buf)
{
    buf->node_ids = g_node_ids;
    buf->id_slots = g_id_slots;
    buf->head = g_head;
    buf->indeg = g_indeg;
    buf->work_indeg = g_work;
    buf->ready = g_ready;
    buf->edge_from = g_edge_from;
    buf->edge_to = g_edge_to;
    buf->edge_next = g_edge_next;
}

static void expect_st(t_topo_status_t got, t_topo_status_t want)
{
    t_assert((got == want) ? T_TRUE : T_FALSE);
}

/* Each array that init needs, left out by itself (CP 9.13m). */
static void check_missing_arrays(const t_topo_buf_t *buf)
{
    t_topo_t g;
    t_topo_buf_t part;
    t_u32 **field[9];
    t_u32 k;

    field[0] = &part.node_ids;
    field[1] = &part.id_slots;
    field[2] = &part.head;
    field[3] = &part.indeg;
    field[4] = &part.work_indeg;
    field[5] = &part.ready;
    field[6] = &part.edge_from;
    field[7] = &part.edge_to;
    field[8] = &part.edge_next;
    for (k = 0U; k < 9U; ++k) {
        part = *buf;
        *field[k] = NULL;
        expect_st(t_topo_init(&g, &part, 4U, 4U), T_TOPO_ERR_ARG);
    }
}

static void check_slot_cap_and_init(void)
{
    t_topo_t g;
    t_topo_buf_t buf;
    t_topo_buf_t bad_buf;
    t_u32 id;

    t_assert((t_topo_slot_cap(1U) == 2U) ? T_TRUE : T_FALSE);
    t_assert((t_topo_slot_cap(2U) == 4U) ? T_TRUE : T_FALSE);
    t_assert((t_topo_slot_cap(6U) == 16U) ? T_TRUE : T_FALSE);
    t_assert((t_topo_slot_cap((t_u32)TEST_ZEUS_NODES) == (t_u32)TEST_ZEUS_SLOTS)
             ? T_TRUE : T_FALSE);
    t_assert((t_topo_slot_cap((t_u32)T_TOPO_MAX_NODES_LIMIT) == 32768U)
             ? T_TRUE : T_FALSE);
    t_assert((t_topo_slot_cap(0U) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_topo_slot_cap((t_u32)T_TOPO_MAX_NODES_LIMIT + 1U) == 0U)
             ? T_TRUE : T_FALSE);

    fill_buf(&buf);
    expect_st(t_topo_init(NULL, &buf, 4U, 4U), T_TOPO_ERR_ARG);
    expect_st(t_topo_init(&g, NULL, 4U, 4U), T_TOPO_ERR_ARG);
    expect_st(t_topo_init(&g, &buf, 0U, 0U), T_TOPO_ERR_ARG);
    expect_st(t_topo_init(&g, &buf, 1U, (t_u32)T_TOPO_MAX_EDGES_LIMIT + 1U),
              T_TOPO_ERR_ARG);

    bad_buf = buf;
    bad_buf.node_ids = NULL;
    expect_st(t_topo_init(&g, &bad_buf, 4U, 4U), T_TOPO_ERR_ARG);
    bad_buf = buf;
    bad_buf.edge_from = NULL;
    expect_st(t_topo_init(&g, &bad_buf, 4U, 4U), T_TOPO_ERR_ARG);
    check_missing_arrays(&buf);
    /* max_edges == 0 allows NULL edge arrays and slot_cap == 2 for max_nodes == 1.
     * Whatever the slots held before is gone (CP 9.13m). */
    bad_buf.edge_to = NULL;
    bad_buf.edge_next = NULL;
    for (id = 1U; id <= 4U; ++id) {
        bad_buf.id_slots[0] = 9U;
        bad_buf.id_slots[1] = 9U;
        expect_st(t_topo_init(&g, &bad_buf, 1U, 0U), T_TOPO_OK);
        t_assert((t_topo_node_count(&g) == 0U) ? T_TRUE : T_FALSE);
        expect_st(t_topo_add_node(&g, id), T_TOPO_OK);
        t_assert((t_topo_node_count(&g) == 1U) ? T_TRUE : T_FALSE);
    }

    g.max_nodes = 0U;
    expect_st(t_topo_add_node(&g, 1U), T_TOPO_ERR_ARG);
    expect_st(t_topo_add_edge(&g, 1U, 2U), T_TOPO_ERR_ARG);
    expect_st(t_topo_add_node(NULL, 1U), T_TOPO_ERR_ARG);
    expect_st(t_topo_add_edge(NULL, 1U, 2U), T_TOPO_ERR_ARG);
    t_assert((t_topo_node_count(&g) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_topo_edge_count(&g) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_topo_node_count(NULL) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_topo_edge_count(NULL) == 0U) ? T_TRUE : T_FALSE);
}

static void check_empty_and_bad_sort(void)
{
    t_topo_t g;
    t_topo_buf_t buf;
    t_u32 out[2];
    t_u32 len = 99U;
    t_u32 cyc = 99U;

    fill_buf(&buf);
    expect_st(t_topo_init(&g, &buf, 4U, 0U), T_TOPO_OK);
    expect_st(t_topo_sort(NULL, out, 2U, &len, &cyc), T_TOPO_ERR_ARG);
    expect_st(t_topo_sort(&g, out, 2U, NULL, &cyc), T_TOPO_ERR_ARG);
    expect_st(t_topo_sort(&g, NULL, 1U, &len, &cyc), T_TOPO_ERR_ARG);
    expect_st(t_topo_sort(&g, NULL, 0U, &len, &cyc), T_TOPO_OK);
    t_assert((len == 0U) ? T_TRUE : T_FALSE);
    expect_st(t_topo_sort(&g, out, 2U, &len, NULL), T_TOPO_OK);
    t_assert((len == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_topo_node_count(&g) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_topo_edge_count(&g) == 0U) ? T_TRUE : T_FALSE);
}

static void check_full_unknown_and_duplicates(void)
{
    t_topo_t g;
    t_topo_buf_t buf;
    t_u32 out[4];
    t_u32 len = 0U;
    t_u32 cyc = 0U;

    fill_buf(&buf);
    expect_st(t_topo_init(&g, &buf, 2U, 2U), T_TOPO_OK);
    expect_st(t_topo_add_node(&g, 100U), T_TOPO_OK);
    expect_st(t_topo_add_node(&g, 100U), T_TOPO_OK);
    expect_st(t_topo_add_node(&g, 200U), T_TOPO_OK);
    expect_st(t_topo_add_node(&g, 300U), T_TOPO_FULL);
    expect_st(t_topo_add_node(&g, 100U), T_TOPO_OK);
    t_assert((t_topo_node_count(&g) == 2U) ? T_TRUE : T_FALSE);

    expect_st(t_topo_add_edge(&g, 100U, 999U), T_TOPO_UNKNOWN_NODE);
    expect_st(t_topo_add_edge(&g, 999U, 100U), T_TOPO_UNKNOWN_NODE);
    expect_st(t_topo_add_edge(&g, 100U, 200U), T_TOPO_OK);
    expect_st(t_topo_add_edge(&g, 100U, 200U), T_TOPO_OK);
    expect_st(t_topo_add_edge(&g, 100U, 200U), T_TOPO_FULL);
    t_assert((t_topo_edge_count(&g) == 2U) ? T_TRUE : T_FALSE);

    len = 99U;
    expect_st(t_topo_sort(&g, out, 1U, &len, &cyc), T_TOPO_FULL);
    t_assert((len == 0U) ? T_TRUE : T_FALSE);
    expect_st(t_topo_sort(&g, out, 4U, &len, &cyc), T_TOPO_OK);
    t_assert((len == 2U) ? T_TRUE : T_FALSE);
    t_assert(((out[0] == 100U) && (out[1] == 200U)) ? T_TRUE : T_FALSE);
}

static void check_tie_break_and_repeat(void)
{
    t_topo_t g;
    t_topo_buf_t buf;
    t_u32 out_a[6];
    t_u32 out_b[6];
    t_u32 len_a = 0U;
    t_u32 len_b = 0U;
    t_u32 cyc = 0U;
    t_u32 i;

    /* Insertion order: 50, 40, 30, 20, 10. Edges: 50->10, 50->30, 50->20, 40->20.
     * Strict insertion-order tie-breaking produces: 50, 40, 30, 20, 10. */
    fill_buf(&buf);
    expect_st(t_topo_init(&g, &buf, 6U, 8U), T_TOPO_OK);
    expect_st(t_topo_add_node(&g, 50U), T_TOPO_OK);
    expect_st(t_topo_add_node(&g, 40U), T_TOPO_OK);
    expect_st(t_topo_add_node(&g, 30U), T_TOPO_OK);
    expect_st(t_topo_add_node(&g, 20U), T_TOPO_OK);
    expect_st(t_topo_add_node(&g, 10U), T_TOPO_OK);
    expect_st(t_topo_add_edge(&g, 50U, 10U), T_TOPO_OK);
    expect_st(t_topo_add_edge(&g, 50U, 30U), T_TOPO_OK);
    expect_st(t_topo_add_edge(&g, 50U, 20U), T_TOPO_OK);
    expect_st(t_topo_add_edge(&g, 40U, 20U), T_TOPO_OK);

    expect_st(t_topo_sort(&g, out_a, 6U, &len_a, &cyc), T_TOPO_OK);
    expect_st(t_topo_sort(&g, out_b, 6U, &len_b, &cyc), T_TOPO_OK);
    t_assert(((len_a == 5U) && (len_b == 5U)) ? T_TRUE : T_FALSE);
    t_assert((out_a[0] == 50U) ? T_TRUE : T_FALSE);
    t_assert((out_a[1] == 40U) ? T_TRUE : T_FALSE);
    t_assert((out_a[2] == 30U) ? T_TRUE : T_FALSE);
    t_assert((out_a[3] == 20U) ? T_TRUE : T_FALSE);
    t_assert((out_a[4] == 10U) ? T_TRUE : T_FALSE);
    for (i = 0U; i < 5U; ++i) {
        t_assert((out_a[i] == out_b[i]) ? T_TRUE : T_FALSE);
    }
    t_emit_u32("tie_0", out_a[0]);
    t_emit_u32("tie_4", out_a[4]);
}

static void check_cycles(void)
{
    t_topo_t g;
    t_topo_buf_t buf;
    t_u32 out[6];
    t_u32 len = 0U;
    t_u32 cyc = 0U;

    fill_buf(&buf);
    /* Self-loop. */
    expect_st(t_topo_init(&g, &buf, 4U, 4U), T_TOPO_OK);
    expect_st(t_topo_add_node(&g, 7U), T_TOPO_OK);
    expect_st(t_topo_add_edge(&g, 7U, 7U), T_TOPO_OK);
    expect_st(t_topo_sort(&g, out, 4U, &len, &cyc), T_TOPO_CYCLE);
    t_assert(((len == 0U) && (cyc == 7U)) ? T_TRUE : T_FALSE);

    /* 3-node cycle 10 -> 20 -> 30 -> 10. */
    expect_st(t_topo_init(&g, &buf, 4U, 4U), T_TOPO_OK);
    expect_st(t_topo_add_node(&g, 10U), T_TOPO_OK);
    expect_st(t_topo_add_node(&g, 20U), T_TOPO_OK);
    expect_st(t_topo_add_node(&g, 30U), T_TOPO_OK);
    expect_st(t_topo_add_edge(&g, 10U, 20U), T_TOPO_OK);
    expect_st(t_topo_add_edge(&g, 20U, 30U), T_TOPO_OK);
    expect_st(t_topo_add_edge(&g, 30U, 10U), T_TOPO_OK);
    expect_st(t_topo_sort(&g, out, 4U, &len, &cyc), T_TOPO_CYCLE);
    t_assert((len == 0U) ? T_TRUE : T_FALSE);
    t_assert(((cyc == 10U) || (cyc == 20U) || (cyc == 30U)) ? T_TRUE : T_FALSE);
    t_emit_u32("cycle3_member", cyc);

    /* Downstream tail 99 inserted BEFORE cycle {1, 2}: must never report 99. */
    expect_st(t_topo_init(&g, &buf, 4U, 4U), T_TOPO_OK);
    expect_st(t_topo_add_node(&g, 99U), T_TOPO_OK);
    expect_st(t_topo_add_node(&g, 1U), T_TOPO_OK);
    expect_st(t_topo_add_node(&g, 2U), T_TOPO_OK);
    expect_st(t_topo_add_edge(&g, 1U, 2U), T_TOPO_OK);
    expect_st(t_topo_add_edge(&g, 2U, 1U), T_TOPO_OK);
    expect_st(t_topo_add_edge(&g, 2U, 99U), T_TOPO_OK);
    cyc = 0U;
    expect_st(t_topo_sort(&g, out, 4U, &len, &cyc), T_TOPO_CYCLE);
    t_assert((len == 0U) ? T_TRUE : T_FALSE);
    t_assert(((cyc == 1U) || (cyc == 2U)) ? T_TRUE : T_FALSE);
    t_emit_u32("cycle_tail_member", cyc);

    /* cycle_node == NULL is accepted. */
    expect_st(t_topo_sort(&g, out, 4U, &len, NULL), T_TOPO_CYCLE);
    t_assert((len == 0U) ? T_TRUE : T_FALSE);
}

static void check_sort_vec_and_map(void)
{
    t_topo_t g;
    t_topo_buf_t buf;
    t_page_space_t vsp;
    t_page_entry_t vtab[T_VEC_PAGES];
    t_vec_t v;
    t_vec_t bad_v;
    t_page_space_t msp;
    t_page_entry_t mtab[1];
    t_map_t m;
    static const t_u8 ka_bytes[5] = { 0x61U, 0x6CU, 0x70U, 0x68U, 0x61U };
    static const t_u8 kb_bytes[4] = { 0x62U, 0x65U, 0x74U, 0x61U };
    t_bytes_t ka;
    t_bytes_t kb;
    t_u32 va = 11U;
    t_u32 vb = 22U;
    t_u32 id_a = 0U;
    t_u32 id_b = 0U;
    t_u32 cyc = 0U;
    t_u32 got = 0U;
    t_page_count_t first;
    t_u32 i;

    fill_buf(&buf);
    t_assert((t_page_space_init(&vsp, (t_u32)T_VEC_PAGES, vtab,
                                (t_u32)T_VEC_PAGES, &T_PAGE_OPS_NONE) == T_PAGE_OK)
             ? T_TRUE : T_FALSE);
    t_assert((t_vec_init(&v, &vsp) == T_VEC_OK) ? T_TRUE : T_FALSE);
    bad_v.space = NULL;
    bad_v.cap = 0U;
    bad_v.len = 0U;

    /* Map string keys to u32 node IDs using core/t_map. */
    ka.ptr = ka_bytes;
    ka.len = 5U;
    kb.ptr = kb_bytes;
    kb.len = 4U;
    t_assert((t_page_space_init(&msp, 1U, mtab, 1U, &T_PAGE_OPS_NONE) == T_PAGE_OK)
             ? T_TRUE : T_FALSE);
    t_assert((t_map_init(&m, &msp) == T_MAP_OK) ? T_TRUE : T_FALSE);
    t_assert((t_map_put(&m, ka, &va) == T_MAP_OK) ? T_TRUE : T_FALSE);
    t_assert((t_map_put(&m, kb, &vb) == T_MAP_OK) ? T_TRUE : T_FALSE);
    t_assert((t_map_get(&m, ka, &id_a) == T_MAP_OK) ? T_TRUE : T_FALSE);
    t_assert((t_map_get(&m, kb, &id_b) == T_MAP_OK) ? T_TRUE : T_FALSE);

    expect_st(t_topo_init(&g, &buf, 40U, 40U), T_TOPO_OK);
    expect_st(t_topo_sort_vec(&g, &v, &cyc), T_TOPO_OK);
    t_assert((t_vec_len(&v) == 0U) ? T_TRUE : T_FALSE);

    expect_st(t_topo_add_node(&g, id_b), T_TOPO_OK);
    expect_st(t_topo_add_node(&g, id_a), T_TOPO_OK);
    expect_st(t_topo_add_edge(&g, id_a, id_b), T_TOPO_OK);
    expect_st(t_topo_sort_vec(&g, NULL, &cyc), T_TOPO_ERR_ARG);
    expect_st(t_topo_sort_vec(&g, &bad_v, &cyc), T_TOPO_ERR_ARG);
    expect_st(t_topo_sort_vec(&g, &v, &cyc), T_TOPO_OK);
    t_assert((t_vec_len(&v) == 2U) ? T_TRUE : T_FALSE);
    t_assert((t_vec_get(&v, 0U, &got) == T_VEC_OK) ? T_TRUE : T_FALSE);
    t_assert((got == 11U) ? T_TRUE : T_FALSE);
    t_assert((t_vec_get(&v, 1U, &got) == T_VEC_OK) ? T_TRUE : T_FALSE);
    t_assert((got == 22U) ? T_TRUE : T_FALSE);

    /* Cycle leaves out_vec empty, also when a node outside the cycle came first. */
    expect_st(t_topo_add_node(&g, 33U), T_TOPO_OK);
    expect_st(t_topo_add_edge(&g, id_b, id_a), T_TOPO_OK);
    expect_st(t_topo_sort_vec(&g, &v, &cyc), T_TOPO_CYCLE);
    t_assert((t_vec_len(&v) == 0U) ? T_TRUE : T_FALSE);
    t_assert(((cyc == 11U) || (cyc == 22U)) ? T_TRUE : T_FALSE);

    /* The last two changes of the vector's space: a cycle that is found but
     * cannot be emptied any more is no T_TOPO_CYCLE (CP 9.13m). */
    first = vsp.epoch;
    vsp.epoch.hi = (t_u32)0xFFFFFFFFUL;
    vsp.epoch.lo = (t_u32)0xFFFFFFFDUL;
    expect_st(t_topo_sort_vec(&g, &v, &cyc), T_TOPO_ERR_ARG);
    t_assert((t_vec_len(&v) == 1U) ? T_TRUE : T_FALSE);
    vsp.epoch = first;
    expect_st(t_topo_sort_vec(&g, &v, &cyc), T_TOPO_CYCLE);
    t_assert((t_vec_len(&v) == 0U) ? T_TRUE : T_FALSE);

    /* Exceeding t_vec capacity (32) returns T_TOPO_FULL without altering v. */
    expect_st(t_topo_init(&g, &buf, 40U, 40U), T_TOPO_OK);
    for (i = 0U; i < 33U; ++i) {
        expect_st(t_topo_add_node(&g, i + 1U), T_TOPO_OK);
    }
    t_assert((t_vec_push(&v, &va) == T_VEC_OK) ? T_TRUE : T_FALSE);
    expect_st(t_topo_sort_vec(&g, &v, &cyc), T_TOPO_FULL);
    t_assert((t_vec_len(&v) == 1U) ? T_TRUE : T_FALSE);
}

/* Zeus-shaped fixture: 300 nodes, 900 edges across 30 layers (strict DAG). */
static void check_zeus_fixture(void)
{
    t_topo_t g;
    t_topo_buf_t buf;
    t_u32 i;
    t_u32 layer;
    t_u32 slot;
    t_u32 ec = 0U;
    t_u32 len = 0U;
    t_u32 cyc = 0U;
    t_u32 hash = (t_u32)2166136261UL;

    fill_buf(&buf);
    for (i = 0U; i < (t_u32)TEST_ZEUS_NODES; ++i) {
        g_perm[i] = ((i * 73U) + 19U) % (t_u32)TEST_ZEUS_NODES;
        g_seen[i] = 0U;
        g_pos[i] = 0U;
    }

    expect_st(t_topo_init(&g, &buf, (t_u32)TEST_ZEUS_NODES,
                          (t_u32)TEST_ZEUS_EDGES),
              T_TOPO_OK);
    for (i = 0U; i < (t_u32)TEST_ZEUS_NODES; ++i) {
        expect_st(t_topo_add_node(&g, 1000U + (i * 37U)), T_TOPO_OK);
    }

    for (layer = 0U; layer < 29U; ++layer) {
        for (slot = 0U; slot < 10U; ++slot) {
            t_u32 u = g_perm[(layer * 10U) + slot];
            t_u32 v1 = g_perm[((layer + 1U) * 10U) + ((slot + 1U) % 10U)];
            t_u32 v2 = g_perm[((layer + 1U) * 10U) + ((slot + 3U) % 10U)];
            expect_st(t_topo_add_edge(&g, 1000U + (u * 37U), 1000U + (v1 * 37U)), T_TOPO_OK);
            ec += 1U;
            expect_st(t_topo_add_edge(&g, 1000U + (u * 37U), 1000U + (v2 * 37U)), T_TOPO_OK);
            ec += 1U;
            if (layer < 28U) {
                t_u32 v3 = g_perm[((layer + 2U) * 10U) + ((slot + 5U) % 10U)];
                expect_st(t_topo_add_edge(&g, 1000U + (u * 37U), 1000U + (v3 * 37U)),
                          T_TOPO_OK);
                ec += 1U;
            }
            if ((layer < 20U) && (slot < 2U)) {
                t_u32 v4 = g_perm[((layer + 5U) * 10U) + ((slot + 7U) % 10U)];
                expect_st(t_topo_add_edge(&g, 1000U + (u * 37U), 1000U + (v4 * 37U)),
                          T_TOPO_OK);
                ec += 1U;
            }
        }
    }
    t_assert((ec == (t_u32)TEST_ZEUS_EDGES) ? T_TRUE : T_FALSE);
    t_assert((t_topo_edge_count(&g) == (t_u32)TEST_ZEUS_EDGES) ? T_TRUE : T_FALSE);

    expect_st(t_topo_sort(&g, g_out, (t_u32)TEST_ZEUS_NODES, &len, &cyc), T_TOPO_OK);
    t_assert((len == (t_u32)TEST_ZEUS_NODES) ? T_TRUE : T_FALSE);

    for (i = 0U; i < (t_u32)TEST_ZEUS_NODES; ++i) {
        t_u32 id = g_out[i];
        t_u32 idx;
        t_assert((id >= 1000U) ? T_TRUE : T_FALSE);
        t_assert((((id - 1000U) % 37U) == 0U) ? T_TRUE : T_FALSE);
        idx = (id - 1000U) / 37U;
        t_assert((idx < (t_u32)TEST_ZEUS_NODES) ? T_TRUE : T_FALSE);
        t_assert((g_seen[idx] == 0U) ? T_TRUE : T_FALSE);
        g_seen[idx] = 1U;
        g_pos[idx] = i;
        hash = t_wrap_mul_u32(hash ^ id, (t_u32)16777619UL);
    }
    for (i = 0U; i < (t_u32)TEST_ZEUS_EDGES; ++i) {
        t_assert((g_pos[g_edge_from[i]] < g_pos[g_edge_to[i]]) ? T_TRUE : T_FALSE);
    }

    t_emit_u32("zeus_nodes", len);
    t_emit_u32("zeus_edges", ec);
    t_emit_u32("zeus_hash", hash);
    t_emit_u32("zeus_first", g_out[0]);
    t_emit_u32("zeus_mid", g_out[150]);
    t_emit_u32("zeus_last", g_out[299]);
}

int main(void)
{
    check_slot_cap_and_init();
    check_empty_and_bad_sort();
    check_full_unknown_and_duplicates();
    check_tie_break_and_repeat();
    check_cycles();
    check_sort_vec_and_map();
    check_zeus_fixture();
    return 0;
}
