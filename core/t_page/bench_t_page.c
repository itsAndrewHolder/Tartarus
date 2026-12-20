/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_page.h"
#include "tartarus_bench.h"

/*
 * Page-space throughput (CP 7.4): each iteration pins and unpins every one
 * of 16 resident pages twice (once for reading, once for writing: 32 pins,
 * all hits after the first iteration) and picks a victim from the 16-entry
 * table once. "bytes" counts 33 operations per iteration.
 */

/* Pages (and frames) in the benchmark space. */
enum { BENCH_PAGES = 16 };

/* Operations per iteration: two pins per page plus one victim pick. */
enum { BENCH_OPS = 33 };

static void bench_work(void *ctx, t_u32 count)
{
    static t_page_entry_t table[BENCH_PAGES];
    t_page_space_t sp;
    t_u32 frame = 0U;
    t_u32 victim = 0U;
    t_u32 i;
    t_u32 p;
    t_u32 ok = 0U;

    (void)ctx;
    t_assert((t_page_space_init(&sp, (t_u32)BENCH_PAGES, table, (t_u32)BENCH_PAGES, &T_PAGE_OPS_NONE)
              == T_PAGE_OK) ? T_TRUE : T_FALSE);
    for (i = 0U; i < count; ++i) {
        for (p = 0U; p < (t_u32)BENCH_PAGES; ++p) {
            ok += (t_page_pin(&sp, p, T_FALSE, &frame) == T_PAGE_OK) ? 1U : 0U;
            ok += (t_page_unpin(&sp, p) == T_PAGE_OK) ? 1U : 0U;
            ok += (t_page_pin(&sp, p, T_TRUE, &frame) == T_PAGE_OK) ? 1U : 0U;
            ok += (t_page_unpin(&sp, p) == T_PAGE_OK) ? 1U : 0U;
        }
        ok += (t_page_pick_victim(table, (t_u32)BENCH_PAGES, &victim) == T_PAGE_OK) ? 1U : 0U;
        t_assert((ok == (t_u32)((4 * BENCH_PAGES) + 1)) ? T_TRUE : T_FALSE);
        ok = 0U;
    }
}

int main(void)
{
    enum { SAMPLE_COUNT = 21 };
    static t_u32 samples[SAMPLE_COUNT];
    const t_bench_config config = {
        &bench_work, (t_u32)20000UL, (t_u32)4U, (t_u32)(20000UL * (t_u32)BENCH_OPS)
    };
    t_bench_result result;

    if (!t_bench_run(&config, NULL, samples, (t_u32)SAMPLE_COUNT, &result)) {
        return 1;
    }
    return t_bench_emit("page", &result) ? 0 : 1;
}
