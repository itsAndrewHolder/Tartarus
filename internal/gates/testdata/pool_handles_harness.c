/*
 * Host driver for TestPoolHandles (CP 7.5) over the generated core/t_pool
 * reference instance (2 pages of 16 t_u32 records). argv[1] picks a mode
 * and the driver prints "key value" lines the Go test checks:
 *   null  - fill every slot (each handle must be non-null, slot i, gen 1),
 *           then FULL; then cycle one slot through alloc/free 2 * 4095 + 10
 *           times: the generation runs 1..4095, wraps to 1 and is never 0,
 *           and alloc never returns the null handle;
 *   stale - free, double free, and every call on the freed handle
 *           (get_copy, put, get_read, get_write, release-free is_live) is
 *           T_POOL_STALE (1); the free list stays intact (the pool refills
 *           to exactly its capacity, the freed slot reused once).
 */
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "t_pool.h"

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

static t_pool_t pool;
static t_page_space_t space;
static t_page_entry_t table[T_POOL_PAGES];

static void start(void)
{
    t_u32 n = (t_u32)T_POOL_PAGES;

    if (t_page_space_init(&space, n, table, n, &T_PAGE_OPS_NONE) != T_PAGE_OK
        || t_pool_init(&pool, &space) != T_POOL_OK) {
        printf("init failed\n");
        exit(1);
    }
}

static int mode_null(void)
{
    t_u32 slots = (t_u32)T_POOL_PAGES * (t_u32)T_POOL_PER_PAGE;
    t_u32 h = 0U;
    t_u32 i;
    t_u32 nulls = 0U;
    t_u32 misplaced = 0U;
    t_u32 wraps = 0U;
    t_u32 badgen = 0U;
    t_u32 want = 2U;
    t_u32 cycles = 2U * 4095U + 10U;

    start();
    for (i = 0U; i < slots; ++i) {
        if (t_pool_alloc(&pool, &h) != T_POOL_OK) {
            printf("alloc failed at %lu\n", (unsigned long)i);
            return 1;
        }
        nulls += (h == 0U) ? 1U : 0U;
        misplaced += (t_pool_handle_slot(h) != i || t_pool_handle_gen(h) != 1U) ? 1U : 0U;
    }
    printf("filled %lu\n", (unsigned long)slots);
    printf("full %d\n", (int)t_pool_alloc(&pool, &h));
    /* Cycle slot 5: free it, take it back, again and again. */
    h = t_pool_handle_pack(5U, 1U);
    for (i = 0U; i < cycles; ++i) {
        t_u32 g;

        if (t_pool_free(&pool, h) != T_POOL_OK || t_pool_alloc(&pool, &h) != T_POOL_OK) {
            printf("cycle failed at %lu\n", (unsigned long)i);
            return 1;
        }
        g = t_pool_handle_gen(h);
        nulls += (h == 0U) ? 1U : 0U;
        badgen += (g != want || t_pool_handle_slot(h) != 5U) ? 1U : 0U;
        wraps += (g == 1U) ? 1U : 0U;
        want = (want == 4095U) ? 1U : (want + 1U);
    }
    printf("cycles %lu\n", (unsigned long)cycles);
    printf("nulls %lu\n", (unsigned long)nulls);
    printf("misplaced %lu\n", (unsigned long)misplaced);
    printf("badgen %lu\n", (unsigned long)badgen);
    printf("wraps %lu\n", (unsigned long)wraps);
    printf("live %lu\n", (unsigned long)t_pool_live_count(&pool));
    return 0;
}

static int mode_stale(void)
{
    t_u32 slots = (t_u32)T_POOL_PAGES * (t_u32)T_POOL_PER_PAGE;
    t_u32 a = 0U;
    t_u32 b = 0U;
    t_u32 h = 0U;
    t_u32 v = 7U;
    t_u32 i;
    t_u32 refill = 0U;
    t_u32 reused = 0U;
    const t_u32 *rp = NULL;
    t_u32 *wp = NULL;

    start();
    if (t_pool_alloc(&pool, &a) != T_POOL_OK || t_pool_alloc(&pool, &b) != T_POOL_OK) {
        printf("alloc failed\n");
        return 1;
    }
    printf("free %d\n", (int)t_pool_free(&pool, a));
    printf("double_free %d\n", (int)t_pool_free(&pool, a));
    printf("triple_free %d\n", (int)t_pool_free(&pool, a));
    printf("get_copy %d\n", (int)t_pool_get_copy(&pool, a, &v));
    printf("put %d\n", (int)t_pool_put(&pool, a, &v));
    printf("get_read %d\n", (int)t_pool_get_read(&pool, a, &rp));
    printf("get_write %d\n", (int)t_pool_get_write(&pool, a, &wp));
    printf("is_live %d\n", (int)t_pool_is_live(&pool, a));
    printf("free_null %d\n", (int)t_pool_free(&pool, 0U));
    printf("ptrs_untouched %d\n", (rp == NULL && wp == NULL && v == 7U) ? 1 : 0);
    printf("other_live %d\n", (int)t_pool_is_live(&pool, b));
    /* Refill: the freed slot comes back once (generation 2), then fresh slots. */
    for (i = 0U; i < slots; ++i) {
        if (t_pool_alloc(&pool, &h) != T_POOL_OK) {
            break;
        }
        refill++;
        reused += (t_pool_handle_slot(h) == t_pool_handle_slot(a)) ? 1U : 0U;
        if (t_pool_handle_slot(h) == t_pool_handle_slot(a)) {
            printf("reuse_gen %lu\n", (unsigned long)t_pool_handle_gen(h));
        }
    }
    printf("refill %lu\n", (unsigned long)refill);
    printf("reused %lu\n", (unsigned long)reused);
    printf("full %d\n", (int)t_pool_alloc(&pool, &h));
    printf("old_after_reuse %d\n", (int)t_pool_free(&pool, a));
    printf("live %lu\n", (unsigned long)t_pool_live_count(&pool));
    return 0;
}

int main(int argc, char **argv)
{
    if (argc == 2 && strcmp(argv[1], "null") == 0) {
        return mode_null();
    }
    if (argc == 2 && strcmp(argv[1], "stale") == 0) {
        return mode_stale();
    }
    printf("usage: pool_handles null|stale\n");
    return 2;
}
