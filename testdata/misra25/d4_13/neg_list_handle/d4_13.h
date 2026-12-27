/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=paged compliance=portable */
#ifndef D4_13_H
#define D4_13_H

#include "tartarus.h"
#include "t_list.h"
#include "t_page.h"

/* Set *found when the node h carries the value want. */
t_list_status_t d4_13_has(t_list_t *l, t_u32 h, t_u32 want, t_bool *found);

#endif
