/*
 * Host driver for TestMapStress (CP 7.8) over two generated map instances
 * with 13 entry pages (208 entries, 416 index slots): sm (byte keys, 26 key
 * pages) and wm (t_u32 keys), both with t_u32 values. argv[1] picks a mode
 * and the driver prints "key value" lines the Go test checks:
 *   churn - 200 identifier-like names with long common prefixes (the shape
 *           of a verifier's identifier table) go in, then 8 more fill the
 *           map and one more is FULL (1) with nothing changed; deletes and
 *           puts slide a window of live keys over 2000 names, so used
 *           reaches the capacity again and again and the map compacts,
 *           with every live key found, every deleted one NOT_FOUND (2) and
 *           iteration in insertion order; t_u32 keys forced onto one slot
 *           (and onto the last slot, so probes wrap) keep their chains
 *           through deletes; and 200 000 random operations on each map
 *           agree with a plain-array oracle that scans linearly.
 */
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "sm.h"
#include "wm.h"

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

enum { NAMES = 2000, NLEN = 48 };

static sm_t sm;
static t_page_space_t sspace;
static t_page_entry_t stable[SM_PAGES];
static wm_t wm;
static t_page_space_t wspace;
static t_page_entry_t wtable[WM_PAGES];

static char names[NAMES][NLEN];
static t_u32 nlen[NAMES];

/* Oracle: parallel arrays in insertion order, linear scan. */
static t_u32 o_key[SM_CAPACITY];
static t_u32 o_val[SM_CAPACITY];
static t_u32 o_n;

static t_u32 lcg = 1U;

static t_u32 rnd(void)
{
    lcg = (lcg * 1664525UL + 1013904223UL) & 0xFFFFFFFFUL;
    return lcg >> 8;
}

static void start(void)
{
    t_u32 ns = (t_u32)SM_PAGES;
    t_u32 nw = (t_u32)WM_PAGES;

    if (t_page_space_init(&sspace, ns, stable, ns, &T_PAGE_OPS_NONE) != T_PAGE_OK ||
        sm_init(&sm, &sspace) != SM_OK ||
        t_page_space_init(&wspace, nw, wtable, nw, &T_PAGE_OPS_NONE) != T_PAGE_OK ||
        wm_init(&wm, &wspace) != WM_OK) {
        printf("init failed\n");
        exit(1);
    }
}

static const char *const prefixes[5] = {
    "zeus_ctx_state_", "zeus_ctx_stack_", "zeus_expr_node_", "zeus_type_table_", "zeus_decl_scope_"
};

static void make_names(void)
{
    t_u32 i;

    for (i = 0U; i < (t_u32)NAMES; ++i) {
        sprintf(names[i], "%s%lu_%lu", prefixes[i % 5U], (unsigned long)(i / 5U), (unsigned long)(i * 7919UL % 1000UL));
        nlen[i] = (t_u32)strlen(names[i]);
    }
}

static sm_status_t sput(t_u32 i, t_u32 v)
{
    t_bytes_t view;
    view.ptr = (const t_u8 *)names[i];
    view.len = nlen[i];
    return sm_put(&sm, view, &v);
}

static sm_status_t sget(t_u32 i, t_u32 *v)
{
    t_bytes_t view;
    view.ptr = (const t_u8 *)names[i];
    view.len = nlen[i];
    return sm_get(&sm, view, v);
}

static sm_status_t sdel(t_u32 i)
{
    t_bytes_t view;
    view.ptr = (const t_u8 *)names[i];
    view.len = nlen[i];
    return sm_del(&sm, view);
}

static t_u32 pins(const t_page_entry_t *t, t_u32 n)
{
    t_u32 i;
    t_u32 s = 0U;

    for (i = 0U; i < n; ++i) {
        s += t[i].pins;
    }
    return s;
}

/* Count names lo..hi-1 found with value = index, and names outside it NOT_FOUND. */
static t_u32 check_window(t_u32 lo, t_u32 hi, t_u32 upto)
{
    t_u32 i;
    t_u32 ok = 0U;
    t_u32 v = 0U;

    for (i = 0U; i < upto; ++i) {
        sm_status_t st = sget(i, &v);
        if (i >= lo && i < hi) {
            ok += (st == SM_OK && v == i) ? 1U : 0U;
        } else {
            ok += (st == SM_NOT_FOUND) ? 1U : 0U;
        }
    }
    return ok;
}

/* Iterate sm and count keys that come in order lo, lo+1, ... with matching bytes and values. */
static t_u32 iter_in_order(t_u32 lo)
{
    sm_iter_t it;
    t_u8 kb[NLEN];
    t_u32 kl = 0U;
    t_u32 v = 0U;
    t_u32 n = 0U;
    sm_status_t st;

    (void)sm_iter_begin(&sm, &it);
    st = sm_iter_next(&sm, &it, kb, (t_u32)NLEN, &kl, &v);
    while (st == SM_OK) {
        if (v == lo + n && kl == nlen[lo + n] && memcmp(kb, names[lo + n], kl) == 0) {
            n++;
        }
        st = sm_iter_next(&sm, &it, kb, (t_u32)NLEN, &kl, &v);
    }
    return (st == SM_END) ? n : 0U;
}

static void bytes_churn(void)
{
    t_u32 i;
    t_u32 v = 0U;
    t_u32 lo = 0U;
    t_u32 hi = 0U;
    t_u32 compactions = 0U;
    t_u32 bad = 0U;
    t_page_count_t epoch;
    t_page_count_t now;

    for (i = 0U; i < 200U; ++i) {
        bad += (sput(i, i) == SM_OK) ? 0U : 1U;
    }
    printf("names_put %lu\n", (unsigned long)(200U - bad));
    printf("names_found %lu\n", (unsigned long)check_window(0U, 200U, 200U));
    printf("names_in_order %lu\n", (unsigned long)iter_in_order(0U));
    for (i = 200U; i < (t_u32)SM_CAPACITY; ++i) {
        bad += (sput(i, i) == SM_OK) ? 0U : 1U;
    }
    hi = (t_u32)SM_CAPACITY;
    epoch = t_page_epoch(&sspace);
    printf("cap %lu\n", (unsigned long)sm_cap(&sm));
    printf("full %d\n", (int)sput(hi, hi));
    printf("len_after_full %lu\n", (unsigned long)sm_len(&sm));
    now = t_page_epoch(&sspace);
    printf("epoch_moved %d\n", (now.hi != epoch.hi || now.lo != epoch.lo) ? 1 : 0);
    printf("intact %lu\n", (unsigned long)check_window(0U, hi, hi + 1U));
    printf("overwrite_full %d\n", (int)sput(3U, 3U));
    v = 0U;
    (void)sget(3U, &v);
    printf("overwrite_value %lu\n", (unsigned long)v);

    /* Slide a window of live keys: delete the oldest, add the next name. */
    while (hi < (t_u32)NAMES) {
        t_u32 used_before = sm.used;

        if (sdel(lo) != SM_OK) {
            bad++;
        }
        lo++;
        if (sput(hi, hi) != SM_OK) {
            bad++;
        }
        hi++;
        if (sm.used < used_before) {
            compactions++;
        }
        if ((rnd() & 3U) == 0U && hi < (t_u32)NAMES) {
            /* Shrink the window now and then, so dead keys accumulate. */
            if (sdel(lo) != SM_OK) {
                bad++;
            }
            lo++;
        }
        if (hi - lo < 100U && hi < (t_u32)NAMES) {
            if (sput(hi, hi) != SM_OK) {
                bad++;
            }
            hi++;
        }
    }
    printf("churn_bad %lu\n", (unsigned long)bad);
    printf("churn_compactions_ge_5 %d\n", (compactions >= 5U) ? 1 : 0);
    printf("churn_len_ok %d\n", (sm_len(&sm) == hi - lo) ? 1 : 0);
    printf("churn_window_ok %d\n", (check_window(lo, hi, (t_u32)NAMES) == (t_u32)NAMES) ? 1 : 0);
    printf("churn_in_order_ok %d\n", (iter_in_order(lo) == hi - lo) ? 1 : 0);
    printf("churn_pins %lu\n", (unsigned long)pins(stable, (t_u32)SM_PAGES));
    printf("clear %d\n", (int)sm_clear(&sm));
    printf("after_clear_found %lu\n", (unsigned long)(check_window(0U, 0U, (t_u32)NAMES) == (t_u32)NAMES));
}

static void u32_collisions(void)
{
    t_u32 chain[64];
    t_u32 wrap[8];
    t_u32 nc = 0U;
    t_u32 nw = 0U;
    t_u32 k;
    t_u32 i;
    t_u32 v = 0U;
    t_u32 found = 0U;
    t_u32 gone = 0U;
    wm_iter_t it;
    t_u32 ik = 0U;
    t_u32 order = 0U;
    wm_status_t st;

    for (k = 0U; nc < 64U || nw < 8U; ++k) {
        t_u32 s = wm_hash(k) % (t_u32)WM_SLOTS;
        if (s == 5U && nc < 64U) {
            chain[nc++] = k;
        } else if (s == (t_u32)WM_SLOTS - 1U && nw < 8U) {
            wrap[nw++] = k;
        }
    }
    for (i = 0U; i < 8U; ++i) {
        v = 1000U + i;
        found += (wm_put(&wm, wrap[i], &v) == WM_OK) ? 1U : 0U;
    }
    for (i = 0U; i < 64U; ++i) {
        v = i;
        found += (wm_put(&wm, chain[i], &v) == WM_OK) ? 1U : 0U;
    }
    printf("collide_put %lu\n", (unsigned long)found);
    found = 0U;
    for (i = 0U; i < 64U; i += 2U) {
        found += (wm_del(&wm, chain[i]) == WM_OK) ? 1U : 0U;
    }
    printf("collide_del %lu\n", (unsigned long)found);
    found = 0U;
    for (i = 0U; i < 64U; ++i) {
        st = wm_get(&wm, chain[i], &v);
        if ((i & 1U) == 0U) {
            gone += (st == WM_NOT_FOUND) ? 1U : 0U;
        } else {
            found += (st == WM_OK && v == i) ? 1U : 0U;
        }
    }
    for (i = 0U; i < 8U; ++i) {
        found += (wm_get(&wm, wrap[i], &v) == WM_OK && v == 1000U + i) ? 1U : 0U;
    }
    printf("collide_found %lu\n", (unsigned long)found);
    printf("collide_gone %lu\n", (unsigned long)gone);
    v = 77U;
    printf("collide_reput %d\n", (int)wm_put(&wm, chain[0], &v));
    (void)wm_iter_begin(&wm, &it);
    i = 0U;
    st = wm_iter_next(&wm, &it, &ik, &v);
    while (st == WM_OK) {
        /* Expected order: the 8 wrap keys, the odd chain keys, then chain[0]. */
        t_u32 want = (i < 8U) ? wrap[i] : ((i < 40U) ? chain[(i - 8U) * 2U + 1U] : chain[0]);
        order += (ik == want) ? 1U : 0U;
        i++;
        st = wm_iter_next(&wm, &it, &ik, &v);
    }
    printf("collide_order %lu\n", (unsigned long)order);
    printf("collide_pins %lu\n", (unsigned long)pins(wtable, (t_u32)WM_PAGES));
    (void)wm_clear(&wm);
}

/* Random operations on wm against the linear-scan oracle. */
static t_u32 u32_oracle(t_u32 steps)
{
    t_u32 s;
    t_u32 bad = 0U;

    o_n = 0U;
    for (s = 0U; s < steps; ++s) {
        t_u32 r = rnd();
        t_u32 key = (r >> 4) % 300U;
        t_u32 op = r & 7U;
        t_u32 j;
        t_u32 at = o_n;
        t_u32 v = 0U;

        for (j = 0U; j < o_n; ++j) {
            if (o_key[j] == key) {
                at = j;
            }
        }
        if (op < 4U) {
            wm_status_t st;
            v = s;
            st = wm_put(&wm, key, &v);
            if (at < o_n) {
                bad += (st == WM_OK) ? 0U : 1U;
                o_val[at] = s;
            } else if (o_n == (t_u32)WM_CAPACITY) {
                bad += (st == WM_FULL) ? 0U : 1U;
            } else {
                bad += (st == WM_OK) ? 0U : 1U;
                o_key[o_n] = key;
                o_val[o_n] = s;
                o_n++;
            }
        } else if (op < 6U) {
            wm_status_t st = wm_get(&wm, key, &v);
            bad += (at < o_n) ? ((st == WM_OK && v == o_val[at]) ? 0U : 1U) : ((st == WM_NOT_FOUND) ? 0U : 1U);
        } else if (op == 6U) {
            wm_status_t st = wm_del(&wm, key);
            if (at < o_n) {
                bad += (st == WM_OK) ? 0U : 1U;
                for (j = at; j + 1U < o_n; ++j) {
                    o_key[j] = o_key[j + 1U];
                    o_val[j] = o_val[j + 1U];
                }
                o_n--;
            } else {
                bad += (st == WM_NOT_FOUND) ? 0U : 1U;
            }
        } else {
            wm_iter_t it;
            t_u32 ik = 0U;
            t_u32 n = 0U;
            wm_status_t st;

            (void)wm_iter_begin(&wm, &it);
            st = wm_iter_next(&wm, &it, &ik, &v);
            while (st == WM_OK) {
                bad += (n < o_n && ik == o_key[n] && v == o_val[n]) ? 0U : 1U;
                n++;
                st = wm_iter_next(&wm, &it, &ik, &v);
            }
            bad += (st == WM_END && n == o_n) ? 0U : 1U;
        }
        bad += (wm_len(&wm) == o_n) ? 0U : 1U;
    }
    bad += pins(wtable, (t_u32)WM_PAGES);
    return bad;
}

/* Random operations on sm (names 0..299 as keys) against the oracle. */
static t_u32 bytes_oracle(t_u32 steps)
{
    t_u32 s;
    t_u32 bad = 0U;

    o_n = 0U;
    (void)sm_clear(&sm);
    for (s = 0U; s < steps; ++s) {
        t_u32 r = rnd();
        t_u32 key = (r >> 4) % 300U;
        t_u32 op = r & 7U;
        t_u32 j;
        t_u32 at = o_n;
        t_u32 v = 0U;

        for (j = 0U; j < o_n; ++j) {
            if (o_key[j] == key) {
                at = j;
            }
        }
        if (op < 4U) {
            sm_status_t st = sput(key, s);
            if (at < o_n) {
                bad += (st == SM_OK) ? 0U : 1U;
                o_val[at] = s;
            } else if (o_n == (t_u32)SM_CAPACITY) {
                bad += (st == SM_FULL) ? 0U : 1U;
            } else {
                bad += (st == SM_OK) ? 0U : 1U;
                o_key[o_n] = key;
                o_val[o_n] = s;
                o_n++;
            }
        } else if (op < 6U) {
            sm_status_t st = sget(key, &v);
            bad += (at < o_n) ? ((st == SM_OK && v == o_val[at]) ? 0U : 1U) : ((st == SM_NOT_FOUND) ? 0U : 1U);
        } else if (op == 6U) {
            sm_status_t st = sdel(key);
            if (at < o_n) {
                bad += (st == SM_OK) ? 0U : 1U;
                for (j = at; j + 1U < o_n; ++j) {
                    o_key[j] = o_key[j + 1U];
                    o_val[j] = o_val[j + 1U];
                }
                o_n--;
            } else {
                bad += (st == SM_NOT_FOUND) ? 0U : 1U;
            }
        } else {
            sm_iter_t it;
            t_u8 kb[NLEN];
            t_u32 kl = 0U;
            t_u32 n = 0U;
            sm_status_t st;

            (void)sm_iter_begin(&sm, &it);
            st = sm_iter_next(&sm, &it, kb, (t_u32)NLEN, &kl, &v);
            while (st == SM_OK) {
                bad += (n < o_n && kl == nlen[o_key[n]] && memcmp(kb, names[o_key[n]], kl) == 0 && v == o_val[n]) ? 0U : 1U;
                n++;
                st = sm_iter_next(&sm, &it, kb, (t_u32)NLEN, &kl, &v);
            }
            bad += (st == SM_END && n == o_n) ? 0U : 1U;
        }
        bad += (sm_len(&sm) == o_n) ? 0U : 1U;
    }
    bad += pins(stable, (t_u32)SM_PAGES);
    return bad;
}

int main(int argc, char **argv)
{
    if (argc != 2 || strcmp(argv[1], "churn") != 0) {
        printf("usage: map_stress churn\n");
        return 2;
    }
    start();
    make_names();
    bytes_churn();
    u32_collisions();
    printf("oracle_u32_bad %lu\n", (unsigned long)u32_oracle(200000U));
    printf("oracle_bytes_bad %lu\n", (unsigned long)bytes_oracle(200000U));
    return 0;
}
