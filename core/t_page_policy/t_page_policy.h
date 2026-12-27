/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#ifndef T_PAGE_POLICY_H
#define T_PAGE_POLICY_H

#include "t_page.h"

/*
 * The policy is one atomic word that starts as resident only, so every
 * function works before init and after destroy, and state and degrade may be
 * called from any thread.
 */

/* @tartarus-resource acquire=t_page_policy_init release=t_page_policy_destroy ok=T_PAGE_OK */

/* Set the policy back to resident only. Always T_PAGE_OK. */
t_page_status_t t_page_policy_init(void);

/* Set the policy back to resident only. Nothing is held, so nothing is freed. */
void t_page_policy_destroy(void);

/* The three observed lane paging states. */
typedef enum t_paging_state_e {
    T_PAGE_POLICY_RESIDENT_ONLY = 0,
    T_PAGE_POLICY_SPILL_ALLOWED = 1,
    T_PAGE_POLICY_DEGRADED_RESIDENT_ONLY = 2
} t_paging_state_t;

/* Single-owner startup probe. Pass T_PAGE_SECRET to the
 * flags variant to suppress all I/O, including the trace. */
t_page_status_t t_page_policy_probe(t_paging_state_t *out);

/* Resolve a space policy. A secret space performs no I/O. */
t_page_status_t t_page_policy_flags(t_paging_state_t *out, t_u32 flags);

/* The last nonsecret probe result, or degraded after t_page_policy_degrade.
 * Resident only before the first of these, and again after init and destroy. */
t_paging_state_t t_page_policy_state(void);
/* A store open after a successful probe can still fail. */
void t_page_policy_degrade(void);


#endif
