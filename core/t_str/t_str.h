/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#ifndef T_STR_H
#define T_STR_H

#include "tartarus.h"

/*
 * Bounded byte-string views and a cursor reader (CP 7.9; Q30). Replaces the
 * banned <string.h> scans and fmemopen-style reading of a buffer.
 *
 * A view is t_bytes_t { ptr, len } (include/tartarus_types.h): len bytes
 * starting at ptr, never NUL-terminated and never owned. A view is valid
 * when ptr is not NULL, or when len is 0 (an empty view may have a NULL
 * ptr). Every function here refuses an invalid view with T_STR_ERR_ARG and
 * reads only ptr[0 .. len-1]; no function scans for a NUL except
 * t_str_from_cstr, and that one stops at a caller-given maximum.
 *
 * Every function returns t_str_status_t and writes its result through an
 * out pointer (Q29). A failed call writes nothing through its out pointers
 * and changes no cursor or splitter. Views returned through an out pointer
 * are sub-ranges of the input view, never new storage: a result of start s
 * points at ptr[s], except an empty result at the very end of the input,
 * which points at the input's ptr (no pointer past a view is formed).
 * Bytes are compared as unsigned values 0..255 (t_u8); there is no locale
 * and no case folding. A splitter or cursor whose init failed was not
 * written: it is unusable and must not be passed to any other function.
 */

/* Status codes. */
typedef enum t_str_status_e {
    T_STR_OK = 0,
    T_STR_NOT_FOUND = 1,
    T_STR_END = 2,
    T_STR_RANGE = 3,
    T_STR_ERR_ARG = 4
} t_str_status_t;

/*
 * A splitter over one view (t_str_split_init, t_str_split_next). Treat the
 * fields as private: src is the input, pos the start of the next piece,
 * delim the delimiter byte, done is T_TRUE after the last piece.
 */
typedef struct t_str_split_s {
    t_bytes_t src;
    t_u32 pos;
    t_u8 delim;
    t_bool done;
} t_str_split_t;

/*
 * A cursor reader over one view (t_str_cur_*). Treat the fields as private:
 * src is the buffer, pos the offset of the next unread byte, with
 * pos <= src.len at all times. Multi-byte reads use the endian-exact wire
 * primitives (CP 6.2), so the result never depends on the host's byte order
 * or alignment.
 */
typedef struct t_str_cursor_s {
    t_bytes_t src;
    t_u32 pos;
} t_str_cursor_t;

/* Make the view {ptr, len} in *out. ERR_ARG when ptr is NULL and len > 0. */
t_str_status_t t_str_view(const t_u8 *ptr, t_u32 len, t_bytes_t *out);

/*
 * View the NUL-terminated string s without its NUL, reading at most max
 * bytes of s. RANGE when none of s[0 .. max-1] is a NUL (the string is
 * longer than max, or not terminated within it): nothing past s[max-1] is
 * read. ERR_ARG when s is NULL.
 */
t_str_status_t t_str_from_cstr(const char *s, t_u32 max, t_bytes_t *out);

/*
 * The sub-view of len bytes of v starting at start. RANGE when start + len
 * is past v.len (checked without wrapping). An empty sub-view at
 * start == v.len points at v.ptr (see above): recover an offset from start,
 * never from the pointer.
 */
t_str_status_t t_str_slice(t_bytes_t v, t_u32 start, t_u32 len, t_bytes_t *out);

/* *out = T_TRUE when a and b have the same length and the same bytes. */
t_str_status_t t_str_eq(t_bytes_t a, t_bytes_t b, t_bool *out);

/*
 * Compare a and b byte by byte as unsigned values: *out is -1, 0 or 1 as a
 * sorts before, equal to or after b. A proper prefix sorts before.
 */
t_str_status_t t_str_cmp(t_bytes_t a, t_bytes_t b, t_i32 *out);

/* *out = offset of the first byte of v equal to c; NOT_FOUND when none. */
t_str_status_t t_str_find_byte(t_bytes_t v, t_u8 c, t_u32 *out);

/*
 * *out = offset of the first occurrence of needle in hay; an empty needle
 * is found at 0. NOT_FOUND when needle does not occur (or is longer than
 * hay). The found range out .. out + needle.len - 1 is inside hay.
 */
t_str_status_t t_str_find(t_bytes_t hay, t_bytes_t needle, t_u32 *out);

/* *out = T_TRUE when v begins with prefix (an empty prefix always does). */
t_str_status_t t_str_starts_with(t_bytes_t v, t_bytes_t prefix, t_bool *out);

/* *out = T_TRUE when v ends with suffix (an empty suffix always does). */
t_str_status_t t_str_ends_with(t_bytes_t v, t_bytes_t suffix, t_bool *out);

/*
 * The sub-view of v without its leading and trailing ASCII white space
 * (space, \t, \n, \v, \f, \r). The result lies inside v and is never longer;
 * an all-space view trims to an empty view (at the end of v it points at
 * v.ptr, see above).
 */
t_str_status_t t_str_trim(t_bytes_t v, t_bytes_t *out);

/* Start splitting v at every byte equal to delim. */
t_str_status_t t_str_split_init(t_str_split_t *sp, t_bytes_t v, t_u8 delim);

/*
 * The next piece: the bytes up to (not including) the next delim, or up to
 * the end of the input for the last piece. Pieces may be empty: "" gives one
 * empty piece, "a,,b" gives "a", "" and "b", "a," gives "a" and "". The
 * pieces, joined with one delim between each two, are exactly the input.
 * END after the last piece (and on every later call).
 */
t_str_status_t t_str_split_next(t_str_split_t *sp, t_bytes_t *piece);

/* Start reading v from its first byte. */
t_str_status_t t_str_cur_init(t_str_cursor_t *c, t_bytes_t v);

/* *out = the number of unread bytes. */
t_str_status_t t_str_cur_remaining(const t_str_cursor_t *c, t_u32 *out);

/* *out = the offset of the next unread byte. */
t_str_status_t t_str_cur_pos(const t_str_cursor_t *c, t_u32 *out);

/* *out = the next byte without consuming it. RANGE when none is left. */
t_str_status_t t_str_cur_peek_u8(const t_str_cursor_t *c, t_u8 *out);

/* Skip n bytes. RANGE when fewer than n are left (nothing is skipped). */
t_str_status_t t_str_cur_skip(t_str_cursor_t *c, t_u32 n);

/* Read one byte. RANGE when none is left. */
t_str_status_t t_str_cur_read_u8(t_str_cursor_t *c, t_u8 *out);

/* Read a little-endian 16-bit value. RANGE when fewer than 2 bytes are left. */
t_str_status_t t_str_cur_read_le16(t_str_cursor_t *c, t_u16 *out);

/* Read a little-endian 32-bit value. RANGE when fewer than 4 bytes are left. */
t_str_status_t t_str_cur_read_le32(t_str_cursor_t *c, t_u32 *out);

/* Read a big-endian 16-bit value. RANGE when fewer than 2 bytes are left. */
t_str_status_t t_str_cur_read_be16(t_str_cursor_t *c, t_u16 *out);

/* Read a big-endian 32-bit value. RANGE when fewer than 4 bytes are left. */
t_str_status_t t_str_cur_read_be32(t_str_cursor_t *c, t_u32 *out);

/*
 * Read n bytes as a view into the cursor's buffer (no copy). RANGE when
 * fewer than n are left. n == 0 gives an empty view; at the end of the
 * buffer it points at the buffer's start (see above), so take offsets from
 * t_str_cur_pos, never from the pointer.
 */
t_str_status_t t_str_cur_read_bytes(t_str_cursor_t *c, t_u32 n, t_bytes_t *out);

#endif /* T_STR_H */
