/*
 * Host driver for TestVecWorklist (CP 7.6): a depth-first walk of a
 * 10 000-node graph with 40 000 edges, with no recursion, on a generated
 * vec of wl_frame_t (625 pages of 16 frames = 10 000 frames, all
 * resident). Each popped frame follows its next unvisited edge: it pushes
 * itself back with the edge advanced, then the child, exactly the order a
 * recursive walk visits. argv[1] picks the graph:
 *   chain - node i's first edge is i -> i + 1 and the other 30 001 edges
 *           are pseudo-random: the preorder is 0, 1, ..., 9999 and the
 *           worklist reaches its full capacity of 10 000 frames;
 *   random - all 40 000 edges pseudo-random (node 0 reaches everything
 *           through a shuffled spanning chain placed last in each list):
 *           the preorder must equal an oracle walk on a plain array.
 * It prints "key value" lines the Go test checks.
 */
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "wl_vec.h"

enum { NODES = 10000, EDGES = 40000 };

void t_assert(t_bool ok)
{
    if (!ok) {
        abort();
    }
}

void t_hot_assert(t_bool ok)
{
    t_assert(ok);
}

void t_emit_u32(const char *tag, t_u32 val)
{
    (void)tag;
    (void)val;
}

static wl_vec_t wl;
static t_page_space_t space;
static t_page_entry_t table[WL_VEC_PAGES];
static t_u32 first[NODES + 1];
static t_u32 adj[EDGES];
static t_u32 deg[NODES];
static t_u32 src[EDGES];
static t_u32 dst[EDGES];
static unsigned char seen[NODES];
static t_u32 order[NODES];
static t_u32 oracle[NODES];
static wl_frame_t ostack[NODES];
static t_u32 perm[NODES];
static t_u32 lcg = 12345U;

/* High bits of an LCG (the low bits have short periods). */
static t_u32 rnd(t_u32 n)
{
    lcg = lcg * 1664525U + 1013904223U;
    return (lcg >> 8) % n;
}

/* Build adjacency lists (CSR) from src/dst in insertion order. */
static void build(void)
{
    t_u32 i;
    t_u32 fill[NODES];

    memset(deg, 0, sizeof deg);
    for (i = 0U; i < EDGES; ++i) {
        deg[src[i]]++;
    }
    first[0] = 0U;
    for (i = 0U; i < NODES; ++i) {
        first[i + 1U] = first[i] + deg[i];
        fill[i] = first[i];
    }
    for (i = 0U; i < EDGES; ++i) {
        adj[fill[src[i]]++] = dst[i];
    }
}

static void graph_chain(void)
{
    t_u32 e = 0U;
    t_u32 i;

    for (i = 0U; i + 1U < NODES; ++i) {
        src[e] = i;
        dst[e] = i + 1U;
        e++;
    }
    while (e < EDGES) {
        src[e] = rnd(NODES);
        dst[e] = rnd(NODES);
        e++;
    }
    build();
}

static void graph_random(void)
{
    t_u32 e = 0U;
    t_u32 i;

    for (i = 0U; i < NODES; ++i) {
        perm[i] = i;
    }
    for (i = NODES - 1U; i > 1U; --i) {
        t_u32 j = 1U + rnd(i);
        t_u32 t = perm[i];
        perm[i] = perm[j];
        perm[j] = t;
    }
    while (e < EDGES - (NODES - 1U)) {
        src[e] = rnd(NODES);
        dst[e] = rnd(NODES);
        e++;
    }
    for (i = 0U; i + 1U < NODES; ++i) {
        src[e] = perm[i];
        dst[e] = perm[i + 1U];
        e++;
    }
    build();
}

/* The walk on the generated vector. Returns the final status. */
static int walk(t_u32 *visited, t_u32 *max_depth)
{
    wl_frame_t f;
    wl_frame_t c;
    wl_vec_status_t st;
    t_u32 n = 0U;

    memset(seen, 0, sizeof seen);
    *max_depth = 0U;
    if (t_page_space_init(&space, WL_VEC_PAGES, table, WL_VEC_PAGES, &T_PAGE_OPS_NONE) != T_PAGE_OK
        || wl_vec_init(&wl, &space) != WL_VEC_OK) {
        return -1;
    }
    f.node = 0U;
    f.edge = first[0];
    seen[0] = 1U;
    order[n++] = 0U;
    st = wl_vec_push(&wl, &f);
    while (st == WL_VEC_OK && wl_vec_len(&wl) > 0U) {
        if (wl_vec_len(&wl) > *max_depth) {
            *max_depth = wl_vec_len(&wl);
        }
        st = wl_vec_pop(&wl, &f);
        while (st == WL_VEC_OK && f.edge < first[f.node + 1U] && seen[adj[f.edge]] != 0U) {
            f.edge++;
        }
        if (st == WL_VEC_OK && f.edge < first[f.node + 1U]) {
            c.node = adj[f.edge];
            c.edge = first[c.node];
            seen[c.node] = 1U;
            order[n++] = c.node;
            f.edge++;
            st = wl_vec_push(&wl, &f);
            if (st == WL_VEC_OK) {
                st = wl_vec_push(&wl, &c);
            }
        }
    }
    *visited = n;
    return (int)st;
}

/* The oracle: the same walk on a plain array. */
static t_u32 walk_oracle(void)
{
    t_u32 top = 0U;
    t_u32 n = 0U;

    memset(seen, 0, sizeof seen);
    ostack[top].node = 0U;
    ostack[top].edge = first[0];
    top++;
    seen[0] = 1U;
    oracle[n++] = 0U;
    while (top > 0U) {
        wl_frame_t *f = &ostack[top - 1U];

        while (f->edge < first[f->node + 1U] && seen[adj[f->edge]] != 0U) {
            f->edge++;
        }
        if (f->edge < first[f->node + 1U]) {
            t_u32 c = adj[f->edge];

            f->edge++;
            seen[c] = 1U;
            oracle[n++] = c;
            ostack[top].node = c;
            ostack[top].edge = first[c];
            top++;
        } else {
            top--;
        }
    }
    return n;
}

int main(int argc, char **argv)
{
    t_u32 visited = 0U;
    t_u32 depth = 0U;
    t_u32 i;
    t_u32 ok = 0U;
    t_u32 pins = 0U;
    int st;

    if (argc != 2 || (strcmp(argv[1], "chain") != 0 && strcmp(argv[1], "random") != 0)) {
        printf("usage: vec_worklist chain|random\n");
        return 2;
    }
    if (strcmp(argv[1], "chain") == 0) {
        graph_chain();
    } else {
        graph_random();
    }
    st = walk(&visited, &depth);
    if (strcmp(argv[1], "chain") == 0) {
        for (i = 0U; i < visited; ++i) {
            ok += (order[i] == i) ? 1U : 0U;
        }
    } else {
        t_u32 n = walk_oracle();

        for (i = 0U; i < visited && i < n; ++i) {
            ok += (order[i] == oracle[i]) ? 1U : 0U;
        }
        printf("oracle %lu\n", (unsigned long)n);
    }
    for (i = 0U; i < WL_VEC_PAGES; ++i) {
        pins += table[i].pins;
    }
    printf("status %d\n", st);
    printf("cap %lu\n", (unsigned long)wl_vec_cap(&wl));
    printf("edges %lu\n", (unsigned long)first[NODES]);
    printf("visited %lu\n", (unsigned long)visited);
    printf("in_order %lu\n", (unsigned long)ok);
    printf("max_depth %lu\n", (unsigned long)depth);
    printf("left %lu\n", (unsigned long)wl_vec_len(&wl));
    printf("pins %lu\n", (unsigned long)pins);
    return 0;
}
