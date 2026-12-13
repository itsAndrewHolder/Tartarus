/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_arena.h"

/*
 * CBMC proofs for t_arena (CP 7.2, 7.3). L5 runs them with bounds, pointer and
 * signed/unsigned overflow checks, so "no t_u32 operation wraps" is checked
 * on every path, for every n, every align and every size up to STORE_CAP
 * (8192, two maximum alignments; CBMC 6.6 cannot flatten a 4 GiB store).
 * The code only ever compares and adds offsets relative to used and size,
 * so nothing in it depends on how large size is. The properties:
 *   - a block lies inside the buffer and *out == &buf[off];
 *   - off is a multiple of align, and the padding before it is below align;
 *   - a block never overlaps an earlier live block: it starts at or after
 *     the used value before the call, from any reachable used (the first
 *     block leaves used anywhere in 0..size), and a third block after a
 *     rewind starts at or after the second one's end;
 *   - a failed call changes nothing, sets *out to NULL, and NOMEM is
 *     returned only when the block really does not fit (spec computed here
 *     independently, with no subtraction that could wrap);
 *   - rewind(mark) restores used exactly and the next allocation gets the
 *     same block again; a mark ahead of used (after a reset, or after a
 *     rewind to an earlier mark) is refused and changes nothing;
 *   - alloc_zero clears every byte of its block.
 * Chain proofs (CP 7.3), over three chunks of symbolic sizes up to
 * CHUNK_CAP in a three-entry table:
 *   - the chain never holds more than max_chunks chunks: a fourth
 *     add_chunk is NOCHUNKS and changes nothing;
 *   - a block lies inside exactly one chunk: *out == &chunk_k[off] with
 *     off + n <= size_k, where (k, off) is the spec's placement (current
 *     chunk first, then the first later chunk that holds n);
 *   - no overlap across chunks: a later block is in a later chunk, or in
 *     the same chunk at or after the earlier block's end;
 *   - NOMEM exactly when no chunk from the current one on holds the block,
 *     in particular whenever n exceeds every chunk; nothing changes then;
 *   - used and remaining add up the chunks before the current one;
 *   - rewind to a mark taken in an earlier chunk restores the chunk, used
 *     and the next block exactly; a mark ahead of the position is refused.
 */

/* Buffer capacity for the symbolic-size proofs. */
enum { STORE_CAP = 8192 };

/* Buffer capacity for the alloc_zero proof (its loop is unwound). */
enum { ZERO_CAP = 24 };

/* Largest block the alloc_zero proof requests. */
enum { ZERO_MAX_N = 16 };

/* Capacity of each chunk in the chain proofs. */
enum { CHUNK_CAP = 48 };

/* Chunks in the chain proofs (also the descriptor table capacity). */
enum { N_CHUNKS = 3 };

/* The specification of a valid alignment, written independently. */
static t_bool spec_align_ok(t_u32 align)
{
    t_bool ok = T_FALSE;

    if ((align != 0U) && (align <= (t_u32)4096U) && ((align & (align - 1U)) == 0U)) {
        ok = T_TRUE;
    }
    return ok;
}

/* The specification of "n bytes at alignment align fit after used in size". */
static t_bool spec_fits(t_u32 used, t_u32 size, t_u32 n, t_u32 align)
{
    t_u32 rem = size - used;
    t_u32 pad = 0U;
    t_bool fits = T_FALSE;

    t_assert((used <= size) ? T_TRUE : T_FALSE);
    if ((used % align) != 0U) {
        pad = align - (used % align);
    }
    if (pad <= rem) {
        if (n <= (rem - pad)) {
            fits = T_TRUE;
        }
    }
    return fits;
}

/*
 * One allocation of symbolic n and align after a symbolic first block in an
 * arena of symbolic size: every outcome is checked against the spec.
 */
static void prove_alloc(void)
{
    static t_u8 store[STORE_CAP];
    t_arena_t a;
    t_u8 *p = NULL;
    t_u8 *q = NULL;
    t_u32 size = t_nondet_u32();
    t_u32 n0 = t_nondet_u32();
    t_u32 al0 = t_nondet_u32();
    t_u32 n = t_nondet_u32();
    t_u32 al = t_nondet_u32();
    t_u32 u0;
    t_u32 u1;
    t_bool fits;
    t_arena_status_t st0;
    t_arena_status_t st;

    t_assume((size <= (t_u32)STORE_CAP) ? T_TRUE : T_FALSE);
    t_assert((t_arena_init(&a, store, size) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    st0 = t_arena_alloc_aligned(&a, n0, al0, &p);
    u0 = t_arena_used(&a);
    t_assert((u0 <= size) ? T_TRUE : T_FALSE);
    t_assert(((st0 == T_ARENA_OK) == (p != NULL)) ? T_TRUE : T_FALSE);
    if (st0 == T_ARENA_OK) {
        t_assert(((n0 <= u0) && (p == &store[u0 - n0])) ? T_TRUE : T_FALSE);
    }

    fits = spec_fits(u0, size, n, (spec_align_ok(al) == T_TRUE) ? al : 1U);
    st = t_arena_alloc_aligned(&a, n, al, &q);
    u1 = t_arena_used(&a);
    t_assert((t_arena_remaining(&a) == (size - u1)) ? T_TRUE : T_FALSE);
    if ((n == 0U) || (spec_align_ok(al) == T_FALSE)) {
        t_assert((st == T_ARENA_ERR_ARG) ? T_TRUE : T_FALSE);
    } else if (fits == T_FALSE) {
        t_assert((st == T_ARENA_NOMEM) ? T_TRUE : T_FALSE);
    } else {
        t_assert((st == T_ARENA_OK) ? T_TRUE : T_FALSE);
    }
    if (st == T_ARENA_OK) {
        t_u32 off;

        t_assert(((n <= u1) && (u1 <= size)) ? T_TRUE : T_FALSE);
        off = u1 - n;
        /* Inside the buffer, aligned, minimal padding, after the first block. */
        t_assert((q == &store[off]) ? T_TRUE : T_FALSE);
        t_assert(((off % al) == 0U) ? T_TRUE : T_FALSE);
        t_assert(((off >= u0) && ((off - u0) < al)) ? T_TRUE : T_FALSE);
    } else {
        t_assert(((u1 == u0) && (q == NULL)) ? T_TRUE : T_FALSE);
    }
}

/* A chain: blocks 1 and 2, mark, block 3: each starts at or after the previous end. */
static void prove_chain(void)
{
    static t_u8 store[STORE_CAP];
    t_arena_t a;
    t_arena_mark_t m;
    t_u8 *p = NULL;
    t_u32 size = t_nondet_u32();
    t_u32 n[3];
    t_u32 al[3];
    t_u32 end[3];
    t_u32 i;

    t_assume((size <= (t_u32)STORE_CAP) ? T_TRUE : T_FALSE);
    t_assert((t_arena_init(&a, store, size) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    for (i = 0U; i < 3U; ++i) {
        n[i] = t_nondet_u32();
        al[i] = t_nondet_u32();
        if (i == 2U) {
            t_assert((t_arena_mark(&a, &m) == T_ARENA_OK) ? T_TRUE : T_FALSE);
        }
        end[i] = t_arena_used(&a);
        if (t_arena_alloc_aligned(&a, n[i], al[i], &p) == T_ARENA_OK) {
            t_assert(((t_arena_used(&a) - n[i]) >= end[i]) ? T_TRUE : T_FALSE);
            t_assert((p == &store[t_arena_used(&a) - n[i]]) ? T_TRUE : T_FALSE);
        }
    }
    /* Rewinding to the mark drops block 3 only; blocks 1 and 2 end at m. */
    t_assert((t_arena_rewind(&a, m) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    t_assert((t_arena_used(&a) == end[2]) ? T_TRUE : T_FALSE);
}

/* rewind(mark) restores used and re-issues the same block; stale marks are refused. */
static void prove_rewind(void)
{
    static t_u8 store[STORE_CAP];
    t_arena_t a;
    t_arena_mark_t m;
    t_arena_mark_t m2;
    t_u8 *p = NULL;
    t_u8 *q = NULL;
    t_u8 *r = NULL;
    t_u32 size = t_nondet_u32();
    t_u32 n1 = t_nondet_u32();
    t_u32 n2 = t_nondet_u32();
    t_u32 n3 = t_nondet_u32();
    t_u32 al = t_nondet_u32();
    t_u32 um;
    t_arena_status_t s2;

    t_assume((size <= (t_u32)STORE_CAP) ? T_TRUE : T_FALSE);
    t_assert((t_arena_init(&a, store, size) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    (void)t_arena_alloc(&a, n1, &p);
    t_assert((t_arena_mark(&a, &m) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    um = t_arena_used(&a);
    t_assert((m.used == um) ? T_TRUE : T_FALSE);
    s2 = t_arena_alloc_aligned(&a, n2, al, &q);
    (void)t_arena_alloc(&a, n3, &p);
    t_assert((t_arena_rewind(&a, m) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    t_assert((t_arena_used(&a) == um) ? T_TRUE : T_FALSE);
    t_assert(((s2 == t_arena_alloc_aligned(&a, n2, al, &r)) && (q == r)) ? T_TRUE : T_FALSE);
    /* A mark past m, then a rewind to m: the later mark is now ahead and refused. */
    t_assert((t_arena_mark(&a, &m2) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    t_assert((t_arena_rewind(&a, m) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    if (m2.used != um) {
        t_assert((t_arena_rewind(&a, m2) == T_ARENA_ERR_ARG) ? T_TRUE : T_FALSE);
    }
    t_assert((t_arena_used(&a) == um) ? T_TRUE : T_FALSE);

    t_assert((t_arena_reset(&a) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    t_assert((t_arena_used(&a) == 0U) ? T_TRUE : T_FALSE);
    if (um != 0U) {
        t_assert((t_arena_rewind(&a, m) == T_ARENA_ERR_ARG) ? T_TRUE : T_FALSE);
        t_assert((t_arena_used(&a) == 0U) ? T_TRUE : T_FALSE);
    }
}

/* alloc_zero clears every byte of its block, whatever the buffer held. */
static void prove_zero(void)
{
    t_u8 store[ZERO_CAP];
    t_arena_t a;
    t_u8 *p = NULL;
    t_u8 *q = NULL;
    t_u32 n0 = t_nondet_u32();
    t_u32 n = t_nondet_u32();
    t_u32 i;

    for (i = 0U; i < (t_u32)ZERO_CAP; ++i) {
        store[i] = t_nondet_u8();
    }
    t_assume((n <= (t_u32)ZERO_MAX_N) ? T_TRUE : T_FALSE);
    t_assert((t_arena_init(&a, store, (t_u32)ZERO_CAP) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    (void)t_arena_alloc_aligned(&a, n0, 1U, &p);
    if (t_arena_alloc_zero(&a, n, &q) == T_ARENA_OK) {
        for (i = 0U; i < n; ++i) {
            t_assert((q[i] == 0U) ? T_TRUE : T_FALSE);
        }
    }
}

/* Bad arguments and broken arenas are refused and change nothing. */
static void prove_args(void)
{
    static t_u8 store[16];
    t_arena_t a;
    t_arena_t bad;
    t_arena_mark_t m;
    t_u8 *p = &store[0];
    t_u32 n = t_nondet_u32();
    t_u32 big = t_nondet_u32();

    t_assert((t_arena_init(NULL, store, 16U) == T_ARENA_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_arena_init(&a, NULL, 16U) == T_ARENA_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_arena_init(&a, store, 16U) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    t_assert((t_arena_alloc(&a, n, NULL) == T_ARENA_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_arena_alloc(NULL, n, &p) == T_ARENA_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((p == NULL) ? T_TRUE : T_FALSE);
    t_assert((t_arena_mark(&a, NULL) == T_ARENA_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_arena_mark(NULL, &m) == T_ARENA_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_arena_reset(NULL) == T_ARENA_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_arena_used(NULL) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_arena_remaining(NULL) == 0U) ? T_TRUE : T_FALSE);
    m.chunk = 0U;
    m.used = 0U;
    t_assert((t_arena_rewind(NULL, m) == T_ARENA_ERR_ARG) ? T_TRUE : T_FALSE);

    /* A broken arena (used > size) is refused by every entry point. */
    bad = a;
    bad.used = big;
    t_assume((big > 16U) ? T_TRUE : T_FALSE);
    t_assert((t_arena_alloc(&bad, n, &p) == T_ARENA_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_arena_mark(&bad, &m) == T_ARENA_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_arena_rewind(&bad, m) == T_ARENA_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_arena_reset(&bad) == T_ARENA_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_arena_used(&bad) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_arena_remaining(&bad) == 0U) ? T_TRUE : T_FALSE);
    t_assert((bad.used == big) ? T_TRUE : T_FALSE);
}

/* T_TRUE when every field of a and b is equal ("nothing changed"). */
static t_bool arena_same(const t_arena_t *a, const t_arena_t *b)
{
    t_bool same = T_FALSE;

    if ((a->buf == b->buf) && (a->size == b->size) && (a->used == b->used)
        && (a->chunks == b->chunks) && (a->max_chunks == b->max_chunks)
        && (a->n_chunks == b->n_chunks) && (a->cur == b->cur)
        && (a->base == b->base) && (a->total == b->total)) {
        same = T_TRUE;
    }
    return same;
}

/*
 * The specification of where n bytes at alignment align go in a chain of
 * sizes sz[0 .. N_CHUNKS-1] whose position is (cur, used): the current
 * chunk if they fit after used, else offset 0 of the first later chunk
 * whose size is at least n. T_FALSE when there is no such place.
 */
static t_bool spec_place(const t_u32 *sz, t_u32 cur, t_u32 used, t_u32 n, t_u32 align,
                         t_u32 *k, t_u32 *off)
{
    t_bool found = T_FALSE;
    t_u32 j;

    if (spec_fits(used, sz[cur], n, align) == T_TRUE) {
        *k = cur;
        *off = used;
        if ((used % align) != 0U) {
            *off = used + (align - (used % align));
        }
        found = T_TRUE;
    }
    for (j = cur + 1U; j < (t_u32)N_CHUNKS; ++j) {
        if ((found == T_FALSE) && (n <= sz[j])) {
            *k = j;
            *off = 0U;
            found = T_TRUE;
        }
    }
    return found;
}

/* The chunk buffers of the chain proofs, by index. */
static t_u8 chain_c0[CHUNK_CAP];
static t_u8 chain_c1[CHUNK_CAP];
static t_u8 chain_c2[CHUNK_CAP];

/* Buffer of chunk k (k < N_CHUNKS). */
static t_u8 *chain_buf(t_u32 k)
{
    t_u8 *b = chain_c2;

    if (k == 0U) {
        b = chain_c0;
    } else if (k == 1U) {
        b = chain_c1;
    } else {
        b = chain_c2;
    }
    return b;
}

/*
 * Build a full three-chunk chain with symbolic sizes sz[k] <= CHUNK_CAP in
 * table; a fourth chunk is refused with NOCHUNKS and changes nothing.
 */
static void chain_build(t_arena_t *a, t_arena_chunk_t *table, t_u32 *sz)
{
    t_arena_t before;
    t_u32 k;

    t_assert((t_arena_init_chain(a, table, (t_u32)N_CHUNKS) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    for (k = 0U; k < (t_u32)N_CHUNKS; ++k) {
        sz[k] = t_nondet_u32();
        t_assume((sz[k] <= (t_u32)CHUNK_CAP) ? T_TRUE : T_FALSE);
        t_assert((t_arena_add_chunk(a, chain_buf(k), sz[k]) == T_ARENA_OK) ? T_TRUE : T_FALSE);
        t_assert((a->n_chunks == (k + 1U)) ? T_TRUE : T_FALSE);
    }
    before = *a;
    t_assert((t_arena_add_chunk(a, chain_c0, 1U) == T_ARENA_NOCHUNKS) ? T_TRUE : T_FALSE);
    t_assert((arena_same(a, &before) == T_TRUE) ? T_TRUE : T_FALSE);
    t_assert((a->n_chunks <= a->max_chunks) ? T_TRUE : T_FALSE);
    t_assert((t_arena_remaining(a) == ((sz[0] + sz[1]) + sz[2])) ? T_TRUE : T_FALSE);
}

/* Sizes of chunks 0 .. k-1 added up (k <= N_CHUNKS). */
static t_u32 spec_base(const t_u32 *sz, t_u32 k)
{
    t_u32 b = 0U;
    t_u32 j;

    for (j = 0U; j < k; ++j) {
        b = b + sz[j];
    }
    return b;
}

/*
 * Two allocations of symbolic n and align in a full chain: each lands
 * where the spec says, inside one chunk, the second never overlaps the
 * first, and a failure is NOMEM exactly when the spec finds no place.
 */
static void prove_chunks_alloc(void)
{
    t_arena_chunk_t table[N_CHUNKS];
    t_u32 sz[N_CHUNKS];
    t_arena_t a;
    t_arena_t before;
    t_u8 *p = NULL;
    t_u32 i;
    t_u32 k = 0U;
    t_u32 off = 0U;
    t_u32 pk = 0U;
    t_u32 pend = 0U;
    t_bool have_p = T_FALSE;

    chain_build(&a, table, sz);
    for (i = 0U; i < 2U; ++i) {
        t_u32 n = t_nondet_u32();
        t_u32 al = t_nondet_u32();
        t_bool fits;
        t_arena_status_t st;

        t_assume((spec_align_ok(al) == T_TRUE) ? T_TRUE : T_FALSE);
        t_assume((n != 0U) ? T_TRUE : T_FALSE);
        fits = spec_place(sz, a.cur, a.used, n, al, &k, &off);
        before = a;
        st = t_arena_alloc_aligned(&a, n, al, &p);
        if (fits == T_TRUE) {
            t_assert((st == T_ARENA_OK) ? T_TRUE : T_FALSE);
            /* Inside exactly one chunk, where the spec puts it. */
            t_assert(((off <= sz[k]) && (n <= (sz[k] - off))) ? T_TRUE : T_FALSE);
            t_assert((p == &chain_buf(k)[off]) ? T_TRUE : T_FALSE);
            t_assert(((a.cur == k) && (a.used == (off + n))) ? T_TRUE : T_FALSE);
            t_assert((t_arena_used(&a) == (spec_base(sz, k) + off + n)) ? T_TRUE : T_FALSE);
            /* No overlap with the earlier block. */
            if (have_p == T_TRUE) {
                t_assert(((k > pk) || ((k == pk) && (off >= pend))) ? T_TRUE : T_FALSE);
            }
            have_p = T_TRUE;
            pk = k;
            pend = off + n;
        } else {
            t_assert(((st == T_ARENA_NOMEM) && (p == NULL)) ? T_TRUE : T_FALSE);
            t_assert((arena_same(&a, &before) == T_TRUE) ? T_TRUE : T_FALSE);
        }
        t_assert((t_arena_remaining(&a) == (((sz[0] + sz[1]) + sz[2]) - t_arena_used(&a)))
                 ? T_TRUE : T_FALSE);
    }
}

/* A request larger than every chunk is NOMEM from any position, never a partial block. */
static void prove_chunks_too_large(void)
{
    t_arena_chunk_t table[N_CHUNKS];
    t_u32 sz[N_CHUNKS];
    t_arena_t a;
    t_arena_t before;
    t_u8 *p = NULL;
    t_u32 n0 = t_nondet_u32();
    t_u32 n = t_nondet_u32();

    chain_build(&a, table, sz);
    (void)t_arena_alloc_aligned(&a, n0, 1U, &p);
    t_assume(((n > sz[0]) && (n > sz[1]) && (n > sz[2])) ? T_TRUE : T_FALSE);
    before = a;
    t_assert((t_arena_alloc(&a, n, &p) == T_ARENA_NOMEM) ? T_TRUE : T_FALSE);
    t_assert((p == NULL) ? T_TRUE : T_FALSE);
    t_assert((arena_same(&a, &before) == T_TRUE) ? T_TRUE : T_FALSE);
}

/*
 * Mark, then two blocks that may move on to later chunks, then rewind: the
 * chunk, used and base are restored and the next block is the same one; a
 * mark taken at the later position is refused afterwards when it is ahead.
 */
static void prove_chunks_rewind(void)
{
    t_arena_chunk_t table[N_CHUNKS];
    t_u32 sz[N_CHUNKS];
    t_arena_t a;
    t_arena_t at_mark;
    t_arena_mark_t m;
    t_arena_mark_t late;
    t_u8 *p = NULL;
    t_u8 *q = NULL;
    t_u8 *r = NULL;
    t_u32 n0 = t_nondet_u32();
    t_u32 n1 = t_nondet_u32();
    t_u32 n2 = t_nondet_u32();
    t_arena_status_t s1;

    chain_build(&a, table, sz);
    (void)t_arena_alloc_aligned(&a, n0, 1U, &p);
    t_assert((t_arena_mark(&a, &m) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    t_assert(((m.chunk == a.cur) && (m.used == a.used)) ? T_TRUE : T_FALSE);
    at_mark = a;
    s1 = t_arena_alloc_aligned(&a, n1, 1U, &q);
    (void)t_arena_alloc_aligned(&a, n2, 1U, &p);
    t_assert((t_arena_mark(&a, &late) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    t_assert((t_arena_rewind(&a, m) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    t_assert((arena_same(&a, &at_mark) == T_TRUE) ? T_TRUE : T_FALSE);
    t_assert(((s1 == t_arena_alloc_aligned(&a, n1, 1U, &r)) && (q == r)) ? T_TRUE : T_FALSE);
    t_assert((t_arena_rewind(&a, m) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    if ((late.chunk != m.chunk) || (late.used != m.used)) {
        t_assert((t_arena_rewind(&a, late) == T_ARENA_ERR_ARG) ? T_TRUE : T_FALSE);
        t_assert((arena_same(&a, &at_mark) == T_TRUE) ? T_TRUE : T_FALSE);
    }
    t_assert((t_arena_reset(&a) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    t_assert(((a.cur == 0U) && (a.used == 0U) && (a.base == 0U) && (a.buf == chain_c0))
             ? T_TRUE : T_FALSE);
}

/* Chain arguments: bad init_chain, empty chain, NULL chunk, total past 0xFFFFFFFF. */
static void prove_chunks_args(void)
{
    t_arena_chunk_t table[2];
    t_arena_t a;
    t_arena_t before;
    t_arena_mark_t m;
    t_u8 *p = &chain_c0[0];
    t_u32 n = t_nondet_u32();
    t_u32 big = t_nondet_u32();

    t_assert((t_arena_init_chain(NULL, table, 2U) == T_ARENA_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_arena_init_chain(&a, NULL, 2U) == T_ARENA_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_arena_init_chain(&a, table, 0U) == T_ARENA_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_arena_init_chain(&a, table, 2U) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    /* An empty chain: no space, but a valid arena. */
    t_assume((n != 0U) ? T_TRUE : T_FALSE);
    t_assert((t_arena_alloc(&a, n, &p) == T_ARENA_NOMEM) ? T_TRUE : T_FALSE);
    t_assert((p == NULL) ? T_TRUE : T_FALSE);
    t_assert((t_arena_mark(&a, &m) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    t_assert((t_arena_rewind(&a, m) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    t_assert((t_arena_reset(&a) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    t_assert(((t_arena_used(&a) == 0U) && (t_arena_remaining(&a) == 0U)) ? T_TRUE : T_FALSE);
    t_assert((t_arena_add_chunk(&a, NULL, 4U) == T_ARENA_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_arena_add_chunk(NULL, chain_c0, 4U) == T_ARENA_ERR_ARG) ? T_TRUE : T_FALSE);
    /* The sizes may add up to 0xFFFFFFFF but no further (declared sizes only). */
    t_assert((t_arena_add_chunk(&a, chain_c0, big) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    before = a;
    if (big != 0U) {
        t_assert((t_arena_add_chunk(&a, chain_c1, (t_u32)0xFFFFFFFFUL) == T_ARENA_ERR_ARG)
                 ? T_TRUE : T_FALSE);
        t_assert((arena_same(&a, &before) == T_TRUE) ? T_TRUE : T_FALSE);
    }
    t_assert((t_arena_add_chunk(&a, chain_c1, (t_u32)0xFFFFFFFFUL - big) == T_ARENA_OK)
             ? T_TRUE : T_FALSE);
    t_assert((t_arena_remaining(&a) == (t_u32)0xFFFFFFFFUL) ? T_TRUE : T_FALSE);
    /* A single-chunk arena takes no further chunk. */
    t_assert((t_arena_init(&a, chain_c2, 4U) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    t_assert((t_arena_add_chunk(&a, chain_c0, 4U) == T_ARENA_NOCHUNKS) ? T_TRUE : T_FALSE);
}

int main(void)
{
    prove_alloc();
    prove_chain();
    prove_rewind();
    prove_zero();
    prove_args();
    prove_chunks_alloc();
    prove_chunks_too_large();
    prove_chunks_rewind();
    prove_chunks_args();
    return 0;
}
