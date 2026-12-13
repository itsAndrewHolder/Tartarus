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
 * The byte count must fit t_u32. NULL base is valid only for zero records.
 * NULL scratch selects unstable heapsort. Otherwise supply disjoint scratch
 * of at least floor(count / 2) * size bytes for stable bottom-up mergesort.
 * Invalid arguments return T_FALSE without modifying any records. */
t_bool t_sort_records(t_u8 *base, t_u32 count, t_u32 size, t_sort_key_t key,
              t_u8 *scratch, t_u32 scratch_len);

/* Return T_FALSE for invalid arguments or an inversion. */
t_bool t_sort_is_sorted(const t_u8 *base, t_u32 count, t_u32 size, t_sort_key_t key);

/* Sorted input. Value points to the encoded key alone. On success, write
 * the first equal index or insertion point (possibly count) to index. */
t_bool t_sort_search(const t_u8 *base, t_u32 count, t_u32 size, t_sort_key_t key,
                     const t_u8 *value, t_u32 *index);

/* Write indices 0..count-1 in ascending key order, ties by original index.
 * Keys and perm each have count entries and must be disjoint. */
t_bool t_sort_perm_u32(const t_u32 *keys, t_u32 *perm, t_u32 count);
/* Same permutation contract for signed 32-bit keys. */
t_bool t_sort_perm_i32(const t_i32 *keys, t_u32 *perm, t_u32 count);
/* Same permutation contract for opaque unsigned 64-bit keys. */
t_bool t_sort_perm_u64(const t_u64 *keys, t_u32 *perm, t_u32 count);

#endif
