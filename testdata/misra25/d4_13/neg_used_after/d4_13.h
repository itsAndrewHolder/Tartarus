/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=paged compliance=portable */
#ifndef D4_13_H
#define D4_13_H

#include "tartarus.h"
#include "t_pool.h"
#include "t_page.h"

/* Copy the record h of p to *value. */
t_pool_status_t d4_13_look(t_pool_t *p, t_u32 h, t_u32 *value);

#endif
