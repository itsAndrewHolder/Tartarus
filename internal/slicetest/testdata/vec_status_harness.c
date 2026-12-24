/*
 * Host driver for TestVecStatuses (CP 7.6) over the generated core/t_vec
 * reference instance (2 pages of 16 t_u32 elements). argv[1] picks a mode
 * and the driver prints "key value" lines the Go test checks:
 *   full - fill to the capacity, then push is T_VEC_FULL (1) with len,
 *          the epoch and every element unchanged, reserve(1) is FULL and
 *          reserve(0) OK; an iterator taken before a push, a pop or a
 *          clear answers T_VEC_ITER_INVALIDATED (5); a set does not
 *          invalidate it; a failed push or pop does not either.
 */
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "t_vec.h"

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

static t_vec_t vec;
static t_page_space_t space;
static t_page_entry_t table[T_VEC_PAGES];

static int mode_full(void)
{
    t_u32 cap = (t_u32)T_VEC_PAGES * (t_u32)T_VEC_PER_PAGE;
    t_u32 i;
    t_u32 x;
    t_u32 pushed = 0U;
    t_u32 intact = 0U;
    t_page_count_t epoch;
    t_page_count_t now;
    t_vec_iter_t it;

    if (t_page_space_init(&space, T_VEC_PAGES, table, T_VEC_PAGES, &T_PAGE_OPS_NONE) != T_PAGE_OK
        || t_vec_init(&vec, &space) != T_VEC_OK) {
        printf("init failed\n");
        return 1;
    }
    for (i = 0U; i < cap; ++i) {
        x = i * 11U;
        pushed += (t_vec_push(&vec, &x) == T_VEC_OK) ? 1U : 0U;
    }
    printf("cap %lu\n", (unsigned long)t_vec_cap(&vec));
    printf("pushed %lu\n", (unsigned long)pushed);
    epoch = t_page_epoch(&space);
    t_vec_iter_begin(&vec, &it);
    x = 999U;
    printf("full %d\n", (int)t_vec_push(&vec, &x));
    printf("len_after_full %lu\n", (unsigned long)t_vec_len(&vec));
    now = t_page_epoch(&space);
    printf("epoch_moved %d\n", (now.hi != epoch.hi || now.lo != epoch.lo) ? 1 : 0);
    printf("reserve1 %d\n", (int)t_vec_reserve(&vec, 1U));
    printf("reserve0 %d\n", (int)t_vec_reserve(&vec, 0U));
    printf("iter_after_full %d\n", (int)t_vec_iter_next(&vec, &it, &x));
    for (i = 0U; i < cap; ++i) {
        intact += (t_vec_get(&vec, i, &x) == T_VEC_OK && x == i * 11U) ? 1U : 0U;
    }
    printf("intact %lu\n", (unsigned long)intact);

    t_vec_iter_begin(&vec, &it);
    x = 5U;
    t_vec_set(&vec, 3U, &x);
    printf("iter_after_set %d\n", (int)t_vec_iter_next(&vec, &it, &x));
    t_vec_pop(&vec, &x);
    printf("iter_after_pop %d\n", (int)t_vec_iter_next(&vec, &it, &x));
    t_vec_iter_begin(&vec, &it);
    t_vec_push(&vec, &x);
    printf("iter_after_push %d\n", (int)t_vec_iter_next(&vec, &it, &x));
    t_vec_iter_begin(&vec, &it);
    t_vec_clear(&vec);
    printf("iter_after_clear %d\n", (int)t_vec_iter_next(&vec, &it, &x));
    t_vec_iter_begin(&vec, &it);
    printf("pop_empty %d\n", (int)t_vec_pop(&vec, &x));
    printf("iter_after_failed_pop %d\n", (int)t_vec_iter_next(&vec, &it, &x));
    return 0;
}

int main(int argc, char **argv)
{
    if (argc == 2 && strcmp(argv[1], "full") == 0) {
        return mode_full();
    }
    printf("usage: vec_status full\n");
    return 2;
}
