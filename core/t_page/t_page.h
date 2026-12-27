/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#ifndef T_PAGE_H
#define T_PAGE_H

#include "tartarus.h"

/*
 * Deterministic paged-storage core (CP 7.4; Q39b, Q19). A page space maps N
 * virtual pages onto R resident frames with a caller-owned page table. It
 * is the type-agnostic policy engine behind every paged container: it
 * handles page and frame indices and their metadata only and never touches
 * element memory. The container owns the typed frame array
 * (elem_type frames[R][per_page]) and turns the frame index a pin returns
 * into &frames[frame][slot].
 *
 * T_PAGE_OPS_NONE limits capacity to resident frames. A codec backend
 * can map more pages than frames. On a miss it must load even a fresh
 * page (zero contents). A failed load must leave its destination intact.
 * Stores never modify frames. A completed store followed by a load fault
 * can safely be repeated because the victim remains resident and dirty.
 *
 * A page starts ABSENT. Its first pin is a miss: it takes the lowest frame
 * no page holds yet (frames are handed out in order 0, 1, 2, ...) and
 * becomes RESIDENT, or DIRTY when pinned for writing. Later pins are hits.
 * Every pin sets the page's reference bit and stamps it with the space's
 * logical access counter, which counts pins (no clock is ever read). A
 * frame index from t_page_pin is valid until the matching t_page_unpin: do
 * not keep &frames[frame][slot] past it, because a spill backend may give
 * the frame to another page once its pin count is 0.
 *
 * Eviction order (t_page_pick_victim), CLOCK/second chance on the logical
 * counter: among RESIDENT or DIRTY pages with pin count 0, pages whose
 * reference bit is clear go first (a referenced page gets a second chance),
 * then the oldest access stamp, then the lowest page index. The result is a
 * function of the table alone: the same table always gives the same victim.
 *
 * Every function that can fail returns t_page_status_t. A failed call
 * changes nothing and writes no output. Counters never wrap. The access
 * counter and the epoch have 64 bits (t_page_count_t), so a space that takes
 * a million pins and changes a second runs for more than 500,000 years; at
 * the last value the access counter stops and the epoch refuses to advance
 * (T_PAGE_EPOCH_LIMIT). The statistics have 32 bits and stop at 0xFFFFFFFF.
 */

/* Status codes. */
typedef enum t_page_status_e {
    T_PAGE_OK = 0,
    T_PAGE_BAD_PAGE = 1,
    T_PAGE_PIN_LIMIT = 2,
    T_PAGE_NOT_PINNED = 3,
    T_PAGE_ITER_INVALIDATED = 4,
    T_PAGE_BACKEND_FAULT = 5,
    T_PAGE_NEEDS_BACKEND = 6,
    T_PAGE_ERR_ARG = 7,
    T_PAGE_EPOCH_LIMIT = 8,
    T_PAGE_NO_CODEC = 9,
    T_PAGE_SECRET_NO_SPILL = 10,
    T_PAGE_NO_VICTIM = 11
} t_page_status_t;

/* Page states, kept in bits 0..1 of t_page_entry_t.flags (3 is never written). */
enum {
    T_PAGE_ABSENT = 0,
    T_PAGE_RESIDENT = 1,
    T_PAGE_DIRTY = 2
};

/*
 * Layout of t_page_entry_t.flags: the state in bits T_PAGE_STATE_LSB ..
 * T_PAGE_STATE_LSB + T_PAGE_STATE_WIDTH - 1 and the reference bit at
 * T_PAGE_REF_BIT. Read them with t_bits_get_u32. The other bits are 0.
 */
enum {
    T_PAGE_STATE_LSB = 0,
    T_PAGE_STATE_WIDTH = 2,
    T_PAGE_REF_BIT = 2
};

/* Most pins one page may hold at once; one more is T_PAGE_PIN_LIMIT. */
enum {
    T_PAGE_PIN_MAX = 0x7FFF
};

/*
 * A 64-bit count in two words: the value is hi * 2^32 + lo. Tier 0 has no
 * 64-bit integer on every lane. Two counts are equal when both words are.
 */
typedef struct t_page_count_s {
    t_u32 hi;
    t_u32 lo;
} t_page_count_t;

/*
 * One page table entry. The caller allocates the table (usually a static
 * array) and the space writes it; t_page_space_init clears every entry.
 * flags holds the state and the reference bit, frame the frame index
 * (meaningful only when the page is not ABSENT), pins the pin count and
 * access the logical counter value of the page's last pin.
 */
typedef struct t_page_entry_s {
    t_u32 flags;
    t_u32 frame;
    t_u32 pins;
    t_page_count_t access;
} t_page_entry_t;

/*
 * Backend operations: load copies page into frame, store writes frame back
 * as page. A backend is a const table; T_PAGE_OPS_NONE (no backing store,
 * both operations absent) needs no codec.
 */
typedef struct t_page_ops_s {
    t_page_status_t (*const load)(t_u32 page, t_u32 frame);
    t_page_status_t (*const store)(t_u32 page, t_u32 frame);
} t_page_ops_t;

/* The resident-only backend: no backing store, capacity = resident frames. */
extern const t_page_ops_t T_PAGE_OPS_NONE;

/* Counters only, never timings. evictions stays 0 with T_PAGE_OPS_NONE. */
typedef struct t_page_stats_s {
    t_u32 hits;
    t_u32 misses;
    t_u32 evictions;
} t_page_stats_t;

/*
 * The page space. Treat the fields as private. table has n_pages entries,
 * n_frames frames exist, the first n_used of them belong to pages, tick is
 * the next access stamp and epoch the structural version containers store
 * in their iterators.
 */
typedef struct t_page_space_s {
    t_page_entry_t *table;
    const t_page_ops_t *ops;
    t_u32 n_pages;
    t_u32 n_frames;
    t_u32 n_used;
    t_page_count_t tick;
    t_page_count_t epoch;
    t_page_stats_t stats;
    t_u32 flags;
    t_u32 *secret;
    t_u32 words;
} t_page_space_t;

/*
 * Start a space over table[0 .. n_pages-1] with n_frames resident frames
 * and backend ops. Every entry becomes ABSENT with no pins; the epoch, the
 * access counter and the statistics start at 0, so an epoch taken before can
 * look current again: drop it first. ERR_ARG when sp, table or ops is NULL,
 * n_pages or n_frames is 0, or ops lacks one operation; NO_CODEC when ops is
 * not T_PAGE_OPS_NONE and lacks both; NEEDS_BACKEND for NONE when
 * n_pages > n_frames (the pages do not all fit and there is nowhere to
 * spill). Nothing changes unless the result is OK.
 */
t_page_status_t t_page_space_init(t_page_space_t *sp, t_u32 n_frames, t_page_entry_t *table,
                                  t_u32 n_pages, const t_page_ops_t *ops);

enum { T_PAGE_SECRET = 1 };

/* @tartarus-resource acquire=t_page_secret_init release=t_page_release object=sp ok=T_PAGE_OK */

/* Bind the complete contiguous frame storage of a secret space: data holds
 * words t_u32 words for all frames together (at least one per frame). Release
 * wipes every word and invalidates the space once no frame is pinned.
 * Always release a secret space before reuse. Initializers accept uninitialized
 * storage and cannot inspect or release an earlier binding.
 * SECRET_NO_SPILL when ops is neither NULL nor T_PAGE_OPS_NONE; ERR_ARG when data
 * is NULL, when words < frames, and where t_page_space_init refuses. */
t_page_status_t t_page_secret_init(t_page_space_t *sp, t_u32 frames, t_page_entry_t *table,
                                   const t_page_ops_t *ops, t_u32 *data,
                                   t_u32 words);

/* NO_VICTIM while any page is pinned (nothing changes). Otherwise wipe
 * secrets and invalidate the space. ERR_ARG for an invalid space. */
t_page_status_t t_page_release(t_page_space_t *sp);

/* Logical page count, or zero for an invalid space. */
t_u32 t_page_pages(const t_page_space_t *sp);

/* @tartarus-resource acquire=t_page_pin release=t_page_unpin key=page ok=T_PAGE_OK */

/*
 * Pin page and write its frame index to *frame. for_write T_TRUE marks the
 * page DIRTY. A pin of an ABSENT page is a miss and gives it the next free
 * frame or replaces an unpinned victim (NO_VICTIM if none); any other pin is a hit. The pin sets
 * the reference bit and access stamp. ERR_ARG when sp is not an initialised space or frame is
 * NULL, or when a miss finds every page already holding a frame (only
 * possible after the table was written behind the space's back); BAD_PAGE
 * when page >= the page count; PIN_LIMIT when the page already holds
 * T_PAGE_PIN_MAX pins; BACKEND_FAULT when the victim's store or the page's
 * load fails (a dirty victim stays resident and dirty, the page stays absent).
 */
t_page_status_t t_page_pin(t_page_space_t *sp, t_u32 page, t_bool for_write, t_u32 *frame);

/*
 * Release one pin of page. ERR_ARG when sp is not an initialised space;
 * BAD_PAGE when page >= the page count; NOT_PINNED when its pin count is 0.
 */
t_page_status_t t_page_unpin(t_page_space_t *sp, t_u32 page);

/* The current epoch of sp; both words 0 when sp is not an initialised space. */
t_page_count_t t_page_epoch(const t_page_space_t *sp);

/*
 * Advance the epoch by one (a container does this on every structural
 * change, so iterators taken before it see ITER_INVALIDATED). ERR_ARG when
 * sp is not an initialised space; EPOCH_LIMIT when both words are already
 * 0xFFFFFFFF (it never wraps back to a value an old iterator holds).
 */
t_page_status_t t_page_epoch_bump(t_page_space_t *sp);

/*
 * OK when epoch equals the current epoch of sp, ITER_INVALIDATED when it
 * does not (an iterator taken before the last bump); ERR_ARG when sp is not
 * an initialised space.
 */
t_page_status_t t_page_check_epoch(const t_page_space_t *sp, t_page_count_t epoch);

/*
 * Copy the hit, miss and eviction counters to *st. ERR_ARG when sp is not
 * an initialised space or st is NULL.
 */
t_page_status_t t_page_stats(const t_page_space_t *sp, t_page_stats_t *st);

/*
 * Pure eviction rule: write to *victim the page to evict from
 * table[0 .. n_pages-1] (see the order above). It reads only the table and
 * writes only *victim; pinned and ABSENT pages are never chosen. PIN_LIMIT
 * when no page is RESIDENT or DIRTY with pin count 0; ERR_ARG when table or
 * victim is NULL or n_pages is 0. Runs one pass over the table.
 */
t_page_status_t t_page_pick_victim(const t_page_entry_t *table, t_u32 n_pages, t_u32 *victim);

/* Static frame and staging limits plus file capability for one lane. */
typedef struct t_page_lane_s {
    t_u32 frames;
    t_u32 page_bytes;
    t_bool hosted;
} t_page_lane_t;

/* The immutable registry row selected by this build. */
const t_page_lane_t *t_page_lane(void);

#endif /* T_PAGE_H */
