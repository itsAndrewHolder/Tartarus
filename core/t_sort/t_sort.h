/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#ifndef T_SORT_H
#define T_SORT_H

#include "t_u64.h"

/* Supported encodings for the field at key.offset. */
typedef enum t_sort_kind_e {
    T_SORT_U8, T_SORT_U16, T_SORT_U32, T_SORT_I32, T_SORT_U64, T_SORT_BYTES
} t_sort_kind_t;

/* Sort direction, also used for lower bounds. */
typedef enum t_sort_order_e {
    T_SORT_ASC, T_SORT_DESC
} t_sort_order_t;

/* Offset in bytes. Width is used only for BYTES (positive, lexicographic).
 * Integers are little endian, with two's complement encoding for I32. */
typedef struct t_sort_key_s {
    t_u32 offset;
    t_sort_kind_t kind;
    t_u32 width;
    t_sort_order_t order;
} t_sort_key_t;

/* Caller supplies count contiguous, padding-free records of size bytes.
 * NULL scratch selects unstable heapsort. Otherwise supply disjoint scratch
 * of at least floor(count / 2) * size bytes for stable bottom-up mergesort;
 * scratch that overlaps the records is not detected.
 * T_FALSE, with no record modified, for each of these and nothing else:
 *   - base is NULL and count is not 0;
 *   - size is 0, or count * size does not fit t_u32;
 *   - the key does not lie inside one record: its width is 0 or
 *     key.offset + width > size, where width is 1, 2, 4, 4 and 8 for U8,
 *     U16, U32, I32 and U64, and key.width for BYTES;
 *   - key.kind or key.order is none of the constants above;
 *   - count > 1, scratch is not NULL and scratch_len is less than
 *     floor(count / 2) * size. */
t_bool t_sort_records(t_u8 *base, t_u32 count, t_u32 size, t_sort_key_t key,
              t_u8 *scratch, t_u32 scratch_len);

/* T_FALSE for an inversion, or for a base, count, size or key that
 * t_sort_records refuses. */
t_bool t_sort_is_sorted(const t_u8 *base, t_u32 count, t_u32 size, t_sort_key_t key);

/* Sorted input. Value points to the encoded key alone. On success, write
 * the first equal index or insertion point (possibly count) to index.
 * T_FALSE, with index not written, when value or index is NULL, or for a
 * base, count, size or key that t_sort_records refuses. */
t_bool t_sort_search(const t_u8 *base, t_u32 count, t_u32 size, t_sort_key_t key,
                     const t_u8 *value, t_u32 *index);

/* Write indices 0..count-1 in ascending key order, ties by original index.
 * Keys and perm each have count entries and must be disjoint (an overlap is
 * not detected). T_FALSE, with nothing written, only when count is not 0 and
 * keys or perm is NULL. */
t_bool t_sort_perm_u32(const t_u32 *keys, t_u32 *perm, t_u32 count);
/* Same permutation contract for signed 32-bit keys. */
t_bool t_sort_perm_i32(const t_i32 *keys, t_u32 *perm, t_u32 count);
/* Same permutation contract for opaque unsigned 64-bit keys. */
t_bool t_sort_perm_u64(const t_u64 *keys, t_u32 *perm, t_u32 count);

#endif
