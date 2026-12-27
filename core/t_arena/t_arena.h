/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#ifndef T_ARENA_H
#define T_ARENA_H

#include "tartarus.h"

/*
 * Bump allocator over caller-supplied storage (CP 7.2, 7.3; Q20, Q39). The
 * arena never calls the system: the caller passes every buffer, usually a
 * static array, and every block is a sub-range of one of them. Blocks are
 * handed out in increasing (chunk, offset) order and are never freed one by
 * one; t_arena_rewind and t_arena_reset give back everything allocated
 * after a mark, or everything. A pointer from the arena is valid until a
 * rewind to a mark taken before it, or a reset: use it for scratch and
 * build-once data. Containers that must survive eviction use handles
 * (CP 7.4+), not arena pointers.
 *
 * Two shapes. t_arena_init gives a single-chunk arena over one buffer.
 * t_arena_init_chain gives an arena over a caller-owned table of chunk
 * descriptors (capacity max_chunks, fixed at init); t_arena_add_chunk
 * appends a caller-supplied buffer to it, so growth is always a visible
 * caller decision (Q20). An allocation tries the current chunk, then the
 * later chunks in order, and switches to the first one where it fits; the
 * tail it leaves behind is not revisited until a rewind or reset. A block
 * never spans two chunks: a request larger than every chunk is NOMEM.
 *
 * Alignment is relative to the start of the block's chunk: a block of
 * alignment A starts at an offset from its chunk's buffer that is a
 * multiple of A. The address is therefore A-aligned when the buffer itself
 * is (Tier 0 never converts a pointer to an integer, so the arena cannot
 * see the address). Supply buffers at least as aligned as the largest
 * alignment you request, for example static arrays inside a union with the
 * widest type you store.
 *
 * Every function that can fail returns t_arena_status_t (Q29). A failed call
 * changes nothing in the arena; a failed allocation also sets *out to NULL
 * when out is not NULL. No arithmetic can wrap: an allocation is checked
 * against the remaining space before any offset is added, and the sizes of
 * all chunks of one arena add up to at most 0xFFFFFFFF.
 */

/* Status codes. */
typedef enum t_arena_status_e {
    T_ARENA_OK = 0,
    T_ARENA_NOMEM = 1,
    T_ARENA_ERR_ARG = 2,
    T_ARENA_NOCHUNKS = 3
} t_arena_status_t;

/* Alignment of t_arena_alloc and t_arena_alloc_zero blocks (relative to the chunk). */
enum {
    T_ARENA_ALIGN_DEFAULT = 8
};

/* Largest alignment t_arena_alloc_aligned accepts. */
enum {
    T_ARENA_ALIGN_MAX = 4096
};

/* One chunk descriptor: a caller-supplied buffer of size bytes. */
typedef struct t_arena_chunk_s {
    t_u8 *buf;
    t_u32 size;
} t_arena_chunk_t;

/*
 * The arena. Treat the fields as private. buf, size and used describe the
 * current chunk (0 <= used <= size; buf NULL only in a chain that has no
 * chunk yet). chunks is the caller's descriptor table (NULL for a
 * single-chunk arena), n_chunks of its max_chunks entries are filled, cur
 * is the current chunk's index, base the sizes of the chunks before cur
 * added up and total the sizes of all n_chunks chunks added up.
 */
typedef struct t_arena_s {
    t_u8 *buf;
    t_u32 size;
    t_u32 used;
    t_arena_chunk_t *chunks;
    t_u32 max_chunks;
    t_u32 n_chunks;
    t_u32 cur;
    t_u32 base;
    t_u32 total;
} t_arena_t;

/*
 * A position to rewind to (taken by t_arena_mark): the chunk index and the
 * offset in that chunk. Treat it as opaque.
 */
typedef struct t_arena_mark_s {
    t_u32 chunk;
    t_u32 used;
} t_arena_mark_t;

/*
 * Start an empty arena over buf[0 .. size-1]. ERR_ARG when a or buf is NULL
 * (a is left unchanged). size 0 is allowed: every allocation then fails.
 */
t_arena_status_t t_arena_init(t_arena_t *a, t_u8 *buf, t_u32 size);

/*
 * Start an empty chain arena over the caller's descriptor table
 * chunks[0 .. max_chunks-1], which must outlive the arena and is written
 * only by the arena. The chain has no chunk yet: allocations fail with
 * NOMEM until t_arena_add_chunk supplies one. ERR_ARG when a or chunks is
 * NULL or max_chunks is 0 (a is left unchanged).
 */
t_arena_status_t t_arena_init_chain(t_arena_t *a, t_arena_chunk_t *chunks, t_u32 max_chunks);

/*
 * Append buf[0 .. size-1] as the last chunk of a chain arena. The first
 * chunk added to an empty chain becomes the current one. NOCHUNKS when the
 * descriptor table is full (always so for a single-chunk arena); ERR_ARG
 * when a or buf is NULL, a is not initialised, or the sizes of all chunks
 * would add up to more than 0xFFFFFFFF. size 0 is allowed (the chunk is
 * never used). Nothing changes unless the result is OK.
 */
t_arena_status_t t_arena_add_chunk(t_arena_t *a, t_u8 *buf, t_u32 size);

/*
 * Hand out n bytes aligned to T_ARENA_ALIGN_DEFAULT relative to the start
 * of its chunk. ERR_ARG when a or out is NULL, the arena is not initialised
 * (for example used > size, or buf NULL in a single-chunk arena) or n is 0;
 * NOMEM when the block (with its padding) fits neither in the current chunk
 * nor in any later one, and always in a chain that has no chunk yet. Every
 * result but OK sets *out to NULL. On success *out points to the block,
 * which lies inside one chunk; its bytes are not cleared.
 */
t_arena_status_t t_arena_alloc(t_arena_t *a, t_u32 n, t_u8 **out);

/*
 * As t_arena_alloc with alignment align, a power of two from 1 to
 * T_ARENA_ALIGN_MAX (anything else is ERR_ARG).
 */
t_arena_status_t t_arena_alloc_aligned(t_arena_t *a, t_u32 n, t_u32 align, t_u8 **out);

/* As t_arena_alloc, then every byte of the block is set to 0. */
t_arena_status_t t_arena_alloc_zero(t_arena_t *a, t_u32 n, t_u8 **out);

/* A mark can be gone back to more than once:
 * @tartarus-resource acquire=t_arena_mark release=t_arena_rewind
 *     release_all=t_arena_reset after=t_arena_rewind ok=T_ARENA_OK */

/* Record the current position in *m. ERR_ARG when a or m is NULL or a is not initialised. */
t_arena_status_t t_arena_mark(const t_arena_t *a, t_arena_mark_t *m);

/*
 * Give back every block allocated after mark m was taken: the current
 * chunk and its used count return to the marked ones. ERR_ARG when a is
 * NULL or not initialised, or when m is ahead of the current (chunk,
 * offset) position (a mark taken before an earlier rewind or reset that
 * already gave its blocks back), so a rewind can never revive space that
 * was handed out again. A mark carries no generation: one at or below the
 * current position is accepted even if it was taken before a reset, and
 * gives back everything above it.
 */
t_arena_status_t t_arena_rewind(t_arena_t *a, t_arena_mark_t m);

/*
 * Give back every block (back to the first chunk, used 0). ERR_ARG when a
 * is NULL or not initialised.
 */
t_arena_status_t t_arena_reset(t_arena_t *a);

/*
 * Bytes consumed so far: the sizes of the chunks before the current one
 * (their unused tails included) plus used in the current one, padding
 * included; 0 when a is NULL or not initialised.
 */
t_u32 t_arena_used(const t_arena_t *a);

/*
 * Bytes not yet consumed: what is left of the current chunk plus the sizes
 * of the later chunks (a block still cannot span two of them); 0 when a is
 * NULL or not initialised.
 */
t_u32 t_arena_remaining(const t_arena_t *a);

#endif /* T_ARENA_H */
