/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef STATUS_TEXT_H
#define STATUS_TEXT_H

#include "tartarus.h"

/*
 * Example for mech-explicit-state (docs/misra/mechanisms.md): a status code
 * turned into text in the caller's buffer, in place of strerror. Each message
 * belongs to its caller, so a later call cannot change it, and the same code
 * gives the same text on every platform.
 */

/* What an operation can report. */
enum {
    STATUS_TEXT_DONE = 0,
    STATUS_TEXT_NOT_FOUND = 1,
    STATUS_TEXT_REFUSED = 2,
    STATUS_TEXT_FULL = 3,
    STATUS_TEXT_CODES = 4
};

/* A buffer of this many chars holds every message with its NUL. */
enum { STATUS_TEXT_MAX = 19 };

/*
 * Write the text for code to out with its NUL and return T_TRUE. A code of
 * STATUS_TEXT_CODES or more, such as one read from a damaged file, gives
 * "unknown status". T_FALSE, with out unchanged, when out is NULL or the text
 * and its NUL need more than cap chars.
 */
t_bool status_text_write(t_u32 code, char *out, t_u32 cap);

#endif /* STATUS_TEXT_H */
