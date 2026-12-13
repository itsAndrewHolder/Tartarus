/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#ifndef T_PAGE_POLICY_H
#define T_PAGE_POLICY_H

#include "t_page.h"

/* Initialize once at startup, before sharing the policy with workers. */
t_page_status_t t_page_policy_init(void);

/* Release the policy lock after all workers have stopped. */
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

/* Last nonsecret probe result. Initially resident only. */
t_paging_state_t t_page_policy_state(void);
/* A store open after a successful probe can still fail. */
void t_page_policy_degrade(void);


#endif
