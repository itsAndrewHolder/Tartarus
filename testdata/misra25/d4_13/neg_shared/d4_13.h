/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=paged compliance=portable */
#ifndef D4_13_H
#define D4_13_H

#include "tartarus.h"
#include "t_page_shared.h"
#include "t_page.h"

/* The epoch count of the guarded space; false when a page cannot be used. */
t_bool d4_13_touch(t_page_shared_t *guard, t_page_space_t *space);

#endif
