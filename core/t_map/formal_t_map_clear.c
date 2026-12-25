/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_map.h"

/*
 * CBMC proof for the generated t_map reference instance (CP 9.13m, byte
 * keys): clear and cap. The map holds one key of one byte with any value when
 * it is cleared. The clear leaves no key, the same capacity and the epoch one
 * higher, so an iterator from before is invalidated and a new one ends at
 * once. A second clear of the empty map moves the epoch too, and the map then
 * takes another key. At the last epoch a clear is refused and the key stays.
 * A map of zeros, never initialised, has no capacity and is not cleared. More
 * keys, and a page fault while the index is wiped, are left to the tests.
 */

/* Bytes of a key. */
enum { KLEN = 1 };

/* One key and its value, as a lookup has to give it back. */
typedef struct pair_s {
    t_u8 key[KLEN];
    t_u32 val;
} pair_t;

/* Any key of one byte and any value. */
static pair_t any_pair(void)
{
    pair_t p;

    p.key[0] = t_nondet_u8();
    p.val = t_nondet_u32();
    return p;
}

/* The view of p's key that the map calls take. */
static t_bytes_t key_of(const pair_t *p)
{
    t_bytes_t v;

    v.ptr = p->key;
    v.len = (t_u32)KLEN;
    return v;
}

/* The epoch of space is steps past from; no carry happens this early. */
static void check_epoch(const t_page_space_t *space, t_page_count_t from, t_u32 steps)
{
    t_page_count_t now = t_page_epoch(space);

    t_assert((now.hi == from.hi) ? T_TRUE : T_FALSE);
    t_assert((now.lo == (from.lo + steps)) ? T_TRUE : T_FALSE);
}

/* map holds exactly the pair p, at its full capacity. */
static void check_holds(t_map_t *map, const pair_t *p)
{
    t_u32 got = 0U;

    t_assert((t_map_len(map) == 1U) ? T_TRUE : T_FALSE);
    t_assert((t_map_cap(map) == (t_u32)T_MAP_CAPACITY) ? T_TRUE : T_FALSE);
    t_assert((t_map_get(map, key_of(p), &got) == T_MAP_OK) ? T_TRUE : T_FALSE);
    t_assert((got == p->val) ? T_TRUE : T_FALSE);
}

/* map holds no key: not p's, and none that an iterator finds. */
static void check_empty(t_map_t *map, const pair_t *p)
{
    t_map_iter_t it;
    t_u8 key[KLEN] = { 0U };
    t_u32 klen = 0U;
    t_u32 got = 0U;

    t_assert((t_map_len(map) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_map_cap(map) == (t_u32)T_MAP_CAPACITY) ? T_TRUE : T_FALSE);
    t_assert((t_map_get(map, key_of(p), &got) == T_MAP_NOT_FOUND) ? T_TRUE : T_FALSE);
    t_assert((t_map_iter_begin(map, &it) == T_MAP_OK) ? T_TRUE : T_FALSE);
    t_assert((t_map_iter_next(map, &it, key, (t_u32)KLEN, &klen, &got) == T_MAP_END) ? T_TRUE
                                                                                     : T_FALSE);
}

int main(void)
{
    /* Static, so that map starts as an object of zeros: no initialised map. */
    static t_map_t map;
    static t_page_space_t space;
    static t_page_entry_t table[T_MAP_PAGES];
    const t_u32 pages = (t_u32)T_MAP_PAGES;
    pair_t first = any_pair();
    pair_t second = any_pair();
    t_map_iter_t it;
    t_page_count_t epoch;
    t_u8 key[KLEN] = { 0U };
    t_u32 klen = 0U;
    t_u32 got = 0U;

    t_assert(((t_map_cap(NULL) == 0U) && (t_map_cap(&map) == 0U)) ? T_TRUE : T_FALSE);
    t_assert((t_map_clear(NULL) == T_MAP_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_map_clear(&map) == T_MAP_ERR_ARG) ? T_TRUE : T_FALSE);

    t_assert((t_page_space_init(&space, pages, table, pages, &T_PAGE_OPS_NONE) == T_PAGE_OK)
                 ? T_TRUE : T_FALSE);
    t_assert((t_map_init(&map, &space) == T_MAP_OK) ? T_TRUE : T_FALSE);
    t_assert((t_map_put(&map, key_of(&first), &first.val) == T_MAP_OK) ? T_TRUE : T_FALSE);
    check_holds(&map, &first);

    t_assert((t_map_iter_begin(&map, &it) == T_MAP_OK) ? T_TRUE : T_FALSE);
    epoch = t_page_epoch(&space);
    t_assert((t_map_clear(&map) == T_MAP_OK) ? T_TRUE : T_FALSE);
    check_epoch(&space, epoch, 1U);
    t_assert((t_map_iter_next(&map, &it, key, (t_u32)KLEN, &klen, &got)
              == T_MAP_ITER_INVALIDATED) ? T_TRUE : T_FALSE);
    check_empty(&map, &first);

    t_assert((t_map_clear(&map) == T_MAP_OK) ? T_TRUE : T_FALSE);
    check_epoch(&space, epoch, 2U);
    t_assert((t_map_put(&map, key_of(&second), &second.val) == T_MAP_OK) ? T_TRUE : T_FALSE);
    check_holds(&map, &second);

    space.epoch.hi = (t_u32)0xFFFFFFFFUL;
    space.epoch.lo = (t_u32)0xFFFFFFFFUL;
    epoch = t_page_epoch(&space);
    t_assert((t_map_clear(&map) == T_MAP_EPOCH_LIMIT) ? T_TRUE : T_FALSE);
    check_epoch(&space, epoch, 0U);
    check_holds(&map, &second);
    t_assert((table[0].pins == 0U) ? T_TRUE : T_FALSE);
    return 0;
}
