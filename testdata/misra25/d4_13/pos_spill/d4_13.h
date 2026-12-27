/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=paged compliance=portable */
#ifndef D4_13_H
#define D4_13_H

#include "tartarus.h"
#include "t_spill.h"

/* Write src to page 0 of a store of its own. */
t_spill_status_t d4_13_store(t_bytes_t src);

#endif
