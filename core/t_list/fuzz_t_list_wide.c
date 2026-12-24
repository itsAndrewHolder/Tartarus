/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_list_wide.h"

/*
 * Differential fuzz harness for t_list_wide_wide, the list with handles of two
 * words (CP 9.13k). The array model and its operations are those of
 * fuzz_t_list.c, with these differences:
 *   - a refused handle is a stale one, or a stale or live one with one bit of
 *     either word flipped; release refuses it too, and while a live node on
 *     the same page is held it leaves that pin alone;
 *   - no handle is given out twice: the model keeps the last generation of
 *     each slot, and an insert must give a higher one. One operation in ten
 *     moves a free slot to generation 4,294,967,294 or just below a power of
 *     two, so within a run slots retire and generations carry;
 *   - every second start begins with the epoch and the access counter of the
 *     space just below 2^32, so runs cross it.
 * Exports LLVMFuzzerTestOneInput (M10 libFuzzer gate) and
 * t_list_wide_fuzz_model (host driver, fuzz_main_t_list_wide.c).
 */

enum { FUZZ_CAP = T_LIST_WIDE_PAGES * T_LIST_WIDE_PER_PAGE, STALE_CAP = 16 };

typedef struct fuzz_model_s {
    t_list_wide_handle_t ord[FUZZ_CAP];
    t_u32 val[FUZZ_CAP];
    t_u32 len;
    t_list_wide_handle_t stale[STALE_CAP];
    t_u32 stale_len;
    t_u32 stale_pos;
    t_u32 retired;
    t_u32 last[FUZZ_CAP];
    t_u32 starts;
} fuzz_model_t;

t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size);
t_u32 t_list_wide_fuzz_model(t_u32 seed, t_u32 steps);

/* The last generation of a slot. */
static const t_u32 gen_max = (t_u32)0xFFFFFFFFUL;

/* T_TRUE when a and b are the same handle, both words. */
static t_bool same(t_list_wide_handle_t a, t_list_wide_handle_t b)
{
    return ((a.slot == b.slot) && (a.gen == b.gen)) ? T_TRUE : T_FALSE;
}

/* A fresh space, an empty list on it and an empty model. */
static t_bool start(t_list_wide_t *l, t_page_space_t *sp, t_page_entry_t *tbl, fuzz_model_t *m)
{
    t_u32 n = (t_u32)T_LIST_WIDE_PAGES;
    t_bool ok = T_FALSE;
    t_u32 i;

    m->len = 0U;
    m->stale_len = 0U;
    m->stale_pos = 0U;
    m->retired = 0U;
    m->starts = m->starts + 1U;
    for (i = 0U; i < (t_u32)FUZZ_CAP; ++i) {
        m->last[i] = 0U;
    }
    if (t_page_space_init(sp, n, tbl, n, &T_PAGE_OPS_NONE) == T_PAGE_OK) {
        if ((m->starts & 1U) == 0U) {
            /* Test-only reach: a space close to 2^32 changes and accesses. */
            sp->epoch.lo = (t_u32)0xFFFFFFF0UL;
            sp->tick.lo = (t_u32)0xFFFFFFC0UL;
        }
        ok = (t_list_wide_init(l, sp) == T_LIST_WIDE_OK) ? T_TRUE : T_FALSE;
    }
    return ok;
}

/* No slot is left: every one is live or retired. */
static t_bool model_full(const fuzz_model_t *m)
{
    return ((m->len + m->retired) == (t_u32)FUZZ_CAP) ? T_TRUE : T_FALSE;
}

/* The node of h was freed: h is stale for good, and at the last generation its slot retires. */
static void record_stale(fuzz_model_t *m, t_list_wide_handle_t h)
{
    if (h.gen == gen_max) {
        m->retired = m->retired + 1U;
    }
    m->stale[m->stale_pos] = h;
    m->stale_pos = (m->stale_pos + 1U) % (t_u32)STALE_CAP;
    if (m->stale_len < (t_u32)STALE_CAP) {
        m->stale_len = m->stale_len + 1U;
    }
}

static t_bool is_in_model(const fuzz_model_t *m, t_list_wide_handle_t h)
{
    t_u32 i;
    t_bool found = T_FALSE;

    for (i = 0U; i < m->len; ++i) {
        if (same(m->ord[i], h) == T_TRUE) {
            found = T_TRUE;
        }
    }
    return found;
}

/* The handle an insert gave: no node has it, and its generation is new for its slot. */
static t_u32 record_new(fuzz_model_t *m, t_list_wide_handle_t h)
{
    t_u32 bad = 1U;

    if ((h.slot < (t_u32)FUZZ_CAP) && (is_in_model(m, h) == T_FALSE)) {
        if (h.gen > m->last[h.slot]) {
            m->last[h.slot] = h.gen;
            bad = 0U;
        }
    }
    return bad;
}

static t_u32 check_model(t_list_wide_t *l, const t_page_entry_t *tbl, const fuzz_model_t *m)
{
    t_u32 bad = 0U;
    t_u32 i;
    t_list_wide_handle_t cur;
    t_list_wide_handle_t nxt = { 0U, 0U };
    t_list_wide_handle_t prv = { 0U, 0U };
    t_u32 v = 0U;
    t_list_wide_iter_t it;

    if (t_list_wide_len(l) != m->len) {
        bad += 1U;
    }
    if (l->undo_len != 0U) {
        bad += 1U;
    }
    if (m->len == 0U) {
        if ((t_list_wide_first(l).gen != 0U) || (t_list_wide_last(l).gen != 0U)) {
            bad += 1U;
        }
    } else {
        if ((same(t_list_wide_first(l), m->ord[0]) == T_FALSE)
            || (same(t_list_wide_last(l), m->ord[m->len - 1U]) == T_FALSE)) {
            bad += 1U;
        }
    }
    cur = t_list_wide_first(l);
    for (i = 0U; i < m->len; ++i) {
        if (same(cur, m->ord[i]) == T_FALSE) {
            bad += 1U;
        } else {
            if ((t_list_wide_get_copy(l, cur, &v) != T_LIST_WIDE_OK) || (v != m->val[i])) {
                bad += 1U;
            }
            if (t_list_wide_next(l, cur, &nxt) != T_LIST_WIDE_OK) {
                bad += 1U;
            } else {
                cur = nxt;
            }
        }
    }
    if (cur.gen != 0U) {
        bad += 1U;
    }
    cur = t_list_wide_last(l);
    for (i = 0U; i < m->len; ++i) {
        t_u32 idx = (m->len - 1U) - i;

        if (same(cur, m->ord[idx]) == T_FALSE) {
            bad += 1U;
        } else {
            if (t_list_wide_prev(l, cur, &prv) != T_LIST_WIDE_OK) {
                bad += 1U;
            } else {
                cur = prv;
            }
        }
    }
    if (cur.gen != 0U) {
        bad += 1U;
    }
    if (t_list_wide_iter_begin(l, &it) != T_LIST_WIDE_OK) {
        bad += 1U;
    } else {
        for (i = 0U; i < m->len; ++i) {
            t_list_wide_handle_t got = { 0U, 0U };

            if ((t_list_wide_iter_next(l, &it, &got) != T_LIST_WIDE_OK)
                || (same(got, m->ord[i]) == T_FALSE)) {
                bad += 1U;
            }
        }
        if (t_list_wide_iter_next(l, &it, &nxt) != T_LIST_WIDE_END) {
            bad += 1U;
        }
    }
    for (i = 0U; i < (t_u32)T_LIST_WIDE_PAGES; ++i) {
        if (tbl[i].pins != 0U) {
            bad += 1U;
        }
    }
    return bad;
}

static t_u32 run_step(t_list_wide_t *l, fuzz_model_t *m, t_u32 op, t_u32 arg, t_u32 val)
{
    t_u32 bad = 0U;
    t_list_wide_handle_t h = { 0U, 0U };
    t_u32 out = 0U;
    t_u32 i;
    t_list_wide_status_t st;

    if (op == 0U) {
        st = t_list_wide_push_front(l, &val, &h);
        if (model_full(m) == T_TRUE) {
            if (st != T_LIST_WIDE_FULL) {
                bad += 1U;
            }
        } else if ((st != T_LIST_WIDE_OK) || (record_new(m, h) != 0U)) {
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
        st = t_list_wide_push_back(l, &val, &h);
        if (model_full(m) == T_TRUE) {
            if (st != T_LIST_WIDE_FULL) {
                bad += 1U;
            }
        } else if ((st != T_LIST_WIDE_OK) || (record_new(m, h) != 0U)) {
            bad += 1U;
        } else {
            m->ord[m->len] = h;
            m->val[m->len] = val;
            m->len = m->len + 1U;
        }
    } else if (op == 2U) {
        st = t_list_wide_pop_front(l, &out);
        if (m->len == 0U) {
            if (st != T_LIST_WIDE_EMPTY) {
                bad += 1U;
            }
        } else if ((st != T_LIST_WIDE_OK) || (out != m->val[0])) {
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
        st = t_list_wide_pop_back(l, &out);
        if (m->len == 0U) {
            if (st != T_LIST_WIDE_EMPTY) {
                bad += 1U;
            }
        } else if ((st != T_LIST_WIDE_OK) || (out != m->val[m->len - 1U])) {
            bad += 1U;
        } else {
            record_stale(m, m->ord[m->len - 1U]);
            m->len = m->len - 1U;
        }
    } else if (op == 4U) {
        if (m->len > 0U) {
            t_u32 idx = arg % m->len;

            st = t_list_wide_insert_after(l, m->ord[idx], &val, &h);
            if (model_full(m) == T_TRUE) {
                if (st != T_LIST_WIDE_FULL) {
                    bad += 1U;
                }
            } else if ((st != T_LIST_WIDE_OK) || (record_new(m, h) != 0U)) {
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

            st = t_list_wide_remove(l, m->ord[idx]);
            if (st != T_LIST_WIDE_OK) {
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
            t_list_wide_handle_t mh = m->ord[idx];
            t_u32 mv = m->val[idx];

            st = t_list_wide_move_to_front(l, mh);
            if (st != T_LIST_WIDE_OK) {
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
                if (t_list_wide_put(l, m->ord[idx], &val) != T_LIST_WIDE_OK) {
                    bad += 1U;
                } else {
                    m->val[idx] = val;
                }
            } else if (t_list_wide_get_write(l, m->ord[idx], &wp) != T_LIST_WIDE_OK) {
                bad += 1U;
            } else {
                *wp = val;
                m->val[idx] = val;
                if (t_list_wide_release(l, m->ord[idx]) != T_LIST_WIDE_OK) {
                    bad += 1U;
                }
            }
            if (t_list_wide_get_read(l, m->ord[idx], &rp) != T_LIST_WIDE_OK) {
                bad += 1U;
            } else {
                if (*rp != m->val[idx]) {
                    bad += 1U;
                }
                if (t_list_wide_release(l, m->ord[idx]) != T_LIST_WIDE_OK) {
                    bad += 1U;
                }
            }
        }
    } else if (op == 8U) {
        t_u32 s = l->free_head;
        t_u32 gen = gen_max - 1U;

        /* Test-only reach: the next slot to reuse has two generations left, or is at a carry. */
        if ((arg & 3U) == 0U) {
            gen = ((t_u32)1U << ((arg >> 2U) & 31U)) - 1U;
        }
        if (s < (t_u32)FUZZ_CAP) {
            t_u32 f = l->space->table[s / (t_u32)T_LIST_WIDE_PER_PAGE].frame;
            t_u32 k = s % (t_u32)T_LIST_WIDE_PER_PAGE;

            if ((f < (t_u32)T_LIST_WIDE_PAGES) && (l->frames[f][k].gen < gen)) {
                l->frames[f][k].gen = gen;
            }
        }
    } else {
        t_list_wide_handle_t sh = { 0U, 0U };
        t_u32 bit = (t_u32)1U << ((arg >> 8U) & 31U);

        if ((m->stale_len > 0U) && ((arg & 1U) == 0U)) {
            sh = m->stale[(arg >> 4U) % m->stale_len];
        } else if (m->len > 0U) {
            sh = m->ord[(arg >> 4U) % m->len];
        } else {
            sh = h;
        }
        if ((arg & 2U) != 0U) {
            sh.slot = sh.slot ^ bit;
        } else if ((arg & 4U) != 0U) {
            sh.gen = sh.gen ^ bit;
        } else {
            /* A stale handle, or a live one, which is not refused. */
        }
        if (is_in_model(m, sh) == T_FALSE) {
            const t_u32 *srp = NULL;
            t_u32 *swp = NULL;

            if ((t_list_wide_remove(l, sh) != T_LIST_WIDE_STALE)
                || (t_list_wide_move_to_front(l, sh) != T_LIST_WIDE_STALE)
                || (t_list_wide_insert_after(l, sh, &val, &h) != T_LIST_WIDE_STALE)
                || (t_list_wide_next(l, sh, &h) != T_LIST_WIDE_STALE)
                || (t_list_wide_prev(l, sh, &h) != T_LIST_WIDE_STALE)
                || (t_list_wide_get_copy(l, sh, &out) != T_LIST_WIDE_STALE)
                || (t_list_wide_put(l, sh, &val) != T_LIST_WIDE_STALE)
                || (t_list_wide_get_read(l, sh, &srp) != T_LIST_WIDE_STALE)
                || (t_list_wide_get_write(l, sh, &swp) != T_LIST_WIDE_STALE)
                || (t_list_wide_release(l, sh) != T_LIST_WIDE_STALE)
                || (t_list_wide_is_live(l, sh) != T_FALSE)) {
                bad += 1U;
            }
            if (m->len > 0U) {
                /* The same while a node holds its page: check_model() counts the pins. */
                if ((t_list_wide_get_read(l, m->ord[0], &srp) != T_LIST_WIDE_OK)
                    || (t_list_wide_release(l, sh) != T_LIST_WIDE_STALE)
                    || (t_list_wide_release(l, m->ord[0]) != T_LIST_WIDE_OK)) {
                    bad += 1U;
                }
            }
        }
    }
    return bad;
}

t_u32 t_list_wide_fuzz_model(t_u32 seed, t_u32 steps)
{
    static t_list_wide_t l;
    static t_page_space_t sp;
    static t_page_entry_t tbl[T_LIST_WIDE_PAGES];
    static fuzz_model_t m;
    t_u32 rng = (seed == 0U) ? 1U : seed;
    t_u32 s;
    t_u32 bad = 0U;

    m.starts = 0U;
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
    static t_list_wide_t l;
    static t_page_space_t sp;
    static t_page_entry_t tbl[T_LIST_WIDE_PAGES];
    static fuzz_model_t m;
    size_t pos = 0U;
    t_u32 bad = 0U;

    if ((data == NULL) || (size == 0U)) {
        return 0;
    }
    m.starts = 0U;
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
