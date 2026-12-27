/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=paged compliance=portable */
#ifndef D4_13_H
#define D4_13_H

#include "tartarus.h"
#include "t_page.h"

/* Write seed to page 0 of a secret space over data and read it back. */
t_page_status_t d4_13_seal(t_page_entry_t *table, t_u32 *data, t_u32 seed);

#endif
