/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#ifndef DESK_H
#define DESK_H

#include "tartarus_sync.h"

/* Two digits and an end, in memory of the caller. */
typedef struct {
    char letters[3];
} desk_text_t;

/* The word for a drawer that is taken or free. It never changes. */
const char *desk_word(t_bool taken);

/* Writes the number, at most 99, as text into the memory of the caller.
 * Without memory it writes nothing. */
void desk_label(t_u32 number, desk_text_t *text);

/* Takes two drawers, gives them back, and returns the sum of their numbers, 3.
 * Below 0 when there is no lock. */
t_i32 desk_run(void);

#endif /* DESK_H */
