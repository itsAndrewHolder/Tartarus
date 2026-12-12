/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_map.h"

/* CP 7.18: the byte-key map calls take one t_bytes_t key view. */
static t_bytes_t map_view(const t_u8 *ptr, t_u32 len)
{
    t_bytes_t v;

    v.ptr = ptr;
    v.len = len;
    return v;
}

/*
 * CBMC proof for the generated t_map reference instance (CP 7.8, byte-string keys): put and get.
 * L5 runs each formal_t_map*.c file as its own CBMC program, with bounds,
 * pointer and overflow checks, so every slot, entry and key byte the map
 * touches is also proved to stay inside its arrays. Keys and values are
 * symbolic, so their hashes and probe start slots are too: collisions,
 * probing past an occupied slot and wrapping from the last slot to slot 0
 * are covered. Every probe loop ends inside the unwind bound or the
 * unwinding assertion fails (the find helper also asserts it met an empty slot
 * or the key). Bounds that keep each program under the L5 time and memory
 * budget: byte keys are 1 byte long (2 distinct keys of the same length).
 * Every proof ends with no page pinned.
 */

/* Key bytes per symbolic key. */
enum { KLEN = 1 };

static t_map_t map;
static t_page_space_t space;
static t_page_entry_t table[T_MAP_PAGES];

/* Symbolic keys and values. */
static t_u8 key[2][KLEN];
static t_u32 val[2];

/* Start the map on a fresh space (one frame per page) with symbolic keys and values. */
static void start(void)
{
    t_u32 n = (t_u32)T_MAP_PAGES;
    t_u32 i;

    t_assert((t_page_space_init(&space, n, table, n,
                                &T_PAGE_OPS_NONE) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_map_init(&map, &space) == T_MAP_OK) ? T_TRUE : T_FALSE);
    for (i = 0U; i < 2U; ++i) {
        key[i][0] = t_nondet_u8();
        val[i] = t_nondet_u32();
    }
}

/* No page of the space is pinned. */
static void no_pins(void)
{
    t_u32 i;

    for (i = 0U; i < (t_u32)T_MAP_PAGES; ++i) {
        t_assert((table[i].pins == 0U) ? T_TRUE : T_FALSE);
    }
}

/* T_TRUE when keys 0 and 1 are equal. */
static t_bool same(void)
{
    return (key[0][0] == key[1][0]) ? T_TRUE : T_FALSE;
}

/* Two puts (keys equal or not), then both gets and len. */
int main(void)
{
    t_bool eq;
    t_u32 got = 0U;

    start();
    eq = same();
    t_assert((t_map_put(&map, map_view(key[0], (t_u32)KLEN), &val[0]) == T_MAP_OK)
             ? T_TRUE : T_FALSE);
    t_assert((t_map_put(&map, map_view(key[1], (t_u32)KLEN), &val[1]) == T_MAP_OK)
             ? T_TRUE : T_FALSE);
    t_assert((t_map_get(&map, map_view(key[0], (t_u32)KLEN), &got) == T_MAP_OK)
             ? T_TRUE : T_FALSE);
    t_assert((got == ((eq == T_TRUE) ? val[1] : val[0])) ? T_TRUE : T_FALSE);
    t_assert((t_map_get(&map, map_view(key[1], (t_u32)KLEN), &got) == T_MAP_OK)
             ? T_TRUE : T_FALSE);
    t_assert((got == val[1]) ? T_TRUE : T_FALSE);
    t_assert((t_map_len(&map) == ((eq == T_TRUE) ? 1U : 2U)) ? T_TRUE : T_FALSE);
    no_pins();
    return 0;
}
