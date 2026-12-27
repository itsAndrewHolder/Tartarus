/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#ifndef T_RING_H
#define T_RING_H

#include "tartarus.h"
#include "t_atomic.h"

/*
 * Bounded fixed-capacity ring buffer over caller-supplied storage (CP 7.23,
 * CP 9.5; Q39: static storage, zero allocation). Stores fixed-size elements of
 * elem_size bytes in FIFO order. Occupancy is derived from write_idx and
 * read_idx rather than stored in a shared counter.
 *
 * Single-producer, single-consumer (SPSC) ownership contract:
 *   - Producer mutates write_idx (solely in t_ring_commit via store_release)
 *     and producer-private write_reserved; producer writes only into the slot
 *     returned by t_ring_reserve.
 *   - Consumer mutates read_idx (solely in t_ring_release via store_release);
 *     consumer reads only from the oldest committed slot returned by
 *     t_ring_peek.
 *   - Both sides read indices with load_acquire via ring_snapshot; storage,
 *     capacity and elem_size are immutable after t_ring_init.
 *
 * Thread safety (CP 9.5):
 *   - Safe for one concurrent producer thread and one concurrent consumer
 *     thread once t_ring_init happens-before sharing begins.
 *   - Lock-free on x86_64/i386/sparc64; SMP-safe (ldstub-serialized) on SPARC
 *     V8; single-core interrupt-masked on DOS16/DOS32 (per core/t_atomic).
 *   - Not MPSC/MPMC; multiple producers or multiple consumers require external
 *     synchronization.
 *
 * Caller preconditions:
 *   - backing holds at least capacity * elem_size bytes (within the target's
 *     single-object size limit) and outlives *r.
 *   - elem (t_ring_push) and out_elem (t_ring_pop) hold at least elem_size
 *     bytes and do not overlap backing.
 */

/* Status codes returned by fallible t_ring operations (Q29). */
typedef enum t_ring_status_e {
    T_RING_OK = 0,
    T_RING_FULL = 1,
    T_RING_EMPTY = 2,
    T_RING_BAD_ARG = 3
} t_ring_status_t;

/* Capacity and element-size ceilings (16-bit signed-int safe for C89 enums). */
enum {
    T_RING_MAX_CAPACITY = 16384,
    T_RING_MAX_ELEM_SIZE = 4096
};

/*
 * Caller-owned ring state. Treat all fields as private.
 * write_idx and read_idx use 2-cycle coordinates in [0, 2 * capacity) so
 * empty (write_idx == read_idx) and full (distance == capacity) are distinct
 * for every capacity in 1..T_RING_MAX_CAPACITY without a shared counter.
 */
typedef struct t_ring_s {
    t_u8 *storage;
    t_u32 capacity;
    t_u32 elem_size;
    t_atomic_u32 write_idx;
    t_atomic_u32 read_idx;
    t_bool write_reserved;
} t_ring_t;

/*
 * Initialize *r over backing[0 .. capacity * elem_size - 1]. Does not zero
 * backing. Returns T_RING_BAD_ARG (leaving *r unchanged) when r or backing is
 * NULL, capacity is outside 1..T_RING_MAX_CAPACITY, or elem_size is outside
 * 1..T_RING_MAX_ELEM_SIZE.
 */
t_ring_status_t t_ring_init(t_ring_t *r, t_u8 *backing, t_u32 capacity,
                            t_u32 elem_size);

/* @tartarus-resource acquire=t_ring_reserve release=t_ring_commit lock=r ok=T_RING_OK */

/*
 * Producer: reserve the next write slot without publishing it. Sets *out_slot
 * to the elem_size-byte slot and marks write_reserved = T_TRUE. *out_slot
 * remains valid for producer writes only until t_ring_commit publishes it.
 * Idempotent if called again before t_ring_commit. On error sets *out_slot =
 * NULL (when out_slot != NULL) and returns T_RING_BAD_ARG or T_RING_FULL.
 */
t_ring_status_t t_ring_reserve(t_ring_t *r, t_u8 **out_slot);

/*
 * Producer: publish the slot previously obtained from t_ring_reserve by
 * clearing write_reserved and advancing write_idx. Returns T_RING_BAD_ARG if
 * r is invalid or no slot is reserved, or T_RING_FULL (clearing
 * write_reserved so the ring cannot wedge) defensively if full.
 */
t_ring_status_t t_ring_commit(t_ring_t *r);

/* A peek alone takes nothing, but the slot is no longer yours after the release:
 * @tartarus-resource acquire=t_ring_peek release=t_ring_release lock=r
 *     optional=t_ring_peek ok=T_RING_OK */

/*
 * Consumer: inspect the oldest committed slot without removing it. Sets
 * *out_slot to the elem_size-byte slot; *out_slot remains valid for consumer
 * reads only until t_ring_release frees the slot. On error sets *out_slot =
 * NULL (when out_slot != NULL) and returns T_RING_BAD_ARG or T_RING_EMPTY.
 */
t_ring_status_t t_ring_peek(const t_ring_t *r, const t_u8 **out_slot);

/*
 * Consumer: release the oldest committed slot by advancing read_idx. Returns
 * T_RING_BAD_ARG if r is invalid or T_RING_EMPTY if no element is available.
 */
t_ring_status_t t_ring_release(t_ring_t *r);

/*
 * Producer convenience: reserve, copy elem_size bytes from elem, and commit.
 * Returns T_RING_BAD_ARG if r is invalid, elem is NULL, or a write slot is
 * already reserved; T_RING_FULL if full; T_RING_OK on success.
 * @tartarus-resource keeps=t_ring_push:elem
 */
t_ring_status_t t_ring_push(t_ring_t *r, const t_u8 *elem);

/*
 * Consumer convenience: peek, copy elem_size bytes into out_elem, and release.
 * Returns T_RING_BAD_ARG if r is invalid or out_elem is NULL; T_RING_EMPTY if
 * empty; T_RING_OK on success.
 */
t_ring_status_t t_ring_pop(t_ring_t *r, t_u8 *out_elem);

/* Return number of committed elements in *r, or 0 if r is invalid. */
t_u32 t_ring_count(const t_ring_t *r);

/* Return configured element capacity of *r, or 0 if r is invalid. */
t_u32 t_ring_capacity(const t_ring_t *r);

/* Return configured element size in bytes of *r, or 0 if r is invalid. */
t_u32 t_ring_elem_size(const t_ring_t *r);

/* Return T_TRUE if r is invalid or holds 0 elements, T_FALSE otherwise. */
t_bool t_ring_is_empty(const t_ring_t *r);

/* Return T_TRUE if r is valid and holds capacity elements, T_FALSE otherwise. */
t_bool t_ring_is_full(const t_ring_t *r);

#endif /* T_RING_H */
