/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_page_shared.h"
#include "t_arch_mock.c"

/*
 * Unit tests for the cross-thread page guard (CP 9.9): argument checks, the
 * pin count that refuses an unlock and keeps the lock, nested and direct
 * pins, an unlock that was never locked, and a secret space that stays
 * resident-only behind the guard.
 */

static t_u32 spill_calls;

static t_page_status_t refuse_page(t_u32 page, t_u32 frame)
{
    t_assert(((page < 4U) && (frame < 4U)) ? T_TRUE : T_FALSE);
    ++spill_calls;
    return T_PAGE_BACKEND_FAULT;
}

static const t_page_ops_t spill_ops = { &refuse_page, &refuse_page };

static void expect(t_page_shared_status_t status, t_page_shared_status_t expected)
{
    t_assert((status == expected) ? T_TRUE : T_FALSE);
}

static void expect_page(t_page_status_t status, t_page_status_t expected)
{
    t_assert((status == expected) ? T_TRUE : T_FALSE);
}

static void test_args(void)
{
    t_page_shared_t guard;
    t_page_space_t space;
    t_page_entry_t table[2];

    expect_page(t_page_space_init(&space, 2U, table, 2U, &T_PAGE_OPS_NONE), T_PAGE_OK);
    expect(t_page_shared_init(NULL, &space), T_PAGE_SHARED_ERR_ARG);
    expect(t_page_shared_init(&guard, NULL), T_PAGE_SHARED_ERR_ARG);
    expect(t_page_shared_init(&guard, &space), T_PAGE_SHARED_OK);
    t_assert(((guard.space == &space) && (guard.pinned_pages == 0U)) ? T_TRUE : T_FALSE);
    /* A leave without an enter releases nothing. */
    expect(t_page_shared_leave(&guard), T_PAGE_SHARED_NOT_LOCKED);
    t_page_shared_enter(&guard);
    expect(t_page_shared_leave(&guard), T_PAGE_SHARED_OK);
    t_assert((t_spinlock_trylock(&guard.lock) == T_SPINLOCK_OK) ? T_TRUE : T_FALSE);
    t_assert((t_spinlock_unlock(&guard.lock) == T_SPINLOCK_OK) ? T_TRUE : T_FALSE);
}

static void test_pins(void)
{
    t_page_shared_t guard;
    t_page_space_t space;
    t_page_entry_t table[2];
    t_u32 first = 0U;
    t_u32 second = 0U;

    expect_page(t_page_space_init(&space, 2U, table, 2U, &T_PAGE_OPS_NONE), T_PAGE_OK);
    expect(t_page_shared_init(&guard, &space), T_PAGE_SHARED_OK);
    t_page_shared_enter(&guard);
    expect_page(t_page_pin(&space, 0U, T_FALSE, &first), T_PAGE_OK);
    expect_page(t_page_pin(&space, 0U, T_TRUE, &first), T_PAGE_OK);
    expect_page(t_page_pin(&space, 1U, T_TRUE, &second), T_PAGE_OK);
    expect(t_page_shared_leave(&guard), T_PAGE_SHARED_PIN_ACROSS_UNLOCK);
    /* The refusal keeps the lock: nobody else can enter. */
    t_assert((t_spinlock_trylock(&guard.lock) == T_SPINLOCK_BUSY) ? T_TRUE : T_FALSE);
    t_assert((guard.pinned_pages == 2U) ? T_TRUE : T_FALSE);
    t_assert(((first != second) && (first < 2U) && (second < 2U)) ? T_TRUE : T_FALSE);
    t_assert(((table[0].frame == first) && (table[1].frame == second)) ? T_TRUE : T_FALSE);
    expect_page(t_page_unpin(&space, 1U), T_PAGE_OK);
    expect_page(t_page_unpin(&space, 0U), T_PAGE_OK);
    /* Page 0 still holds a nested pin. */
    expect(t_page_shared_leave(&guard), T_PAGE_SHARED_PIN_ACROSS_UNLOCK);
    t_assert((guard.pinned_pages == 1U) ? T_TRUE : T_FALSE);
    t_assert((t_spinlock_trylock(&guard.lock) == T_SPINLOCK_BUSY) ? T_TRUE : T_FALSE);
    expect_page(t_page_unpin(&space, 0U), T_PAGE_OK);
    expect(t_page_shared_leave(&guard), T_PAGE_SHARED_OK);
    t_assert((guard.pinned_pages == 0U) ? T_TRUE : T_FALSE);
    /* A second leave finds the lock already free. */
    expect(t_page_shared_leave(&guard), T_PAGE_SHARED_NOT_LOCKED);
    t_page_shared_enter(&guard);
    t_assert(((table[0].pins == 0U) && (table[1].pins == 0U)) ? T_TRUE : T_FALSE);
    expect(t_page_shared_leave(&guard), T_PAGE_SHARED_OK);
}

static void test_secret(void)
{
    static t_u32 words[2];
    t_page_shared_t guard;
    t_page_space_t secret;
    t_page_entry_t table[2];
    t_u32 frame = 0U;
    t_u32 page;

    /* Sharing never opens a spill path: a secret space refuses a backend. */
    expect_page(t_page_secret_init(&secret, 2U, table, &spill_ops, words, 2U),
                T_PAGE_SECRET_NO_SPILL);
    expect_page(t_page_secret_init(&secret, 2U, table, &T_PAGE_OPS_NONE, words, 2U), T_PAGE_OK);
    expect(t_page_shared_init(&guard, &secret), T_PAGE_SHARED_OK);
    t_assert((t_page_pages(&secret) == 2U) ? T_TRUE : T_FALSE);
    t_page_shared_enter(&guard);
    for (page = 0U; page < 2U; ++page) {
        expect_page(t_page_pin(&secret, page, T_TRUE, &frame), T_PAGE_OK);
        words[frame] = page + 7U;
    }
    expect_page(t_page_pin(&secret, 2U, T_TRUE, &frame), T_PAGE_BAD_PAGE);
    expect(t_page_shared_leave(&guard), T_PAGE_SHARED_PIN_ACROSS_UNLOCK);
    for (page = 0U; page < 2U; ++page) {
        expect_page(t_page_unpin(&secret, page), T_PAGE_OK);
    }
    t_assert((secret.flags == (t_u32)T_PAGE_SECRET) ? T_TRUE : T_FALSE);
    expect(t_page_shared_leave(&guard), T_PAGE_SHARED_OK);
    t_page_shared_enter(&guard);
    expect_page(t_page_release(&secret), T_PAGE_OK);
    t_assert(((words[0] == 0U) && (words[1] == 0U)) ? T_TRUE : T_FALSE);
    expect(t_page_shared_leave(&guard), T_PAGE_SHARED_OK);
    t_assert((spill_calls == 0U) ? T_TRUE : T_FALSE);
}

int main(void)
{
    test_args();
    test_pins();
    test_secret();
    return 0;
}
