/*
 * CP 9.13k: a pool and a list with handles of two words, eight frames each
 * against a resident twin of the same kind. Every slot gets a generation with
 * high bits set (test-only reach into the frames, on both sides alike), so a
 * page that loses a word or a bit on its way to the file and back shows as a
 * handle, a link or a record that differs from the twin's.
 */
#include <assert.h>
#include <string.h>
#include "sw.h"
#include "rw.h"
#include "sl.h"
#include "rl.h"

extern int fault;
extern int dirty_close;

enum { PAGES = 96, POOL_N = PAGES * SW_PER_PAGE, LIST_N = PAGES * SL_PER_PAGE, PRIME = 113 };

static t_page_space_t space, resident;
static t_page_entry_t table[PAGES], all[PAGES];
static sw_t pool;
static rw_t full;
static sl_t list;
static rl_t ref;

/* A generation for slot i: high and low bits set, never the last. */
static t_u32 high_gen(t_u32 i)
{
    return 0x80000001UL + (i * 0x00FEDCBBUL % 0x7FFFFFF0UL);
}

static int pins(void)
{
    t_u32 i;
    int n = 0;

    for (i = 0U; i < (t_u32)PAGES; ++i) {
        n += (int)table[i].pins;
    }
    return n;
}

static int same_pool(sw_handle_t a, rw_handle_t b)
{
    return a.slot == b.slot && a.gen == b.gen;
}

static int same_list(sl_handle_t a, rl_handle_t b)
{
    return a.slot == b.slot && a.gen == b.gen;
}

/* The next slot to reuse, on top of the free stack, gets generation gen in both pools. */
static void age_pool(t_u32 slot, t_u32 gen)
{
    t_u32 page = slot / (t_u32)SW_PER_PAGE;
    t_u32 at = slot % (t_u32)SW_PER_PAGE;

    assert(pool.free_head == slot && full.free_head == slot && (table[page].flags & 3U) == T_PAGE_DIRTY);
    pool.frames[table[page].frame][at].gen = gen;
    full.frames[all[page].frame][at].gen = gen;
}

static void age_list(t_u32 slot, t_u32 gen)
{
    t_u32 page = slot / (t_u32)SL_PER_PAGE;
    t_u32 at = slot % (t_u32)SL_PER_PAGE;

    assert(list.free_head == slot && ref.free_head == slot && (table[page].flags & 3U) == T_PAGE_DIRTY);
    list.frames[table[page].frame][at].gen = gen;
    ref.frames[all[page].frame][at].gen = gen;
}

static void pools(void)
{
    static sw_handle_t h[POOL_N], old[POOL_N];
    static rw_handle_t r[POOL_N];
    const t_u32 *rec = NULL;
    t_u32 i, k, a, b, x;

    assert(t_page_space_init(&resident, (t_u32)PAGES, all, (t_u32)PAGES, &T_PAGE_OPS_NONE) == T_PAGE_OK);
    assert(rw_init(&full, &resident) == RW_OK);
    assert(sw_start(&pool, &space, table, (t_u32)PAGES) == T_PAGE_OK && space.n_frames == 8U);
    for (i = 0U; i < (t_u32)POOL_N; ++i) {
        assert(sw_alloc(&pool, &old[i]) == SW_OK && rw_alloc(&full, &r[i]) == RW_OK);
        assert(same_pool(old[i], r[i]) && sw_free(&pool, old[i]) == SW_OK && rw_free(&full, r[i]) == RW_OK);
        age_pool(old[i].slot, high_gen(i));
        assert(sw_alloc(&pool, &h[i]) == SW_OK && rw_alloc(&full, &r[i]) == RW_OK);
        assert(same_pool(h[i], r[i]) && h[i].gen == high_gen(i) && h[i].slot == i);
        x = i * 379U;
        assert(sw_put(&pool, h[i], &x) == SW_OK && rw_put(&full, r[i], &x) == RW_OK);
    }
    assert(space.stats.evictions > 0U);
    for (i = 0U; i < (t_u32)POOL_N; ++i) {
        /* A record stays held while a stale handle to a page in the file is released. */
        k = (i * (t_u32)PRIME) % (t_u32)POOL_N;
        assert(sw_get_read(&pool, h[k], &rec) == SW_OK && *rec == k * 379U && pins() == 1);
        assert(sw_release(&pool, old[(k + (t_u32)POOL_N / 2U) % (t_u32)POOL_N]) == SW_STALE && pins() == 1);
        assert(sw_release(&pool, old[k]) == SW_STALE && pins() == 1 && *rec == k * 379U);
        assert(sw_release(&pool, h[k]) == SW_OK && pins() == 0);
        assert(sw_get_copy(&pool, h[k], &a) == SW_OK && rw_get_copy(&full, r[k], &b) == RW_OK && a == b);
    }
    for (i = 0U; i < (t_u32)POOL_N; ++i) {
        k = (i * (t_u32)PRIME) % (t_u32)POOL_N;
        if (i % 7U == 0U && (table[k / (t_u32)SW_PER_PAGE].flags & 3U) == T_PAGE_ABSENT) {
            fault = 3;
            assert(sw_free(&pool, h[k]) == SW_PAGE_FAULT && sw_release(&pool, h[k]) == SW_PAGE_FAULT);
            assert(pins() == 0 && sw_live_count(&pool) == (t_u32)POOL_N - i);
        }
        fault = 4;
        assert(sw_free(&pool, h[k]) == SW_OK && rw_free(&full, r[k]) == RW_OK);
        assert(sw_free(&pool, h[k]) == SW_STALE);
    }
    for (i = 0U; i < (t_u32)POOL_N; ++i) {
        assert(sw_alloc(&pool, &h[i]) == SW_OK && rw_alloc(&full, &r[i]) == RW_OK && same_pool(h[i], r[i]));
        assert(h[i].gen == high_gen(h[i].slot) + 1U);
    }
    assert(sw_stop() == T_PAGE_OK && !dirty_close);
}

/* Both lists from first to last and back: the same handles and payloads. */
static void same_order(t_u32 n)
{
    sl_handle_t s = sl_first(&list), sn;
    rl_handle_t r = rl_first(&ref), rn;
    t_u32 i, a, b;

    assert(sl_len(&list) == n && rl_len(&ref) == n);
    for (i = 0U; i < n; ++i) {
        assert(same_list(s, r) && s.gen > 0x80000000UL);
        assert(sl_get_copy(&list, s, &a) == SL_OK && rl_get_copy(&ref, r, &b) == RL_OK && a == b);
        assert(sl_next(&list, s, &sn) == SL_OK && rl_next(&ref, r, &rn) == RL_OK);
        s = sn;
        r = rn;
    }
    assert(same_list(s, r) && s.gen == 0U);
    s = sl_last(&list);
    r = rl_last(&ref);
    for (i = 0U; i < n; ++i) {
        assert(same_list(s, r));
        assert(sl_prev(&list, s, &sn) == SL_OK && rl_prev(&ref, r, &rn) == RL_OK);
        s = sn;
        r = rn;
    }
    assert(same_list(s, r) && s.gen == 0U && pins() == 0);
}

static void lists(void)
{
    static sl_handle_t h[LIST_N], old[LIST_N];
    static rl_handle_t r[LIST_N];
    const t_u32 *rec = NULL;
    t_u32 i, k, x, n = (t_u32)LIST_N;
    sl_status_t st;

    assert(t_page_space_init(&resident, (t_u32)PAGES, all, (t_u32)PAGES, &T_PAGE_OPS_NONE) == T_PAGE_OK);
    assert(rl_init(&ref, &resident) == RL_OK);
    assert(sl_start(&list, &space, table, (t_u32)PAGES) == T_PAGE_OK && space.n_frames == 8U);
    for (i = 0U; i < n; ++i) {
        x = i * 379U;
        assert(sl_push_back(&list, &x, &old[i]) == SL_OK && rl_push_back(&ref, &x, &r[i]) == RL_OK);
        assert(sl_remove(&list, old[i]) == SL_OK && rl_remove(&ref, r[i]) == RL_OK);
        age_list(old[i].slot, high_gen(i));
        if (i % 3U == 0U) {
            assert(sl_push_front(&list, &x, &h[i]) == SL_OK && rl_push_front(&ref, &x, &r[i]) == RL_OK);
        } else {
            assert(sl_push_back(&list, &x, &h[i]) == SL_OK && rl_push_back(&ref, &x, &r[i]) == RL_OK);
        }
        assert(same_list(h[i], r[i]) && h[i].gen == high_gen(i) && h[i].slot == i);
    }
    assert(space.stats.evictions > 0U);
    same_order(n);
    for (i = 0U; i < n; ++i) {
        k = (i * (t_u32)PRIME) % n;
        assert(sl_get_read(&list, h[k], &rec) == SL_OK && *rec == k * 379U && pins() == 1);
        assert(sl_release(&list, old[(k + n / 2U) % n]) == SL_STALE && pins() == 1);
        assert(sl_release(&list, old[k]) == SL_STALE && pins() == 1 && *rec == k * 379U);
        assert(sl_release(&list, h[k]) == SL_OK && pins() == 0);
        assert(sl_move_to_front(&list, h[k]) == SL_OK && rl_move_to_front(&ref, r[k]) == RL_OK);
    }
    same_order(n);
    for (i = 0U; i < n / 2U; ++i) {
        k = (i * (t_u32)PRIME) % n;
        if (i % 7U == 0U) {
            /* A refused read changes nothing, or leaves an undo the next call replays. */
            fault = 3;
            st = sl_remove(&list, h[k]);
            fault = 4;
            assert(st == SL_OK || (st == SL_PAGE_FAULT && sl_is_live(&list, h[k]) && sl_remove(&list, h[k]) == SL_OK));
        } else {
            assert(sl_remove(&list, h[k]) == SL_OK);
        }
        assert(rl_remove(&ref, r[k]) == RL_OK && sl_remove(&list, h[k]) == SL_STALE && pins() == 0);
    }
    same_order(n - n / 2U);
    for (i = 0U; i < n / 2U; ++i) {
        assert(sl_push_back(&list, &i, &h[i]) == SL_OK && rl_push_back(&ref, &i, &r[i]) == RL_OK);
        assert(same_list(h[i], r[i]) && h[i].gen == high_gen(h[i].slot) + 1U);
    }
    same_order(n);
    assert(sl_stop() == T_PAGE_OK && !dirty_close);
}

int main(int argc, char **argv)
{
    assert(argc == 2);
    assert(t_page_policy_init() == T_PAGE_OK);
    fault = 4;
    if (!strcmp(argv[1], "pool")) {
        pools();
    } else {
        assert(!strcmp(argv[1], "list"));
        lists();
    }
    t_page_policy_destroy();
    return 0;
}
