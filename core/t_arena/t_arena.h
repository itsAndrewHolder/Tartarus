/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#ifndef T_ARENA_H
#define T_ARENA_H

#include "tartarus.h"

/*
 * Bump allocator over one caller-supplied buffer (CP 7.2; Q20, Q39). The
 * arena never calls the system: the caller passes (buf, size), usually a
 * static array, and every block is a sub-range of it. Blocks are handed out
 * in increasing offset order and are never freed one by one; t_arena_rewind
 * and t_arena_reset give back everything allocated after a mark, or
 * everything. A pointer from the arena is valid until a rewind to a mark
 * taken before it, or a reset: use it for scratch and build-once data.
 * Containers that must survive eviction use handles (CP 7.4+), not arena
 * pointers.
 *
 * Alignment is relative to buf: a block of alignment A starts at an offset
 * from buf that is a multiple of A. The address is therefore A-aligned when
 * buf itself is (Tier 0 never converts a pointer to an integer, so the
 * arena cannot see the address). Supply a buffer at least as aligned as the
 * largest alignment you request, for example a static array inside a union
 * with the widest type you store.
 *
 * Every function that can fail returns t_arena_status_t (Q29). A failed call
 * changes nothing in the arena; a failed allocation also sets *out to NULL
 * when out is not NULL. No arithmetic can wrap: an allocation is checked
 * against the remaining space before any offset is added.
 */

/* Status codes. */
typedef enum t_arena_status_e {
    T_ARENA_OK = 0,
    T_ARENA_NOMEM = 1,
    T_ARENA_ERR_ARG = 2
} t_arena_status_t;

/* Alignment of t_arena_alloc and t_arena_alloc_zero blocks (relative to buf). */
enum {
    T_ARENA_ALIGN_DEFAULT = 8
};

/* Largest alignment t_arena_alloc_aligned accepts. */
enum {
    T_ARENA_ALIGN_MAX = 4096
};

/*
 * The arena: buf and size as given to t_arena_init, used = bytes handed out
 * so far, padding included (0 <= used <= size). Treat the fields as private.
 */
typedef struct t_arena_s {
    t_u8 *buf;
    t_u32 size;
    t_u32 used;
} t_arena_t;

/* A position to rewind to (taken by t_arena_mark). Treat it as opaque. */
typedef struct t_arena_mark_s {
    t_u32 used;
} t_arena_mark_t;

/*
 * Start an empty arena over buf[0 .. size-1]. ERR_ARG when a or buf is NULL
 * (a is left unchanged). size 0 is allowed: every allocation then fails.
 */
t_arena_status_t t_arena_init(t_arena_t *a, t_u8 *buf, t_u32 size);

/*
 * Hand out n bytes aligned to T_ARENA_ALIGN_DEFAULT relative to buf.
 * ERR_ARG when a or out is NULL, the arena is not initialised (used > size
 * or buf NULL) or n is 0; NOMEM when the block (with its padding) does not
 * fit. On success *out points to the block; its bytes are not cleared.
 */
t_arena_status_t t_arena_alloc(t_arena_t *a, t_u32 n, t_u8 **out);

/*
 * As t_arena_alloc with alignment align, a power of two from 1 to
 * T_ARENA_ALIGN_MAX (anything else is ERR_ARG).
 */
t_arena_status_t t_arena_alloc_aligned(t_arena_t *a, t_u32 n, t_u32 align, t_u8 **out);

/* As t_arena_alloc, then every byte of the block is set to 0. */
t_arena_status_t t_arena_alloc_zero(t_arena_t *a, t_u32 n, t_u8 **out);

/* Record the current position in *m. ERR_ARG when a or m is NULL or a is not initialised. */
t_arena_status_t t_arena_mark(const t_arena_t *a, t_arena_mark_t *m);

/*
 * Give back every block allocated after mark m was taken: used returns to
 * the marked value. ERR_ARG when a is NULL or not initialised, or when m is
 * ahead of the current position (a mark taken after an earlier rewind or
 * reset that already gave its blocks back), so a rewind can never revive
 * space that was handed out again. A mark carries no generation: one at or
 * below the current position is accepted even if it was taken before a
 * reset, and gives back everything above it.
 */
t_arena_status_t t_arena_rewind(t_arena_t *a, t_arena_mark_t m);

/* Give back every block (used becomes 0). ERR_ARG when a is NULL or not initialised. */
t_arena_status_t t_arena_reset(t_arena_t *a);

/* Bytes handed out so far, padding included; 0 when a is NULL or not initialised. */
t_u32 t_arena_used(const t_arena_t *a);

/* size - used; 0 when a is NULL or not initialised. */
t_u32 t_arena_remaining(const t_arena_t *a);

#endif /* T_ARENA_H */
