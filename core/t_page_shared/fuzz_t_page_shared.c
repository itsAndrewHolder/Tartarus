/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_page_shared.h"
#include "t_arch_mock.c"

/*
 * Reference-model harness for the page guard (CP 9.9). Each input byte is one
 * operation on a guard over 3 pages and 2 frames with a backend that fails
 * when the byte's top bit asks it to: enter (when free), pin a page, unpin a
 * page, leave, bump the epoch. A model keeps the lock flag and every page's
 * pin count and predicts each status: leave is NOT_LOCKED when free,
 * PIN_ACROSS_UNLOCK (lock kept) with any page pinned, OK otherwise. After
 * each operation the lock word, the pin counts and the frame uniqueness of
 * resident pages must match the model.
 */

t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size);
t_u32 t_page_shared_fuzz_model(t_u32 seed, t_u32 steps);

enum { FZ_PAGES = 3, FZ_FRAMES = 2 };

static t_bool fz_fail;

static t_page_status_t fz_transfer(t_u32 page, t_u32 frame)
{
    t_assert(((page < (t_u32)FZ_PAGES) && (frame < (t_u32)FZ_FRAMES)) ? T_TRUE : T_FALSE);
    return (fz_fail == T_TRUE) ? T_PAGE_BACKEND_FAULT : T_PAGE_OK;
}

static const t_page_ops_t fz_ops = { &fz_transfer, &fz_transfer };

static t_bool fz_resident(const t_page_entry_t *e)
{
    return (t_bits_get_u32(e->flags, (t_u32)T_PAGE_STATE_LSB, (t_u32)T_PAGE_STATE_WIDTH)
            != (t_u32)T_PAGE_ABSENT) ? T_TRUE : T_FALSE;
}

static t_i32 fz_check(const t_page_shared_t *guard, const t_page_entry_t *table,
                      const t_u32 *pins, t_bool held)
{
    t_i32 rc = 0;
    t_u32 i;
    t_u32 j;

    if (t_atomic_u32_load_relaxed(&guard->lock.word) != ((held == T_TRUE) ? 1U : 0U)) {
        rc = 1;
    }
    for (i = 0U; i < (t_u32)FZ_PAGES; ++i) {
        if (table[i].pins != pins[i]) {
            rc = 2;
        }
        for (j = i + 1U; j < (t_u32)FZ_PAGES; ++j) {
            if ((fz_resident(&table[i]) == T_TRUE) && (fz_resident(&table[j]) == T_TRUE)
                && (table[i].frame == table[j].frame)) {
                rc = 3;
            }
        }
    }
    return rc;
}

static t_page_shared_status_t fz_expected_leave(const t_u32 *pins, t_bool held)
{
    t_page_shared_status_t want = T_PAGE_SHARED_NOT_LOCKED;

    if ((pins[0] + pins[1] + pins[2]) != 0U) {
        want = T_PAGE_SHARED_PIN_ACROSS_UNLOCK;
    } else if (held == T_TRUE) {
        want = T_PAGE_SHARED_OK;
    } else {
        /* Free and unpinned: the lock was not held. */
    }
    return want;
}

static t_i32 run_trial(const t_u8 *data, size_t size)
{
    static t_page_entry_t table[FZ_PAGES];
    static t_page_space_t space;
    static t_page_shared_t guard;
    t_u32 pins[FZ_PAGES] = { 0U, 0U, 0U };
    t_bool held = T_FALSE;
    t_i32 rc = 10;
    size_t i;
    t_u32 k;

    if (t_page_space_init(&space, (t_u32)FZ_FRAMES, table, (t_u32)FZ_PAGES, &fz_ops) == T_PAGE_OK) {
        if (t_page_shared_init(&guard, &space) == T_PAGE_SHARED_OK) {
            rc = 0;
        }
    }
    for (i = 0U; (i < size) && (rc == 0); ++i) {
        t_u32 op = (t_u32)data[i] & 7U;
        t_u32 page = ((t_u32)data[i] >> 3U) % (t_u32)FZ_PAGES;
        t_u32 frame = 0U;

        fz_fail = (((t_u32)data[i] & 0x80U) != 0U) ? T_TRUE : T_FALSE;
        if (op == 0U) {
            if (held == T_FALSE) {
                t_page_shared_enter(&guard);
                held = T_TRUE;
            }
        } else if ((op == 1U) || (op == 2U)) {
            if (held == T_TRUE) {
                t_bool for_write = (op == 2U) ? T_TRUE : T_FALSE;
                t_page_status_t st = t_page_pin(&space, page, for_write, &frame);

                if (st == T_PAGE_OK) {
                    ++pins[page];
                    if ((frame >= (t_u32)FZ_FRAMES) || (frame != table[page].frame)) {
                        rc = 4;
                    }
                } else if ((st != T_PAGE_BACKEND_FAULT) && (st != T_PAGE_NO_VICTIM)) {
                    rc = 5;
                } else {
                    /* A failed transfer or a full set of pinned frames takes no pin. */
                }
            }
        } else if (op == 3U) {
            if ((held == T_TRUE) && (pins[page] != 0U)) {
                if (t_page_unpin(&space, page) != T_PAGE_OK) {
                    rc = 6;
                }
                --pins[page];
            }
        } else if ((op == 4U) || (op == 5U)) {
            t_page_shared_status_t want = fz_expected_leave(pins, held);

            if (t_page_shared_leave(&guard) != want) {
                rc = 7;
            }
            if (want == T_PAGE_SHARED_OK) {
                held = T_FALSE;
            }
        } else {
            if (held == T_TRUE) {
                t_page_count_t before = t_page_epoch(&space);
                t_page_count_t now;

                if (t_page_epoch_bump(&space) != T_PAGE_OK) {
                    rc = 8;
                }
                /* The epoch advanced by exactly one (a run stays below 2^32 steps). */
                now = t_page_epoch(&space);
                if ((now.hi != before.hi) || (now.lo != (before.lo + 1U))) {
                    rc = 8;
                }
            }
        }
        if (rc == 0) {
            rc = fz_check(&guard, table, pins, held);
        }
    }
    for (k = 0U; (k < (t_u32)FZ_PAGES) && (rc == 0); ++k) {
        t_u32 n;

        for (n = 0U; (n < 256U) && (pins[k] != 0U) && (rc == 0); ++n) {
            if (t_page_unpin(&space, k) != T_PAGE_OK) {
                rc = 9;
            }
            --pins[k];
        }
    }
    if ((rc == 0) && (held == T_TRUE)) {
        if (t_page_shared_leave(&guard) != T_PAGE_SHARED_OK) {
            rc = 12;
        }
    }
    return rc;
}

t_i32 LLVMFuzzerTestOneInput(const t_u8 *data, size_t size)
{
    t_assert((run_trial(data, size) == 0) ? T_TRUE : T_FALSE);
    return 0;
}

t_u32 t_page_shared_fuzz_model(t_u32 seed, t_u32 steps)
{
    t_u32 state = seed;
    t_u32 i;
    t_u8 buf[130];

    for (i = 0U; i < steps; ++i) {
        t_u32 nb;
        t_u32 j;
        state = t_wrap_add_u32(t_wrap_mul_u32(state, (t_u32)1664525UL),
                               (t_u32)1013904223UL);
        nb = ((state >> 24U) & 0x7FU) + 2U;
        for (j = 0U; j < nb; ++j) {
            state = t_wrap_add_u32(t_wrap_mul_u32(state, (t_u32)1664525UL),
                                   (t_u32)1013904223UL);
            buf[j] = (t_u8)((state >> 16U) & 0xFFU);
        }
        if (run_trial(buf, (size_t)nb) != 0) {
            return i + 1U;
        }
    }
    return 0U;
}
