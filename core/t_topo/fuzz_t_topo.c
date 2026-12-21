/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_topo.h"
#include "t_arch_mock.c"

t_u32 t_topo_fuzz_model(t_u32 seed, t_u32 steps);
t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size);

enum {
    FUZZ_MAX_N = 32,
    FUZZ_MAX_E = 64,
    FUZZ_SLOTS = 64
};

static t_u32 g_node_ids[FUZZ_MAX_N];
static t_u32 g_id_slots[FUZZ_SLOTS];
static t_u32 g_head[FUZZ_MAX_N];
static t_u32 g_indeg[FUZZ_MAX_N];
static t_u32 g_work[FUZZ_MAX_N];
static t_u32 g_ready[FUZZ_MAX_N];
static t_u32 g_edge_from[FUZZ_MAX_E];
static t_u32 g_edge_to[FUZZ_MAX_E];
static t_u32 g_edge_next[FUZZ_MAX_E];
static t_u32 g_out[FUZZ_MAX_N];
static t_u32 g_ref[FUZZ_MAX_N];
static t_u32 g_adj[FUZZ_MAX_N][FUZZ_MAX_N];

/* Independent O(N^2) min-index Kahn oracle plus cycle-membership verifier. */
static t_i32 oracle_check(const t_u32 *ids, t_u32 n, const t_u32 *ef,
                        const t_u32 *et, t_u32 ne, t_topo_status_t got_rc,
                        const t_u32 *got_out, t_u32 got_len, t_u32 got_cyc)
{
    t_u32 indeg[FUZZ_MAX_N];
    t_bool done[FUZZ_MAX_N];
    t_u32 ref_len = 0U;
    t_u32 i;
    t_u32 j;

    for (i = 0U; i < n; ++i) {
        indeg[i] = 0U;
        done[i] = T_FALSE;
        for (j = 0U; j < n; ++j) {
            g_adj[i][j] = 0U;
        }
    }
    for (i = 0U; i < ne; ++i) {
        t_u32 u = ef[i];
        t_u32 v = et[i];
        g_adj[u][v] += 1U;
        indeg[v] += 1U;
    }

    for (j = 0U; j < n; ++j) {
        t_u32 pick = n;
        for (i = 0U; i < n; ++i) {
            if ((done[i] == T_FALSE) && (indeg[i] == 0U)) {
                pick = i;
                break;
            }
        }
        if (pick == n) {
            break;
        }
        done[pick] = T_TRUE;
        g_ref[ref_len] = ids[pick];
        ref_len += 1U;
        for (i = 0U; i < n; ++i) {
            if (g_adj[pick][i] > 0U) {
                indeg[i] -= g_adj[pick][i];
            }
        }
    }

    if (ref_len == n) {
        if ((got_rc != T_TOPO_OK) || (got_len != n)) {
            return 1;
        }
        for (i = 0U; i < n; ++i) {
            if (got_out[i] != g_ref[i]) {
                return 2;
            }
        }
        return 0;
    }

    if ((got_rc != T_TOPO_CYCLE) || (got_len != 0U)) {
        return 3;
    }
    {
        t_u32 c_idx = n;
        t_bool reach[FUZZ_MAX_N];
        t_u32 r;

        for (i = 0U; i < n; ++i) {
            reach[i] = T_FALSE;
            if (ids[i] == got_cyc) {
                c_idx = i;
            }
        }
        if (c_idx == n) {
            return 4;
        }
        for (i = 0U; i < n; ++i) {
            if (g_adj[c_idx][i] > 0U) {
                reach[i] = T_TRUE;
            }
        }
        for (r = 1U; r < n; ++r) {
            for (i = 0U; i < n; ++i) {
                if (reach[i] == T_TRUE) {
                    for (j = 0U; j < n; ++j) {
                        if (g_adj[i][j] > 0U) {
                            reach[j] = T_TRUE;
                        }
                    }
                }
            }
        }
        if (reach[c_idx] != T_TRUE) {
            return 5;
        }
    }
    return 0;
}

static t_i32 run_trial(const t_u8 *data, size_t size)
{
    t_u32 ids[FUZZ_MAX_N];
    t_u32 ef[FUZZ_MAX_E];
    t_u32 et[FUZZ_MAX_E];
    t_topo_buf_t buf;
    t_topo_t g;
    t_u32 raw_n;
    t_u32 uniq_n = 0U;
    t_u32 ne = 0U;
    t_u32 i;
    t_u32 len = 0U;
    t_u32 cyc = 0U;
    t_topo_status_t rc;
    size_t pos = 0U;

    if ((data == NULL) || (size == 0U)) {
        return 0;
    }
    raw_n = ((t_u32)(data[pos] & 0xFFU)) % ((t_u32)FUZZ_MAX_N + 1U);
    pos += 1U;
    if (pos < size) {
        ne = ((t_u32)(data[pos] & 0xFFU)) % ((t_u32)FUZZ_MAX_E + 1U);
        pos += 1U;
    }

    buf.node_ids = g_node_ids;
    buf.id_slots = g_id_slots;
    buf.head = g_head;
    buf.indeg = g_indeg;
    buf.work_indeg = g_work;
    buf.ready = g_ready;
    buf.edge_from = g_edge_from;
    buf.edge_to = g_edge_to;
    buf.edge_next = g_edge_next;

    if (t_topo_init(&g, &buf, (t_u32)FUZZ_MAX_N, (t_u32)FUZZ_MAX_E) != T_TOPO_OK) {
        return 10;
    }

    for (i = 0U; i < raw_n; ++i) {
        t_u32 id = ((pos < size) ? (t_u32)(data[pos] & 0xFFU) : i) + 1U;
        t_bool dup = T_FALSE;
        t_u32 k;
        if (pos < size) {
            pos += 1U;
        }
        if (t_topo_add_node(&g, id) != T_TOPO_OK) {
            return 11;
        }
        for (k = 0U; k < uniq_n; ++k) {
            if (ids[k] == id) {
                dup = T_TRUE;
            }
        }
        if (dup == T_FALSE) {
            ids[uniq_n] = id;
            uniq_n += 1U;
        }
    }

    if (uniq_n == 0U) {
        ne = 0U;
    }
    for (i = 0U; i < ne; ++i) {
        t_u32 b0 = (pos < size) ? (t_u32)(data[pos] & 0xFFU) : i;
        t_u32 b1;
        if (pos < size) {
            pos += 1U;
        }
        b1 = (pos < size) ? (t_u32)(data[pos] & 0xFFU) : (i + 1U);
        if (pos < size) {
            pos += 1U;
        }
        ef[i] = b0 % uniq_n;
        et[i] = b1 % uniq_n;
        if (t_topo_add_edge(&g, ids[ef[i]], ids[et[i]]) != T_TOPO_OK) {
            return 12;
        }
    }

    rc = t_topo_sort(&g, g_out, (t_u32)FUZZ_MAX_N, &len, &cyc);
    return oracle_check(ids, uniq_n, ef, et, ne, rc, g_out, len, cyc);
}

t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size)
{
    t_i32 r = run_trial(data, size);
    t_assert((r == 0) ? T_TRUE : T_FALSE);
    return 0;
}

t_u32 t_topo_fuzz_model(t_u32 seed, t_u32 steps)
{
    t_u32 state = seed;
    t_u32 i;
    t_u8 buf[164];

    for (i = 0U; i < steps; ++i) {
        t_u32 nb;
        t_u32 j;
        state = t_wrap_add_u32(t_wrap_mul_u32(state, (t_u32)1664525UL),
                               (t_u32)1013904223UL);
        nb = ((state >> 24U) & 0x7FU) + 2U;
        for (j = 0U; j < nb; ++j) {
            state = t_wrap_add_u32(t_wrap_mul_u32(state, (t_u32)1664525UL),
                                   (t_u32)1013904223UL);
            buf[j] = (t_u8)((state >> 16U) & 0xFFU);
        }
        if (run_trial(buf, (size_t)nb) != 0) {
            return i + 1U;
        }
    }
    return 0U;
}
