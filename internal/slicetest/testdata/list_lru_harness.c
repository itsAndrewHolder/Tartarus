/*
 * Host driver for TestListLru and TestListStale (CP 7.24) over the generated
 * core/t_list reference instance (2 pages of 16 t_u32 node slots).
 * argv[1] picks a mode and prints "key value" lines the Go test checks:
 *   lru   - LRU cache of capacity 8 over 100 deterministic accesses, checking
 *           every access against an independent array model in both forward
 *           and backward directions, plus stale evicted handles and 20,000
 *           differential fuzz steps (t_list_fuzz_model);
 *   stale - null handle, removed handle, popped handle, wrong-generation
 *           handle, out-of-range slot, double remove, stale insert_after /
 *           move_to_front / next / prev / get_copy / put / get_read /
 *           get_write / release / is_live, stale after slot reuse, and
 *           every slot used up: 4,095 nodes each, no handle twice.
 */
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "t_list.h"

t_u32 t_list_fuzz_model(t_u32 seed, t_u32 steps);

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

static t_u32 verify_both_dirs(t_list_t *l, const t_u32 *ord, const t_u32 *keys, t_u32 len)
{
    t_u32 bad = 0U;
    t_u32 i;
    t_u32 cur;
    t_u32 nxt = 0U;
    t_u32 prv = 0U;
    t_u32 v = 0U;

    if (t_list_len(l) != len) {
        bad += 1U;
    }
    if (len == 0U) {
        if ((t_list_first(l) != 0U) || (t_list_last(l) != 0U)) {
            bad += 1U;
        }
    } else {
        if ((t_list_first(l) != ord[0]) || (t_list_last(l) != ord[len - 1U])) {
            bad += 1U;
        }
    }
    cur = t_list_first(l);
    for (i = 0U; i < len; ++i) {
        if ((cur != ord[i]) || (t_list_get_copy(l, cur, &v) != T_LIST_OK) || (v != keys[i])
            || (t_list_next(l, cur, &nxt) != T_LIST_OK)) {
            bad += 1U;
            break;
        }
        cur = nxt;
    }
    if (cur != 0U) {
        bad += 1U;
    }
    cur = t_list_last(l);
    for (i = 0U; i < len; ++i) {
        t_u32 idx = (len - 1U) - i;

        if ((cur != ord[idx]) || (t_list_prev(l, cur, &prv) != T_LIST_OK)) {
            bad += 1U;
            break;
        }
        cur = prv;
    }
    if (cur != 0U) {
        bad += 1U;
    }
    return bad;
}

static int run_lru(void)
{
    static t_list_t l;
    static t_page_space_t sp;
    static t_page_entry_t tbl[T_LIST_PAGES];
    t_u32 ord[8];
    t_u32 keys[8];
    t_u32 len = 0U;
    t_u32 hits = 0U;
    t_u32 misses = 0U;
    t_u32 evictions = 0U;
    t_u32 stale_evicted_ok = 0U;
    t_u32 mismatches = 0U;
    t_u32 i;
    t_u32 fuzz_bad;

    if ((t_page_space_init(&sp, (t_u32)T_LIST_PAGES, tbl, (t_u32)T_LIST_PAGES, &T_PAGE_OPS_NONE)
         != T_PAGE_OK)
        || (t_list_init(&l, &sp) != T_LIST_OK)) {
        return 1;
    }
    for (i = 0U; i < 100U; ++i) {
        t_u32 key = ((i % 3U) == 0U) ? (i % 5U) : (((i * 7U) + 3U) % 12U);
        t_u32 found = 8U;
        t_u32 j;

        for (j = 0U; j < len; ++j) {
            if (keys[j] == key) {
                found = j;
                break;
            }
        }
        if (found < 8U) {
            t_u32 fh = ord[found];
            t_u32 fk = keys[found];

            hits += 1U;
            if (t_list_move_to_front(&l, fh) != T_LIST_OK) {
                mismatches += 1U;
            }
            for (j = found; j > 0U; --j) {
                ord[j] = ord[j - 1U];
                keys[j] = keys[j - 1U];
            }
            ord[0] = fh;
            keys[0] = fk;
        } else {
            t_u32 nh = 0U;

            misses += 1U;
            if (len == 8U) {
                t_u32 victim_h = ord[7];
                t_u32 evicted = 0U;

                if ((t_list_pop_back(&l, &evicted) != T_LIST_OK) || (evicted != keys[7])) {
                    mismatches += 1U;
                }
                evictions += 1U;
                if ((t_list_is_live(&l, victim_h) == T_FALSE)
                    && (t_list_move_to_front(&l, victim_h) == T_LIST_STALE)) {
                    stale_evicted_ok += 1U;
                }
                len = 7U;
            }
            if ((t_list_push_front(&l, &key, &nh) != T_LIST_OK) || (nh == 0U)) {
                mismatches += 1U;
            }
            for (j = len; j > 0U; --j) {
                ord[j] = ord[j - 1U];
                keys[j] = keys[j - 1U];
            }
            ord[0] = nh;
            keys[0] = key;
            len += 1U;
        }
        mismatches += verify_both_dirs(&l, ord, keys, len);
    }
    fuzz_bad = t_list_fuzz_model(42U, 20000U);
    printf("accesses %u\n", (unsigned)(hits + misses));
    printf("hits %u\n", (unsigned)hits);
    printf("misses %u\n", (unsigned)misses);
    printf("evictions %u\n", (unsigned)evictions);
    printf("stale_evicted_ok %u\n", (unsigned)stale_evicted_ok);
    printf("final_len %u\n", (unsigned)len);
    printf("mismatches %u\n", (unsigned)mismatches);
    printf("fuzz_bad %u\n", (unsigned)fuzz_bad);
    return 0;
}

/*
 * Use a fresh list up through one node at a time: every slot serves 4,095
 * nodes and retires, no (slot, generation) pair comes twice, the oldest
 * handles stay stale, and in the end the empty list is FULL.
 */
static int run_retire(void)
{
    static unsigned char seen[T_LIST_PAGES * T_LIST_PER_PAGE][4096];
    static t_list_t l;
    static t_page_space_t sp;
    static t_page_entry_t tbl[T_LIST_PAGES];
    unsigned long total = 0UL;
    unsigned long twice = 0UL;
    unsigned long revived = 0UL;
    t_list_status_t st;
    t_u32 slot;
    t_u32 g;

    if ((t_page_space_init(&sp, (t_u32)T_LIST_PAGES, tbl, (t_u32)T_LIST_PAGES, &T_PAGE_OPS_NONE)
         != T_PAGE_OK)
        || (t_list_init(&l, &sp) != T_LIST_OK)) {
        return 1;
    }
    for (;;) {
        t_u32 v = 1U;
        t_u32 ch = 0U;

        st = t_list_push_front(&l, &v, &ch);
        if (st != T_LIST_OK) {
            break;
        }
        total++;
        twice += seen[t_list_handle_slot(ch)][t_list_handle_gen(ch)];
        seen[t_list_handle_slot(ch)][t_list_handle_gen(ch)] = 1U;
        if (t_list_remove(&l, ch) != T_LIST_OK) {
            return 1;
        }
    }
    for (slot = 0U; slot < (t_u32)(T_LIST_PAGES * T_LIST_PER_PAGE); ++slot) {
        for (g = 1U; g <= (t_u32)T_LIST_GEN_MAX; ++g) {
            revived += (t_list_is_live(&l, t_list_handle_pack(slot, g)) == T_TRUE) ? 1UL : 0UL;
        }
    }
    printf("retire_total %lu\n", total);
    printf("retire_twice %lu\n", twice);
    printf("retire_revived %lu\n", revived);
    printf("retire_end %u\n", (unsigned)st);
    printf("retire_len %u\n", (unsigned)t_list_len(&l));
    return 0;
}

static int run_stale(void)
{
    static t_list_t l;
    static t_page_space_t sp;
    static t_page_entry_t tbl[T_LIST_PAGES];
    t_u32 h[3];
    t_u32 v[3] = { 11U, 22U, 33U };
    t_u32 ord[2];
    t_u32 vals[2];
    t_u32 out = 1234U;
    t_u32 dummy = 5678U;
    const t_u32 *rp = NULL;
    t_u32 *wp = NULL;
    t_u32 stale_h;
    t_u32 popped_h;
    t_u32 popped_v = 0U;
    t_u32 reused_h = 0U;
    t_u32 wrong_gen;
    t_u32 hi_slot;
    t_u32 i;

    if ((t_page_space_init(&sp, (t_u32)T_LIST_PAGES, tbl, (t_u32)T_LIST_PAGES, &T_PAGE_OPS_NONE)
         != T_PAGE_OK)
        || (t_list_init(&l, &sp) != T_LIST_OK)) {
        return 1;
    }
    for (i = 0U; i < 3U; ++i) {
        if (t_list_push_back(&l, &v[i], &h[i]) != T_LIST_OK) {
            return 1;
        }
    }
    stale_h = h[1];
    printf("remove %u\n", (unsigned)t_list_remove(&l, stale_h));
    printf("double_remove %u\n", (unsigned)t_list_remove(&l, stale_h));
    printf("stale_mtf %u\n", (unsigned)t_list_move_to_front(&l, stale_h));
    printf("stale_ins %u\n", (unsigned)t_list_insert_after(&l, stale_h, &dummy, &out));
    printf("stale_next %u\n", (unsigned)t_list_next(&l, stale_h, &out));
    printf("stale_prev %u\n", (unsigned)t_list_prev(&l, stale_h, &out));
    printf("stale_get %u\n", (unsigned)t_list_get_copy(&l, stale_h, &out));
    printf("stale_put %u\n", (unsigned)t_list_put(&l, stale_h, &dummy));
    printf("stale_read %u\n", (unsigned)t_list_get_read(&l, stale_h, &rp));
    printf("stale_write %u\n", (unsigned)t_list_get_write(&l, stale_h, &wp));
    printf("stale_live %u\n", (unsigned)(t_list_is_live(&l, stale_h) == T_TRUE ? 1U : 0U));
    printf("null_remove %u\n", (unsigned)t_list_remove(&l, 0U));
    printf("null_mtf %u\n", (unsigned)t_list_move_to_front(&l, 0U));
    printf("null_release %u\n", (unsigned)t_list_release(&l, 0U));

    wrong_gen = t_list_handle_pack(t_list_handle_slot(h[0]), 9U);
    hi_slot = t_list_handle_pack(999U, 1U);
    printf("wrong_gen %u\n", (unsigned)t_list_move_to_front(&l, wrong_gen));
    printf("hi_slot %u\n", (unsigned)t_list_remove(&l, hi_slot));
    printf("outs_untouched %u\n",
           (unsigned)((out == 1234U) && (rp == NULL) && (wp == NULL) ? 1U : 0U));

    ord[0] = h[0];
    vals[0] = v[0];
    ord[1] = h[2];
    vals[1] = v[2];
    printf("list_intact %u\n", (unsigned)(verify_both_dirs(&l, ord, vals, 2U) == 0U ? 1U : 0U));

    /* Reallocate freed slot and confirm stale_h stays stale after reuse. */
    if (t_list_push_back(&l, &dummy, &reused_h) != T_LIST_OK) {
        return 1;
    }
    printf("reused_slot %u\n",
           (unsigned)(t_list_handle_slot(reused_h) == t_list_handle_slot(stale_h) ? 1U : 0U));
    printf("reused_gen %u\n", (unsigned)t_list_handle_gen(reused_h));
    printf("old_after_reuse %u\n", (unsigned)t_list_remove(&l, stale_h));

    /* Popped handle also goes stale. */
    popped_h = t_list_first(&l);
    if (t_list_pop_front(&l, &popped_v) != T_LIST_OK) {
        return 1;
    }
    printf("popped_stale %u\n", (unsigned)t_list_get_copy(&l, popped_h, &out));

    return run_retire();
}

int main(int argc, char **argv)
{
    if (argc != 2) {
        return 2;
    }
    if (strcmp(argv[1], "lru") == 0) {
        return run_lru();
    }
    if (strcmp(argv[1], "stale") == 0) {
        return run_stale();
    }
    return 2;
}
