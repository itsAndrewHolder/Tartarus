/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#ifndef EXPLICIT_CONVENTIONS_H
#define EXPLICIT_CONVENTIONS_H

#include "tartarus.h"

/*
 * Example for mech-explicit-state (docs/misra/mechanisms.md): number
 * conventions held in a const object and passed to each call, in place of
 * setlocale and localeconv. No call changes a setting another call reads, so
 * one program can use several conventions at once. Looking up the user's
 * regional conventions from the system is not provided: the program supplies
 * them, for example from its own configuration.
 */

/* The result of a call. */
typedef enum explicit_conventions_status_e {
    EXPLICIT_CONVENTIONS_OK = 0,
    EXPLICIT_CONVENTIONS_ERR_ARG = 1,
    EXPLICIT_CONVENTIONS_TOO_SMALL = 2
} explicit_conventions_status_t;

/*
 * The most decimals, and the longest text with its NUL: ten digits with a
 * mark between each pair, then the NUL.
 */
enum { EXPLICIT_CONVENTIONS_DECIMALS_MAX = 9, EXPLICIT_CONVENTIONS_TEXT_MAX = 20 };

/*
 * How a number is written. decimal_mark precedes the decimals. group_mark
 * separates groups of group_size digits before it; group_size 0 means no
 * grouping, and group_mark is then not used.
 */
typedef struct explicit_conventions_s {
    char decimal_mark;
    char group_mark;
    t_u8 group_size;
} explicit_conventions_t;

/* 1234567.89, 1,234,567.89 and 1.234.567,89. */
extern const explicit_conventions_t explicit_conventions_plain;
extern const explicit_conventions_t explicit_conventions_comma;
extern const explicit_conventions_t explicit_conventions_point;

/*
 * Write value / 10^decimals to out as a NUL-terminated text in the
 * conventions conv. TOO_SMALL when text and NUL need more than cap chars.
 * ERR_ARG when a pointer is NULL, decimals is above DECIMALS_MAX, a mark in
 * use is a digit or NUL, or both marks in use are the same. out is written
 * only on OK; a buffer of TEXT_MAX chars always suffices.
 */
explicit_conventions_status_t explicit_conventions_format(const explicit_conventions_t *conv,
                                                          t_u32 value, t_u32 decimals,
                                                          char *out, t_u32 cap);

#endif /* EXPLICIT_CONVENTIONS_H */
