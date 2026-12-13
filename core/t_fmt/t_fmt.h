/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#ifndef T_FMT_H
#define T_FMT_H

#include "tartarus.h"
#include "t_u64.h"

/*
 * Varargs-free number formatting (CP 7.11) for the t_sb string builder,
 * in place of sprintf and snprintf: each call formats one value as
 * characters into a t_fmt_digits_t, most significant first, with no
 * format string, no locale and no NUL terminator. Decimal digits come
 * from comparisons and subtractions of powers of ten, never a division,
 * so no lane needs a compiler division helper; 64-bit values go through
 * t_u64 (Q15). Hex digits are lower case.
 *
 * The string builder itself is generated per instance:
 *     tartarus gen container --kind sb --type char --name <name>
 *         --resident-cap <pages> --codec none
 * emits <name>.h and <name>.c (core/t_fmt/t_sb.h and t_sb.c are the
 * reference instance), whose number appends call these functions.
 */

/* Status codes. */
typedef enum t_fmt_status_e {
    T_FMT_OK = 0,
    T_FMT_ERR_ARG = 1
} t_fmt_status_t;

/*
 * Sizes: the longest outputs (u32 decimal, i32 decimal with its sign, u64
 * decimal, u32 and u64 hex without padding) and the largest hex width.
 */
enum {
    T_FMT_U32_DEC_MAX = 10,
    T_FMT_I32_DEC_MAX = 11,
    T_FMT_U64_DEC_MAX = 20,
    T_FMT_U32_HEX_MAX = 8,
    T_FMT_U64_HEX_MAX = 16,
    T_FMT_WIDTH_MAX = 32
};

/*
 * A formatted value: chars d[0 .. len-1], most significant first. len is
 * at most T_FMT_WIDTH_MAX, which every output fits.
 */
typedef struct t_fmt_digits_s {
    char d[T_FMT_WIDTH_MAX];
    t_u32 len;
} t_fmt_digits_t;

/*
 * v in decimal, without leading zeros ("0" for 0). ERR_ARG when out is
 * NULL.
 */
t_fmt_status_t t_fmt_u32_dec(t_u32 v, t_fmt_digits_t *out);

/* v in decimal, with a leading '-' when v < 0. ERR_ARG as for u32_dec. */
t_fmt_status_t t_fmt_i32_dec(t_i32 v, t_fmt_digits_t *out);

/*
 * v in hex, zero-padded on the left to at least width digits (0 and 1
 * both mean no padding). ERR_ARG when width > T_FMT_WIDTH_MAX or out is
 * NULL; no failure writes *out.
 */
t_fmt_status_t t_fmt_u32_hex(t_u32 v, t_u32 width, t_fmt_digits_t *out);

/* v in decimal, as u32_dec. */
t_fmt_status_t t_fmt_u64_dec(t_u64 v, t_fmt_digits_t *out);

/* v in hex, padded as u32_hex. */
t_fmt_status_t t_fmt_u64_hex(t_u64 v, t_u32 width, t_fmt_digits_t *out);

#endif /* T_FMT_H */
