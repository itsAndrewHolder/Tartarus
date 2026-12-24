/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_list.h"

/*
 * Differential fuzz harness for core/t_list (CP 7.24; D20).
 * Drives random push_front, push_back, pop_front, pop_back, insert_after,
 * remove, move_to_front, get_copy, put, get_read/get_write/release,
 * stale-handle rejection and iteration against an independent array model.
 * One operation in ten moves a free slot to generation 4094, so slots retire
 * within a run and the list shrinks until it is used up; then both start anew.
 * Exports LLVMFuzzerTestOneInput (M10 libFuzzer gate) and t_list_fuzz_model
 * (host differential driver via fuzz_main_t_list.c and Go tests).
 */

enum { FUZZ_CAP = T_LIST_PAGES * T_LIST_PER_PAGE, STALE_CAP = 16 };

typedef struct fuzz_model_s {
    t_u32 ord[FUZZ_CAP];
    t_u32 val[FUZZ_CAP];
    t_u32 len;
    t_u32 stale[STALE_CAP];
    t_u32 stale_len;
    t_u32 stale_pos;
    t_u32 retired;
} fuzz_model_t;

t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size);
t_u32 t_list_fuzz_model(t_u32 seed, t_u32 steps);

/* A fresh space, an empty list on it and an empty model. */
static t_bool start(t_list_t *l, t_page_space_t *sp, t_page_entry_t *tbl, fuzz_model_t *m)
{
    t_u32 n = (t_u32)T_LIST_PAGES;
    t_bool ok = T_FALSE;

    m->len = 0U;
    m->stale_len = 0U;
    m->stale_pos = 0U;
    m->retired = 0U;
    if (t_page_space_init(sp, n, tbl, n, &T_PAGE_OPS_NONE) == T_PAGE_OK) {
        ok = (t_list_init(l, sp) == T_LIST_OK) ? T_TRUE : T_FALSE;
    }
    return ok;
}

/* No slot is left: every one is live or retired. */
static t_bool model_full(const fuzz_model_t *m)
{
    return ((m->len + m->retired) == (t_u32)FUZZ_CAP) ? T_TRUE : T_FALSE;
}

/* The node of h was freed: h is stale for good, and at 4095 its slot retires. */
static void record_stale(fuzz_model_t *m, t_u32 h)
{
    if (t_list_handle_gen(h) == (t_u32)T_LIST_GEN_MAX) {
        m->retired = m->retired + 1U;
    }
    m->stale[m->stale_pos] = h;
    m->stale_pos = (m->stale_pos + 1U) % (t_u32)STALE_CAP;
    if (m->stale_len < (t_u32)STALE_CAP) {
        m->stale_len = m->stale_len + 1U;
    }
}

static t_bool is_in_model(const fuzz_model_t *m, t_u32 h)
{
    t_u32 i;
    t_bool found = T_FALSE;

    for (i = 0U; i < m->len; ++i) {
        if (m->ord[i] == h) {
            found = T_TRUE;
        }
    }
    return found;
}

static t_u32 check_model(t_list_t *l, const t_page_entry_t *tbl, const fuzz_model_t *m)
{
    t_u32 bad = 0U;
    t_u32 i;
    t_u32 cur;
    t_u32 nxt = 0U;
    t_u32 prv = 0U;
    t_u32 v = 0U;
    t_list_iter_t it;

    if (t_list_len(l) != m->len) {
        bad += 1U;
    }
    if (l->undo_len != 0U) {
        bad += 1U;
    }
    if (m->len == 0U) {
        if ((t_list_first(l) != 0U) || (t_list_last(l) != 0U)) {
            bad += 1U;
        }
    } else {
        if ((t_list_first(l) != m->ord[0]) || (t_list_last(l) != m->ord[m->len - 1U])) {
            bad += 1U;
        }
    }
    cur = t_list_first(l);
    for (i = 0U; i < m->len; ++i) {
        if (cur != m->ord[i]) {
            bad += 1U;
        } else {
            if ((t_list_get_copy(l, cur, &v) != T_LIST_OK) || (v != m->val[i])) {
                bad += 1U;
            }
            if (t_list_next(l, cur, &nxt) != T_LIST_OK) {
                bad += 1U;
            } else {
                cur = nxt;
            }
        }
    }
    if (cur != 0U) {
        bad += 1U;
    }
    cur = t_list_last(l);
    for (i = 0U; i < m->len; ++i) {
        t_u32 idx = (m->len - 1U) - i;

        if (cur != m->ord[idx]) {
            bad += 1U;
        } else {
            if (t_list_prev(l, cur, &prv) != T_LIST_OK) {
                bad += 1U;
            } else {
                cur = prv;
            }
        }
    }
    if (cur != 0U) {
        bad += 1U;
    }
    if (t_list_iter_begin(l, &it) != T_LIST_OK) {
        bad += 1U;
    } else {
        for (i = 0U; i < m->len; ++i) {
            t_u32 got = 0U;

            if ((t_list_iter_next(l, &it, &got) != T_LIST_OK) || (got != m->ord[i])) {
                bad += 1U;
            }
        }
        if (t_list_iter_next(l, &it, &v) != T_LIST_END) {
            bad += 1U;
        }
    }
    for (i = 0U; i < (t_u32)T_LIST_PAGES; ++i) {
        if (tbl[i].pins != 0U) {
            bad += 1U;
        }
    }
    return bad;
}

static t_u32 run_step(t_list_t *l, fuzz_model_t *m, t_u32 op, t_u32 arg, t_u32 val)
{
    t_u32 bad = 0U;
    t_u32 h = 0U;
    t_u32 out = 0U;
    t_u32 i;
    t_list_status_t st;

    if (op == 0U) {
        st = t_list_push_front(l, &val, &h);
        if (model_full(m) == T_TRUE) {
            if (st != T_LIST_FULL) {
                bad += 1U;
            }
        } else if ((st != T_LIST_OK) || (h == 0U) || (is_in_model(m, h) == T_TRUE)) {
            bad += 1U;
        } else {
            for (i = m->len; i > 0U; --i) {
                m->ord[i] = m->ord[i - 1U];
                m->val[i] = m->val[i - 1U];
            }
            m->ord[0] = h;
            m->val[0] = val;
            m->len = m->len + 1U;
        }
    } else if (op == 1U) {
        st = t_list_push_back(l, &val, &h);
        if (model_full(m) == T_TRUE) {
            if (st != T_LIST_FULL) {
                bad += 1U;
            }
        } else if ((st != T_LIST_OK) || (h == 0U) || (is_in_model(m, h) == T_TRUE)) {
            bad += 1U;
        } else {
            m->ord[m->len] = h;
            m->val[m->len] = val;
            m->len = m->len + 1U;
        }
    } else if (op == 2U) {
        st = t_list_pop_front(l, &out);
        if (m->len == 0U) {
            if (st != T_LIST_EMPTY) {
                bad += 1U;
            }
        } else if ((st != T_LIST_OK) || (out != m->val[0])) {
            bad += 1U;
        } else {
            record_stale(m, m->ord[0]);
            for (i = 0U; (i + 1U) < m->len; ++i) {
                m->ord[i] = m->ord[i + 1U];
                m->val[i] = m->val[i + 1U];
            }
            m->len = m->len - 1U;
        }
    } else if (op == 3U) {
        st = t_list_pop_back(l, &out);
        if (m->len == 0U) {
            if (st != T_LIST_EMPTY) {
                bad += 1U;
            }
        } else if ((st != T_LIST_OK) || (out != m->val[m->len - 1U])) {
            bad += 1U;
        } else {
            record_stale(m, m->ord[m->len - 1U]);
            m->len = m->len - 1U;
        }
    } else if (op == 4U) {
        if (m->len > 0U) {
            t_u32 idx = arg % m->len;

            st = t_list_insert_after(l, m->ord[idx], &val, &h);
            if (model_full(m) == T_TRUE) {
                if (st != T_LIST_FULL) {
                    bad += 1U;
                }
            } else if ((st != T_LIST_OK) || (h == 0U) || (is_in_model(m, h) == T_TRUE)) {
                bad += 1U;
            } else {
                for (i = m->len; i > (idx + 1U); --i) {
                    m->ord[i] = m->ord[i - 1U];
                    m->val[i] = m->val[i - 1U];
                }
                m->ord[idx + 1U] = h;
                m->val[idx + 1U] = val;
                m->len = m->len + 1U;
            }
        }
    } else if (op == 5U) {
        if (m->len > 0U) {
            t_u32 idx = arg % m->len;

            st = t_list_remove(l, m->ord[idx]);
            if (st != T_LIST_OK) {
                bad += 1U;
            } else {
                record_stale(m, m->ord[idx]);
                for (i = idx; (i + 1U) < m->len; ++i) {
                    m->ord[i] = m->ord[i + 1U];
                    m->val[i] = m->val[i + 1U];
                }
                m->len = m->len - 1U;
            }
        }
    } else if (op == 6U) {
        if (m->len > 0U) {
            t_u32 idx = arg % m->len;
            t_u32 mh = m->ord[idx];
            t_u32 mv = m->val[idx];

            st = t_list_move_to_front(l, mh);
            if (st != T_LIST_OK) {
                bad += 1U;
            } else {
                for (i = idx; i > 0U; --i) {
                    m->ord[i] = m->ord[i - 1U];
                    m->val[i] = m->val[i - 1U];
                }
                m->ord[0] = mh;
                m->val[0] = mv;
            }
        }
    } else if (op == 7U) {
        if (m->len > 0U) {
            t_u32 idx = arg % m->len;
            t_u32 *wp = NULL;
            const t_u32 *rp = NULL;

            if ((arg & 1U) == 0U) {
                if (t_list_put(l, m->ord[idx], &val) != T_LIST_OK) {
                    bad += 1U;
                } else {
                    m->val[idx] = val;
                }
            } else if (t_list_get_write(l, m->ord[idx], &wp) != T_LIST_OK) {
                bad += 1U;
            } else {
                *wp = val;
                m->val[idx] = val;
                if (t_list_release(l, m->ord[idx]) != T_LIST_OK) {
                    bad += 1U;
                }
            }
            if (t_list_get_read(l, m->ord[idx], &rp) != T_LIST_OK) {
                bad += 1U;
            } else {
                if (*rp != m->val[idx]) {
                    bad += 1U;
                }
                if (t_list_release(l, m->ord[idx]) != T_LIST_OK) {
                    bad += 1U;
                }
            }
        }
    } else if (op == 8U) {
        t_u32 s = l->free_head;

        /* Test-only reach: the next slot to reuse has two generations left. */
        if (s < (t_u32)FUZZ_CAP) {
            t_u32 f = l->space->table[s / (t_u32)T_LIST_PER_PAGE].frame;
            t_u32 k = s % (t_u32)T_LIST_PER_PAGE;

            if ((f < (t_u32)T_LIST_PAGES) && (l->frames[f][k].meta < 4094U)) {
                l->frames[f][k].meta = 4094U;
            }
        }
    } else {
        t_u32 sh = 0U;

        if (m->stale_len > 0U) {
            sh = m->stale[arg % m->stale_len];
        }
        if (is_in_model(m, sh) == T_FALSE) {
            const t_u32 *srp = NULL;
            t_u32 *swp = NULL;

            if ((t_list_remove(l, sh) != T_LIST_STALE)
                || (t_list_move_to_front(l, sh) != T_LIST_STALE)
                || (t_list_insert_after(l, sh, &val, &out) != T_LIST_STALE)
                || (t_list_next(l, sh, &out) != T_LIST_STALE)
                || (t_list_prev(l, sh, &out) != T_LIST_STALE)
                || (t_list_get_copy(l, sh, &out) != T_LIST_STALE)
                || (t_list_put(l, sh, &val) != T_LIST_STALE)
                || (t_list_get_read(l, sh, &srp) != T_LIST_STALE)
                || (t_list_get_write(l, sh, &swp) != T_LIST_STALE)
                || (t_list_is_live(l, sh) != T_FALSE)) {
                bad += 1U;
            }
        }
    }
    return bad;
}

t_u32 t_list_fuzz_model(t_u32 seed, t_u32 steps)
{
    static t_list_t l;
    static t_page_space_t sp;
    static t_page_entry_t tbl[T_LIST_PAGES];
    static fuzz_model_t m;
    t_u32 rng = (seed == 0U) ? 1U : seed;
    t_u32 s;
    t_u32 bad = 0U;

    if (start(&l, &sp, tbl, &m) == T_FALSE) {
        return 1U;
    }
    for (s = 0U; s < steps; ++s) {
        t_u32 op;
        t_u32 arg;
        t_u32 val;

        rng = t_wrap_add_u32(t_wrap_mul_u32(rng, (t_u32)1664525UL), (t_u32)1013904223UL);
        op = (rng >> 16U) % 10U;
        rng = t_wrap_add_u32(t_wrap_mul_u32(rng, (t_u32)1664525UL), (t_u32)1013904223UL);
        arg = rng >> 16U;
        rng = t_wrap_add_u32(t_wrap_mul_u32(rng, (t_u32)1664525UL), (t_u32)1013904223UL);
        val = rng;
        bad += run_step(&l, &m, op, arg, val);
        if ((s & 3U) == 0U) {
            bad += check_model(&l, tbl, &m);
        }
        if ((m.retired == (t_u32)FUZZ_CAP) && ((arg & 7U) == 0U)) {
            bad += (start(&l, &sp, tbl, &m) == T_TRUE) ? 0U : 1U;
        }
    }
    bad += check_model(&l, tbl, &m);
    return bad;
}

t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size)
{
    static t_list_t l;
    static t_page_space_t sp;
    static t_page_entry_t tbl[T_LIST_PAGES];
    static fuzz_model_t m;
    size_t pos = 0U;
    t_u32 bad = 0U;

    if ((data == NULL) || (size == 0U)) {
        return 0;
    }
    if (start(&l, &sp, tbl, &m) == T_FALSE) {
        return 0;
    }
    while ((pos + 3U) <= size) {
        t_u32 op = ((t_u32)data[pos] & 0xFFU) % 10U;
        t_u32 arg = (t_u32)data[pos + 1U] & 0xFFU;
        t_u32 val = (t_u32)data[pos + 2U] & 0xFFU;

        bad += run_step(&l, &m, op, arg, val);
        if ((m.retired == (t_u32)FUZZ_CAP) && ((arg & 7U) == 0U)) {
            bad += (start(&l, &sp, tbl, &m) == T_TRUE) ? 0U : 1U;
        }
        pos += 3U;
    }
    bad += check_model(&l, tbl, &m);
    t_assert((bad == 0U) ? T_TRUE : T_FALSE);
    return 0;
}
