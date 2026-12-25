/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_topo.h"
#include "t_map_u32.h"

/* Compute floor(log2(max_nodes)) for 1 <= max_nodes <= 16384 (exact heap depth). */
static t_u32 topo_heap_depth(t_u32 max_nodes)
{
    t_u32 d = 0U;
    t_u32 v = max_nodes;
    t_u32 step;

    t_assert((max_nodes >= 1U) ? T_TRUE : T_FALSE);
    for (step = 0U; (step < 15U) && (v > 1U); ++step) {
        v = v >> 1U;
        d += 1U;
    }
    return d;
}

/* Return T_TRUE when buf has non-NULL pointers for all required arrays. */
static t_bool topo_buf_ok(const t_topo_buf_t *buf, t_u32 max_edges)
{
    t_bool ok = T_FALSE;

    t_assert((max_edges <= (t_u32)T_TOPO_MAX_EDGES_LIMIT) ? T_TRUE : T_FALSE);
    if ((buf != NULL) && (buf->node_ids != NULL) && (buf->id_slots != NULL) &&
        (buf->head != NULL) && (buf->indeg != NULL) &&
        (buf->work_indeg != NULL) && (buf->ready != NULL)) {
        if ((max_edges == 0U) ||
            ((buf->edge_from != NULL) && (buf->edge_to != NULL) &&
             (buf->edge_next != NULL))) {
            ok = T_TRUE;
        }
    }
    return ok;
}

/* Return T_TRUE when g is an initialized graph with consistent counts. */
static t_bool topo_valid(const t_topo_t *g)
{
    t_bool ok = T_FALSE;

    if ((g != NULL) && (g->max_nodes >= 1U) &&
        (g->max_nodes <= (t_u32)T_TOPO_MAX_NODES_LIMIT) &&
        (g->max_edges <= (t_u32)T_TOPO_MAX_EDGES_LIMIT)) {
        t_u32 sc = t_topo_slot_cap(g->max_nodes);
        t_u32 hd = topo_heap_depth(g->max_nodes);
        t_assert((sc >= (2U * g->max_nodes)) ? T_TRUE : T_FALSE);
        if ((g->slot_cap == sc) && (g->heap_depth == hd) &&
            (g->node_count <= g->max_nodes) &&
            (g->edge_count <= g->max_edges) &&
            (topo_buf_ok(&g->buf, g->max_edges) == T_TRUE)) {
            ok = T_TRUE;
        }
    }
    return ok;
}

/*
 * Locate id in the open-addressing slot table. Load factor <= 1/2 guarantees
 * an empty slot within node_count + 1 steps.
 */
static t_bool topo_find_slot(const t_topo_t *g, t_u32 id, t_u32 *out_slot,
                             t_u32 *out_idx)
{
    t_u32 mask = g->slot_cap - 1U;
    t_u32 slot = t_map_u32_hash(id) & mask;
    t_u32 limit = g->node_count + 1U;
    t_u32 step;
    t_bool done = T_FALSE;
    t_bool found = T_FALSE;

    t_assert((limit <= g->slot_cap) ? T_TRUE : T_FALSE);
    for (step = 0U; (step < limit) && (done == T_FALSE); ++step) {
        t_u32 entry = g->buf.id_slots[slot];
        if (entry == 0U) {
            *out_slot = slot;
            done = T_TRUE;
        } else {
            t_u32 idx = entry - 1U;
            t_assert((idx < g->node_count) ? T_TRUE : T_FALSE);
            if (g->buf.node_ids[idx] == id) {
                *out_slot = slot;
                *out_idx = idx;
                found = T_TRUE;
                done = T_TRUE;
            } else {
                slot = (slot + 1U) & mask;
            }
        }
    }
    t_assert((done == T_TRUE) ? T_TRUE : T_FALSE);
    return found;
}

/* Push node index idx into the min-heap stored in g->buf.ready. */
static void topo_heap_push(t_topo_t *g, t_u32 *ready_len, t_u32 idx)
{
    t_u32 pos = *ready_len;
    t_u32 step;
    t_bool done = T_FALSE;

    t_assert((pos < g->node_count) ? T_TRUE : T_FALSE);
    g->buf.ready[pos] = idx;
    *ready_len = pos + 1U;
    for (step = 0U; (step < g->heap_depth) && (pos > 0U) && (done == T_FALSE);
         ++step) {
        t_u32 parent = (pos - 1U) >> 1U;
        t_u32 pv = g->buf.ready[parent];
        t_u32 cv = g->buf.ready[pos];
        if (cv < pv) {
            g->buf.ready[parent] = cv;
            g->buf.ready[pos] = pv;
            pos = parent;
        } else {
            done = T_TRUE;
        }
    }
}

/* Pop and return the minimum node index from the min-heap ready worklist. */
static t_u32 topo_heap_pop(t_topo_t *g, t_u32 *ready_len)
{
    t_u32 top;
    t_u32 nlen;

    t_assert((*ready_len > 0U) ? T_TRUE : T_FALSE);
    top = g->buf.ready[0];
    nlen = *ready_len - 1U;
    *ready_len = nlen;
    if (nlen > 0U) {
        t_u32 pos = 0U;
        t_u32 step;
        t_bool done = T_FALSE;

        g->buf.ready[0] = g->buf.ready[nlen];
        for (step = 0U; (step < g->heap_depth) && (done == T_FALSE); ++step) {
            t_u32 left = (pos << 1U) + 1U;
            if (left >= nlen) {
                done = T_TRUE;
            } else {
                t_u32 best = left;
                t_u32 right = left + 1U;
                if ((right < nlen) &&
                    (g->buf.ready[right] < g->buf.ready[left])) {
                    best = right;
                }
                if (g->buf.ready[best] < g->buf.ready[pos]) {
                    t_u32 tmp = g->buf.ready[pos];
                    g->buf.ready[pos] = g->buf.ready[best];
                    g->buf.ready[best] = tmp;
                    pos = best;
                } else {
                    done = T_TRUE;
                }
            }
        }
    }
    return top;
}

/*
 * Deterministically identify a node lying on a directed cycle when Kahn's
 * algorithm terminates with emitted < node_count.
 *
 * Every unemitted node (work_indeg > 0) has at least one incoming edge from
 * another unemitted node. Recording the smallest-index unemitted predecessor
 * pred[v] (reusing ready[]) in one flat edge pass defines a total map on the
 * unemitted set of size rem = node_count - emitted; walking rem backward steps
 * from the first unemitted node lands on a periodic cycle of pred, hence a
 * guaranteed cycle member.
 */
static t_u32 topo_find_cycle_member(t_topo_t *g, t_u32 emitted)
{
    t_u32 n = g->node_count;
    t_u32 rem = n - emitted;
    t_u32 u;
    t_u32 e;
    t_u32 cur = n;
    t_u32 k;

    t_assert((emitted < n) ? T_TRUE : T_FALSE);
    for (u = 0U; u < n; ++u) {
        g->buf.ready[u] = n;
        if ((cur == n) && (g->buf.work_indeg[u] > 0U)) {
            cur = u;
        }
    }
    for (e = 0U; e < g->edge_count; ++e) {
        t_u32 from = g->buf.edge_from[e];
        t_u32 to = g->buf.edge_to[e];
        if ((g->buf.work_indeg[from] > 0U) &&
            ((g->buf.ready[to] == n) || (from < g->buf.ready[to]))) {
            g->buf.ready[to] = from;
        }
    }
    t_assert((cur < n) ? T_TRUE : T_FALSE);
    for (k = 0U; k < rem; ++k) {
        t_u32 prev = g->buf.ready[cur];
        t_assert((prev < n) ? T_TRUE : T_FALSE);
        cur = prev;
    }
    return g->buf.node_ids[cur];
}

/* Emit one sorted node id to out_ids or out_vec. */
static t_topo_status_t topo_emit_id(t_u32 *out_ids, t_vec_t *out_vec,
                                    t_u32 emitted, t_u32 id)
{
    t_topo_status_t st = T_TOPO_OK;

    t_assert(((out_ids != NULL) || (out_vec != NULL)) ? T_TRUE : T_FALSE);
    if (out_ids != NULL) {
        out_ids[emitted] = id;
    } else if (out_vec != NULL) {
        if (t_vec_push(out_vec, &id) != T_VEC_OK) {
            st = T_TOPO_ERR_ARG;
        }
    } else {
        st = T_TOPO_ERR_ARG;
    }
    return st;
}

/* Copy every indegree to its working slot and queue the nodes without a
 * predecessor. Returns the length of the ready queue. */
static t_u32 topo_seed_ready(t_topo_t *g)
{
    t_u32 n = g->node_count;
    t_u32 ready_len = 0U;
    t_u32 i;

    t_assert((n <= g->max_nodes) ? T_TRUE : T_FALSE);
    for (i = 0U; i < n; ++i) {
        t_u32 d = g->buf.indeg[i];
        g->buf.work_indeg[i] = d;
        if (d == 0U) {
            /* Ascending insertion already satisfies min-heap order. */
            g->buf.ready[ready_len] = i;
            ready_len += 1U;
        }
    }
    return ready_len;
}

/*
 * Shared Kahn sort engine emitting either to out_ids or to out_vec.
 * A single flat worklist loop runs at most (node_count + edge_count) steps,
 * processing either one outgoing-edge relaxation or one ready-node pop per
 * step: O((N + E) log N) time with zero triple-nested loops.
 */
static t_topo_status_t topo_sort_core(t_topo_t *g, t_u32 *out_ids,
                                      t_vec_t *out_vec, t_u32 *out_len,
                                      t_u32 *cycle_node)
{
    t_u32 n = g->node_count;
    t_u32 limit = n + g->edge_count;
    t_u32 ready_len = topo_seed_ready(g);
    t_u32 emitted = 0U;
    t_u32 cur_edge = 0U;
    t_u32 step;
    t_bool done = T_FALSE;
    t_topo_status_t st = T_TOPO_OK;

    for (step = 0U; (step < limit) && (done == T_FALSE) && (st == T_TOPO_OK);
         ++step) {
        if (cur_edge != 0U) {
            t_u32 idx = cur_edge - 1U;
            t_u32 v = g->buf.edge_to[idx];
            t_u32 deg = g->buf.work_indeg[v];
            t_assert((deg > 0U) ? T_TRUE : T_FALSE);
            deg -= 1U;
            g->buf.work_indeg[v] = deg;
            if (deg == 0U) {
                topo_heap_push(g, &ready_len, v);
            }
            cur_edge = g->buf.edge_next[idx];
        } else if ((emitted < n) && (ready_len > 0U)) {
            t_u32 u = topo_heap_pop(g, &ready_len);
            st = topo_emit_id(out_ids, out_vec, emitted, g->buf.node_ids[u]);
            if (st == T_TOPO_OK) {
                emitted += 1U;
                cur_edge = g->buf.head[u];
            }
        } else {
            done = T_TRUE;
        }
    }
    if (st != T_TOPO_OK) {
        if (out_len != NULL) {
            *out_len = 0U;
        }
    } else if (emitted < n) {
        t_u32 member = topo_find_cycle_member(g, emitted);
        if (out_len != NULL) {
            *out_len = 0U;
        }
        if (cycle_node != NULL) {
            *cycle_node = member;
        }
        st = T_TOPO_CYCLE;
    } else {
        if (out_len != NULL) {
            *out_len = emitted;
        }
    }
    return st;
}

t_u32 t_topo_slot_cap(t_u32 max_nodes)
{
    t_u32 cap = 0U;

    if ((max_nodes >= 1U) && (max_nodes <= (t_u32)T_TOPO_MAX_NODES_LIMIT)) {
        t_u32 need = max_nodes * 2U;
        t_u32 step;
        cap = 2U;
        for (step = 0U; (step < 15U) && (cap < need); ++step) {
            cap = cap << 1U;
        }
        t_assert((cap >= need) ? T_TRUE : T_FALSE);
    }
    return cap;
}

t_topo_status_t t_topo_init(t_topo_t *g, const t_topo_buf_t *buf,
                            t_u32 max_nodes, t_u32 max_edges)
{
    t_topo_status_t st = T_TOPO_ERR_ARG;
    t_u32 sc = t_topo_slot_cap(max_nodes);

    if ((g != NULL) && (sc > 0U) &&
        (max_edges <= (t_u32)T_TOPO_MAX_EDGES_LIMIT) &&
        (topo_buf_ok(buf, max_edges) == T_TRUE)) {
        t_assert((sc >= (2U * max_nodes)) ? T_TRUE : T_FALSE);
        g->buf = *buf;
        g->max_nodes = max_nodes;
        g->max_edges = max_edges;
        g->slot_cap = sc;
        g->heap_depth = topo_heap_depth(max_nodes);
        g->node_count = 0U;
        g->edge_count = 0U;
        if (sc >= 4U) {
            t_u32 groups = sc >> 2U;
            t_u32 i;
            for (i = 0U; i < groups; ++i) {
                t_u32 base = i << 2U;
                g->buf.id_slots[base] = 0U;
                g->buf.id_slots[base + 1U] = 0U;
                g->buf.id_slots[base + 2U] = 0U;
                g->buf.id_slots[base + 3U] = 0U;
            }
        } else {
            g->buf.id_slots[0] = 0U;
            g->buf.id_slots[1] = 0U;
        }
        st = T_TOPO_OK;
    }
    return st;
}

t_topo_status_t t_topo_add_node(t_topo_t *g, t_u32 id)
{
    t_topo_status_t st = T_TOPO_ERR_ARG;

    if (topo_valid(g) == T_TRUE) {
        t_u32 slot = 0U;
        t_u32 idx = 0U;
        if (topo_find_slot(g, id, &slot, &idx) == T_TRUE) {
            st = T_TOPO_OK;
        } else if (g->node_count >= g->max_nodes) {
            st = T_TOPO_FULL;
        } else {
            t_u32 n = g->node_count;
            t_assert((slot < g->slot_cap) ? T_TRUE : T_FALSE);
            g->buf.node_ids[n] = id;
            g->buf.head[n] = 0U;
            g->buf.indeg[n] = 0U;
            g->buf.id_slots[slot] = n + 1U;
            g->node_count = n + 1U;
            st = T_TOPO_OK;
        }
    }
    return st;
}

t_topo_status_t t_topo_add_edge(t_topo_t *g, t_u32 from, t_u32 to)
{
    t_topo_status_t st = T_TOPO_ERR_ARG;

    if (topo_valid(g) == T_TRUE) {
        t_u32 su = 0U;
        t_u32 sv = 0U;
        t_u32 u = 0U;
        t_u32 v = 0U;
        if ((topo_find_slot(g, from, &su, &u) == T_FALSE) ||
            (topo_find_slot(g, to, &sv, &v) == T_FALSE)) {
            st = T_TOPO_UNKNOWN_NODE;
        } else if (g->edge_count >= g->max_edges) {
            st = T_TOPO_FULL;
        } else {
            t_u32 e = g->edge_count;
            t_assert((u < g->node_count) ? T_TRUE : T_FALSE);
            t_assert((v < g->node_count) ? T_TRUE : T_FALSE);
            g->buf.edge_from[e] = u;
            g->buf.edge_to[e] = v;
            g->buf.edge_next[e] = g->buf.head[u];
            g->buf.head[u] = e + 1U;
            g->buf.indeg[v] += 1U;
            g->edge_count = e + 1U;
            st = T_TOPO_OK;
        }
    }
    return st;
}

t_topo_status_t t_topo_sort(t_topo_t *g, t_u32 *out_ids, t_u32 out_cap,
                            t_u32 *out_len, t_u32 *cycle_node)
{
    t_topo_status_t st = T_TOPO_ERR_ARG;

    if ((topo_valid(g) == T_TRUE) && (out_len != NULL) &&
        ((out_ids != NULL) || (out_cap == 0U))) {
        t_assert((g->node_count <= g->max_nodes) ? T_TRUE : T_FALSE);
        if (out_cap < g->node_count) {
            *out_len = 0U;
            st = T_TOPO_FULL;
        } else if (g->node_count == 0U) {
            *out_len = 0U;
            st = T_TOPO_OK;
        } else {
            st = topo_sort_core(g, out_ids, NULL, out_len, cycle_node);
        }
    }
    return st;
}

t_topo_status_t t_topo_sort_vec(t_topo_t *g, t_vec_t *out_vec,
                                t_u32 *cycle_node)
{
    t_topo_status_t st = T_TOPO_ERR_ARG;

    if ((topo_valid(g) == T_TRUE) && (out_vec != NULL) &&
        (t_vec_reserve(out_vec, 0U) == T_VEC_OK)) {
        t_assert((g->node_count <= g->max_nodes) ? T_TRUE : T_FALSE);
        if (t_vec_cap(out_vec) < g->node_count) {
            st = T_TOPO_FULL;
        } else if (t_vec_clear(out_vec) != T_VEC_OK) {
            st = T_TOPO_ERR_ARG;
        } else if (g->node_count == 0U) {
            st = T_TOPO_OK;
        } else {
            st = topo_sort_core(g, NULL, out_vec, NULL, cycle_node);
            if ((st != T_TOPO_OK) && (t_vec_clear(out_vec) != T_VEC_OK)) {
                st = T_TOPO_ERR_ARG; /* the epoch is spent, so ids are left in out_vec */
            }
        }
    }
    return st;
}

t_u32 t_topo_node_count(const t_topo_t *g)
{
    t_u32 n = 0U;

    if (topo_valid(g) == T_TRUE) {
        n = g->node_count;
    }
    return n;
}

t_u32 t_topo_edge_count(const t_topo_t *g)
{
    t_u32 e = 0U;

    if (topo_valid(g) == T_TRUE) {
        e = g->edge_count;
    }
    return e;
}
