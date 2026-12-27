/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=paged compliance=portable */
#ifndef D4_13_H
#define D4_13_H

#include "tartarus.h"
#include "t_pool.h"
#include "t_page.h"

/* Put value into a new record of p; *h names it.
 * @tartarus-resource acquire=d4_13_add release=t_pool_free ok=T_POOL_OK */
t_pool_status_t d4_13_add(t_pool_t *p, const t_u32 *value, t_u32 *h);

#endif
