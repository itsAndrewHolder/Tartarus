/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_map_u32.h"

/*
 * CBMC proof for the generated t_map_u32 reference instance (CP 7.8, t_u32 keys): iteration.
 * L5 runs each formal_t_map*.c file as its own CBMC program, with bounds,
 * pointer and overflow checks, so every slot, entry and key byte the map
 * touches is also proved to stay inside its arrays. Keys and values are
 * symbolic, so their hashes and probe start slots are too: collisions,
 * probing past an occupied slot and wrapping from the last slot to slot 0
 * are covered. Every probe loop ends inside the unwind bound or the
 * unwinding assertion fails (the find helper also asserts it met an empty slot
 * or the key). Bounds that keep each program under the L5 time and memory
 * budget: t_u32 keys range over 0..255 (2 keys).
 * Every proof ends with no page pinned.
 */

/* Symbolic keys range over 0..KDOM-1 (a full 32-bit key domain exceeds the L5 budget). */
enum { KDOM = 256 };

static t_map_u32_t map;
static t_page_space_t space;
static t_page_entry_t table[T_MAP_U32_PAGES];

/* Symbolic keys and values. */
static t_u32 key[2];
static t_u32 val[2];

/* Start the map on a fresh space (one frame per page) with symbolic keys and values. */
static void start(void)
{
    t_u32 n = (t_u32)T_MAP_U32_PAGES;
    t_u32 i;

    t_assert((t_page_space_init(&space, n, table, n,
                                &T_PAGE_OPS_NONE) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_map_u32_init(&map, &space) == T_MAP_U32_OK) ? T_TRUE : T_FALSE);
    for (i = 0U; i < 2U; ++i) {
        key[i] = t_nondet_u32();
        t_assume((key[i] < (t_u32)KDOM) ? 1 : 0);
        val[i] = t_nondet_u32();
    }
}

/* No page of the space is pinned. */
static void no_pins(void)
{
    t_u32 i;

    for (i = 0U; i < (t_u32)T_MAP_U32_PAGES; ++i) {
        t_assert((table[i].pins == 0U) ? T_TRUE : T_FALSE);
    }
}

/* T_TRUE when keys 0 and 1 are equal. */
static t_bool same(void)
{
    return (key[0] == key[1]) ? T_TRUE : T_FALSE;
}

/*
 * Two distinct keys and the delete of either: an iterator taken before the
 * delete is invalidated; a new one yields the survivor, then END.
 */
int main(void)
{
    t_u32 d = (t_u32)t_nondet_u8();
    t_u32 got = 0U;
    t_u32 kout = 0U;
    t_map_u32_iter_t it;

    start();
    t_assume((d < 2U) ? 1 : 0);
    t_assume((same() == T_FALSE) ? 1 : 0);
    t_assert((t_map_u32_put(&map, key[0], &val[0]) == T_MAP_U32_OK) ? T_TRUE : T_FALSE);
    t_assert((t_map_u32_put(&map, key[1], &val[1]) == T_MAP_U32_OK) ? T_TRUE : T_FALSE);
    t_assert((t_map_u32_iter_begin(&map, &it) == T_MAP_U32_OK) ? T_TRUE : T_FALSE);
    t_assert((t_map_u32_del(&map, key[d]) == T_MAP_U32_OK) ? T_TRUE : T_FALSE);
    t_assert((t_map_u32_iter_next(&map, &it, &kout,
                                  &got) == T_MAP_U32_ITER_INVALIDATED) ? T_TRUE : T_FALSE);
    t_assert((t_map_u32_iter_begin(&map, &it) == T_MAP_U32_OK) ? T_TRUE : T_FALSE);
    t_assert((t_map_u32_iter_next(&map, &it, &kout, &got) == T_MAP_U32_OK) ? T_TRUE : T_FALSE);
    t_assert(((kout == key[1U - d]) && (got == val[1U - d])) ? T_TRUE : T_FALSE);
    t_assert((t_map_u32_iter_next(&map, &it, &kout, &got) == T_MAP_U32_END) ? T_TRUE : T_FALSE);
    no_pins();
    return 0;
}
