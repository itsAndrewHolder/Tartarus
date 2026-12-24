/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_list_wide.h"
#include "tartarus_bench.h"

/*
 * Throughput of t_list_wide (CP 9.13k): each iteration fills the 16-slot reference list
 * with push_back, promotes every node with move_to_front (LRU), reads every
 * payload with get_copy and drains the list with pop_front (64 operations).
 * "bytes" counts operations. The second row borrows the payloads of the 16
 * nodes in turn, get_read and release (32 operations). The same work as
 * bench_t_list.c, with handles of two words.
 */

enum {
    BENCH_SLOTS = T_LIST_WIDE_PAGES * T_LIST_WIDE_PER_PAGE,
    BENCH_OPS = BENCH_SLOTS * 4,
    BENCH_BORROWS = BENCH_SLOTS * 2
};

static void bench_work(void *ctx, t_u32 count)
{
    static t_list_wide_t list;
    static t_page_space_t sp;
    static t_page_entry_t table[T_LIST_WIDE_PAGES];
    static t_list_wide_handle_t h[BENCH_SLOTS];
    t_u32 v = 0U;
    t_u32 i;
    t_u32 k;
    t_u32 ok = 0U;
    t_u32 n = (t_u32)T_LIST_WIDE_PAGES;
    t_page_status_t ps;

    (void)ctx;
    ps = t_page_space_init(&sp, n, table, n, &T_PAGE_OPS_NONE);
    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_list_wide_init(&list, &sp) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
    for (i = 0U; i < count; ++i) {
        for (k = 0U; k < (t_u32)BENCH_SLOTS; ++k) {
            v = k & 0xFFU;
            ok += (t_list_wide_push_back(&list, &v, &h[k]) == T_LIST_WIDE_OK) ? 1U : 0U;
        }
        for (k = 0U; k < (t_u32)BENCH_SLOTS; ++k) {
            ok += (t_list_wide_move_to_front(&list, h[k]) == T_LIST_WIDE_OK) ? 1U : 0U;
        }
        for (k = 0U; k < (t_u32)BENCH_SLOTS; ++k) {
            ok += (t_list_wide_get_copy(&list, h[k], &v) == T_LIST_WIDE_OK) ? 1U : 0U;
        }
        for (k = 0U; k < (t_u32)BENCH_SLOTS; ++k) {
            ok += (t_list_wide_pop_front(&list, &v) == T_LIST_WIDE_OK) ? 1U : 0U;
        }
        t_assert((ok == (t_u32)BENCH_OPS) ? T_TRUE : T_FALSE);
        ok = 0U;
    }
}

/* Borrow the payload of every node of a full list: get_read and release. */
static void bench_borrow(void *ctx, t_u32 count)
{
    static t_list_wide_t list;
    static t_page_space_t sp;
    static t_page_entry_t table[T_LIST_WIDE_PAGES];
    static t_list_wide_handle_t h[BENCH_SLOTS];
    const t_u32 *rec = NULL;
    t_u32 i;
    t_u32 k;
    t_u32 ok = 0U;
    t_u32 n = (t_u32)T_LIST_WIDE_PAGES;
    t_page_status_t ps;

    (void)ctx;
    ps = t_page_space_init(&sp, n, table, n, &T_PAGE_OPS_NONE);
    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_list_wide_init(&list, &sp) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
    for (k = 0U; k < (t_u32)BENCH_SLOTS; ++k) {
        t_assert((t_list_wide_push_back(&list, &k, &h[k]) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE);
    }
    for (i = 0U; i < count; ++i) {
        for (k = 0U; k < (t_u32)BENCH_SLOTS; ++k) {
            ok += (t_list_wide_get_read(&list, h[k], &rec) == T_LIST_WIDE_OK) ? 1U : 0U;
            ok += (t_list_wide_release(&list, h[k]) == T_LIST_WIDE_OK) ? 1U : 0U;
        }
        t_assert((ok == (t_u32)BENCH_BORROWS) ? T_TRUE : T_FALSE);
        ok = 0U;
    }
}

int main(void)
{
    enum { SAMPLE_COUNT = 21 };
    static t_u32 samples[SAMPLE_COUNT];
    const t_bench_config config = {
        &bench_work, (t_u32)4000UL, (t_u32)4U, (t_u32)(4000UL * (t_u32)BENCH_OPS)
    };
    const t_bench_config borrow = {
        &bench_borrow, (t_u32)4000UL, (t_u32)4U, (t_u32)(4000UL * (t_u32)BENCH_BORROWS)
    };
    t_bench_result result;

    if (!t_bench_run(&config, NULL, samples, (t_u32)SAMPLE_COUNT, &result)) {
        return 1;
    }
    if (!t_bench_emit("list_wide", &result)) {
        return 1;
    }
    if (!t_bench_run(&borrow, NULL, samples, (t_u32)SAMPLE_COUNT, &result)) {
        return 1;
    }
    return t_bench_emit("list_wide_borrow", &result) ? 0 : 1;
}
