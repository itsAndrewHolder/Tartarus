/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_page_shared.h"
#include "t_arch_mock.c"
#include "tartarus_bench.h"

/* Uncontended guard cost (CP 9.9): one enter, a pin and unpin of a resident
 * page, and one leave, whose pin scan covers the space's four pages. */
static void guarded_pins(void *ctx, t_u32 count)
{
    /* SAFETY: main supplies its live initialized guard. */
    t_page_shared_t *guard = (t_page_shared_t *)ctx;
    t_u32 i;

    t_assert((guard != NULL) ? T_TRUE : T_FALSE);
    for (i = 0U; i < count; ++i) {
        t_u32 frame = 0U;

        t_page_shared_enter(guard);
        t_assert((t_page_pin(guard->space, i & 3U, T_FALSE, &frame) == T_PAGE_OK)
                 ? T_TRUE : T_FALSE);
        t_assert((t_page_unpin(guard->space, i & 3U) == T_PAGE_OK) ? T_TRUE : T_FALSE);
        t_assert((t_page_shared_leave(guard) == T_PAGE_SHARED_OK) ? T_TRUE : T_FALSE);
    }
}

int main(void)
{
    static t_u32 samples[21];
    static t_page_entry_t table[4];
    static t_page_space_t space;
    static t_page_shared_t guard;
    t_bench_result result;
    const t_bench_config config = {
        &guarded_pins, (t_u32)100000UL, 4U, (t_u32)100000UL
    };

    if (t_page_space_init(&space, 4U, table, 4U, &T_PAGE_OPS_NONE) != T_PAGE_OK) {
        return 1;
    }
    if (t_page_shared_init(&guard, &space) != T_PAGE_SHARED_OK) {
        return 1;
    }
    if (!t_bench_run(&config, &guard, samples, 21U, &result)) {
        return 1;
    }
    return t_bench_emit("page_shared", &result) ? 0 : 1;
}
