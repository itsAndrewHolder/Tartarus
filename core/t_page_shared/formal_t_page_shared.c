/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_page_shared.h"
#include "t_arch_mock.c"

/*
 * CBMC interleaving model for the page guard (CP 9.9): two logical workers
 * share 2 frames over 3 pages; a nondeterministic scheduler picks the worker
 * of each step and the backend can fail any transfer. The lock is the real
 * t_spinlock over the t_atomic model, and the harness tracks it as a
 * boolean (held, owner). Checked at every step: no frame is shared by two
 * resident pages (state bits), a failed pin leaks no pin, a successful pin
 * holds exactly one pin, leave refuses and keeps the lock while a page is
 * pinned, pins are balanced at every successful leave, the other worker
 * never acquires the held lock, and the epoch is monotonic.
 */

enum { MODEL_FRAMES = 2, MODEL_PAGES = 3, MODEL_STEPS = 6 };

static t_page_status_t transfer(t_u32 page, t_u32 frame)
{
    t_assert(((page < (t_u32)MODEL_PAGES) && (frame < (t_u32)MODEL_FRAMES)) ? T_TRUE : T_FALSE);
    return (t_nondet_u8() == 0U) ? T_PAGE_BACKEND_FAULT : T_PAGE_OK;
}

static t_bool resident(const t_page_entry_t *e)
{
    return (t_bits_get_u32(e->flags, (t_u32)T_PAGE_STATE_LSB, (t_u32)T_PAGE_STATE_WIDTH)
            != (t_u32)T_PAGE_ABSENT) ? T_TRUE : T_FALSE;
}

static void check_frames(const t_page_entry_t *table)
{
    t_u32 i;
    t_u32 j;

    for (i = 0U; i < (t_u32)MODEL_PAGES; ++i) {
        if (resident(&table[i]) == T_TRUE) {
            t_assert((table[i].frame < (t_u32)MODEL_FRAMES) ? T_TRUE : T_FALSE);
            for (j = i + 1U; j < (t_u32)MODEL_PAGES; ++j) {
                if (resident(&table[j]) == T_TRUE) {
                    t_assert((table[i].frame != table[j].frame) ? T_TRUE : T_FALSE);
                }
            }
        }
    }
}

static t_bool no_pins(const t_page_entry_t *table)
{
    return ((table[0].pins == 0U) && (table[1].pins == 0U) && (table[2].pins == 0U))
           ? T_TRUE : T_FALSE;
}

int main(void)
{
    static const t_page_ops_t ops = { &transfer, &transfer };
    t_page_shared_t guard;
    t_page_space_t space;
    t_page_entry_t table[MODEL_PAGES];
    t_bool held = T_FALSE;
    t_bool pinned = T_FALSE;
    t_u32 owner = 0U;
    t_u32 page = 0U;
    t_u32 step;

    t_assert((t_page_space_init(&space, (t_u32)MODEL_FRAMES, table, (t_u32)MODEL_PAGES, &ops)
              == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_page_shared_init(&guard, &space) == T_PAGE_SHARED_OK) ? T_TRUE : T_FALSE);
    for (step = 0U; step < (t_u32)MODEL_STEPS; ++step) {
        t_u32 worker = t_nondet_u32() & 1U;
        t_page_count_t before = t_page_epoch(&space);
        t_page_count_t now;

        if (held == T_FALSE) {
            t_u32 frame = 0U;
            t_page_status_t st;

            t_page_shared_enter(&guard);
            held = T_TRUE;
            owner = worker;
            page = t_nondet_u32() % (t_u32)MODEL_PAGES;
            st = t_page_pin(&space, page, T_TRUE, &frame);
            if (st == T_PAGE_OK) {
                pinned = T_TRUE;
                t_assert((table[page].pins == 1U) ? T_TRUE : T_FALSE);
                t_assert((frame == table[page].frame) ? T_TRUE : T_FALSE);
                t_assert((t_page_shared_leave(&guard) == T_PAGE_SHARED_PIN_ACROSS_UNLOCK)
                         ? T_TRUE : T_FALSE);
                t_assert((guard.pinned_pages == 1U) ? T_TRUE : T_FALSE);
            } else {
                /* A failed transfer leaves no pin behind, so leave succeeds. */
                t_assert((st == T_PAGE_BACKEND_FAULT) ? T_TRUE : T_FALSE);
                t_assert(no_pins(table));
                t_assert((t_page_shared_leave(&guard) == T_PAGE_SHARED_OK) ? T_TRUE : T_FALSE);
                held = T_FALSE;
            }
        } else if (worker != owner) {
            t_assert((t_spinlock_trylock(&guard.lock) == T_SPINLOCK_BUSY) ? T_TRUE : T_FALSE);
        } else {
            t_assert((pinned == T_TRUE) ? T_TRUE : T_FALSE);
            t_assert((t_page_epoch_bump(&space) == T_PAGE_OK) ? T_TRUE : T_FALSE);
            t_assert((t_page_unpin(&space, page) == T_PAGE_OK) ? T_TRUE : T_FALSE);
            pinned = T_FALSE;
            t_assert((t_page_shared_leave(&guard) == T_PAGE_SHARED_OK) ? T_TRUE : T_FALSE);
            held = T_FALSE;
        }
        check_frames(table);
        now = t_page_epoch(&space);
        t_assert(((now.hi > before.hi) || ((now.hi == before.hi) && (now.lo >= before.lo)))
                 ? T_TRUE : T_FALSE);
        t_assert((t_atomic_u32_load_relaxed(&guard.lock.word) == ((held == T_TRUE) ? 1U : 0U))
                 ? T_TRUE : T_FALSE);
        if (held == T_FALSE) {
            t_assert(no_pins(table));
        }
    }
    return 0;
}
