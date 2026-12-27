/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#ifndef T_PAGE_SHARED_H
#define T_PAGE_SHARED_H

#include "t_page.h"
#include "t_spinlock.h"

/*
 * Cross-thread guard for one t_page space (CP 9.9, Q39b). Containers stay
 * single-owner; a shared container holds one guard and runs every call
 * between t_page_shared_enter and t_page_shared_leave.
 *
 * Bind one guard to one live space before publication. Never copy either.
 * The owner holds the lock across every container call, including spill
 * I/O (up to the backend retry cap), so a slow device stalls all waiters.
 * No recursive entry, ISR access or callback re-entry. Only the thread that
 * entered may leave (t_spinlock has no owner identity). Stop only after
 * joining users. Secret spaces keep their resident-only policy.
 *
 * Handles are values: validate their generation under this same lock.
 * Keep iterators thread-local and check their epoch on each locked step.
 * A frame pointer may only be used between pin and unpin by the holder.
 */

/* Result status of the guard calls (T_PAGE_SHARED_ prefix per CP 7.11). */
typedef enum t_page_shared_status_e {
    T_PAGE_SHARED_OK = 0,
    T_PAGE_SHARED_ERR_ARG = 1,
    T_PAGE_SHARED_PIN_ACROSS_UNLOCK = 2,
    T_PAGE_SHARED_NOT_LOCKED = 3
} t_page_shared_status_t;

/* One guard: the space it protects, its lock and the pinned-page count
 * that the last leave found (0 after init). */
typedef struct t_page_shared_s {
    t_page_space_t *space;
    t_spinlock_t lock;
    t_u32 pinned_pages;
} t_page_shared_t;

/* Bind guard to a live space before sharing it; ERR_ARG on a null pointer. */
t_page_shared_status_t t_page_shared_init(t_page_shared_t *guard, t_page_space_t *space);

/* @tartarus-resource acquire=t_page_shared_enter release=t_page_shared_leave
 *     lock=guard ok=T_PAGE_SHARED_OK */

/* Acquire exclusive access to the guarded space. Entry is not recursive. */
void t_page_shared_enter(t_page_shared_t *guard);

/* Owner only. Count the pinned pages: with any page pinned, return
 * PIN_ACROSS_UNLOCK and keep the lock (release the pins and retry leave
 * without re-entering); with none, release the lock and return OK, or
 * NOT_LOCKED when the lock was not held. */
t_page_shared_status_t t_page_shared_leave(t_page_shared_t *guard);

#endif /* T_PAGE_SHARED_H */
