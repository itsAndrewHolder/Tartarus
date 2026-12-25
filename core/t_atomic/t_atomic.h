/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef T_ATOMIC_H
#define T_ATOMIC_H

#include "tartarus.h"

/*
 * Explicit-order 32-bit atomic word (CP 9.5, Q25, Q39, Assembly ruling A1).
 *
 * Every operation carries an explicit memory-order suffix so callers and the
 * CP 9.6 static ordering rules can classify each access unambiguously:
 *   - load_relaxed, load_acquire
 *   - store_relaxed, store_release
 *   - exchange_acqrel, cas_acqrel
 *   - fetch_add_acqrel, fetch_sub_acqrel, fetch_or_acqrel, fetch_and_acqrel
 *   - fence_seqcst
 *
 * Platform notes:
 *   - x86_64, i386, sparc64: lock-free generated assembly from arch/ops/atomics.json.
 *   - sparc (V8 / LEON3): global ldstub-guarded critical section (SMP-safe,
 *     not lock-free, not ISR-reentrant on single-core LEON3).
 *   - dos16 / dos32: single-core interrupt exclusion via Open Watcom _disable/_enable
 *     in arch/dos/t_dos_irq.c (not multiprocessor ordering; assumes interrupts enabled
 *     on entry because Watcom exposes no FLAGS-read intrinsic).
 *
 * No call takes NULL: a t_assert says so in t_atomic_u32_init on every lane and
 * in the stores where they are C. The assembly does not check it.
 */

/* 32-bit atomic word wrapped in a struct so callers access it only via this API. */
typedef struct t_atomic_u32_s {
    volatile t_u32 v;
} t_atomic_u32;

/* Initialize *a to val before concurrent sharing begins (non-atomic). */
void t_atomic_u32_init(t_atomic_u32 *a, t_u32 val);

/* Atomically load the current value of *a with relaxed ordering. */
t_u32 t_atomic_u32_load_relaxed(const t_atomic_u32 *a);

/* Atomically load the current value of *a with acquire ordering. */
t_u32 t_atomic_u32_load_acquire(const t_atomic_u32 *a);

/* Atomically store val into *a with relaxed ordering. */
void t_atomic_u32_store_relaxed(t_atomic_u32 *a, t_u32 val);

/* Atomically store val into *a with release ordering. */
void t_atomic_u32_store_release(t_atomic_u32 *a, t_u32 val);

/* Atomically replace *a with val (acquire-release) and return the previous value. */
t_u32 t_atomic_u32_exchange_acqrel(t_atomic_u32 *a, t_u32 val);

/*
 * Strong atomic compare-and-swap (acquire-release): if *a == *expected, store
 * desired into *a and return T_TRUE; otherwise store current *a into *expected
 * and return T_FALSE.
 */
t_bool t_atomic_u32_cas_acqrel(t_atomic_u32 *a, t_u32 *expected, t_u32 desired);

/* Atomically add delta modulo 2^32 (acquire-release) and return the old value. */
t_u32 t_atomic_u32_fetch_add_acqrel(t_atomic_u32 *a, t_u32 delta);

/* Atomically subtract delta modulo 2^32 (acquire-release) and return the old value. */
t_u32 t_atomic_u32_fetch_sub_acqrel(t_atomic_u32 *a, t_u32 delta);

/* Atomically bitwise-OR mask into *a (acquire-release) and return the old value. */
t_u32 t_atomic_u32_fetch_or_acqrel(t_atomic_u32 *a, t_u32 mask);

/* Atomically bitwise-AND mask into *a (acquire-release) and return the old value. */
t_u32 t_atomic_u32_fetch_and_acqrel(t_atomic_u32 *a, t_u32 mask);

/* Full sequentially consistent memory fence. */
void t_atomic_u32_fence_seqcst(void);

/*
 * Single-threaded C89 reference model (t_atomic_model.c), used as the CBMC
 * specification and the differential twin checked against every lane backend.
 */

/* Reference model: relaxed load. */
t_u32 t_atomic_model_load_relaxed(const t_atomic_u32 *a);

/* Reference model: acquire load. */
t_u32 t_atomic_model_load_acquire(const t_atomic_u32 *a);

/* Reference model: relaxed store. */
void t_atomic_model_store_relaxed(t_atomic_u32 *a, t_u32 val);

/* Reference model: release store. */
void t_atomic_model_store_release(t_atomic_u32 *a, t_u32 val);

/* Reference model: acquire-release exchange. */
t_u32 t_atomic_model_exchange_acqrel(t_atomic_u32 *a, t_u32 val);

/* Reference model: strong acquire-release compare-and-swap. */
t_bool t_atomic_model_cas_acqrel(t_atomic_u32 *a, t_u32 *expected, t_u32 desired);

/* Reference model: wrapping acquire-release fetch-add. */
t_u32 t_atomic_model_fetch_add_acqrel(t_atomic_u32 *a, t_u32 delta);

/* Reference model: wrapping acquire-release fetch-sub. */
t_u32 t_atomic_model_fetch_sub_acqrel(t_atomic_u32 *a, t_u32 delta);

/* Reference model: acquire-release fetch-or. */
t_u32 t_atomic_model_fetch_or_acqrel(t_atomic_u32 *a, t_u32 mask);

/* Reference model: acquire-release fetch-and. */
t_u32 t_atomic_model_fetch_and_acqrel(t_atomic_u32 *a, t_u32 mask);

/* Reference model: sequentially consistent fence (no-op sequentially). */
void t_atomic_model_fence_seqcst(void);

#endif /* T_ATOMIC_H */
